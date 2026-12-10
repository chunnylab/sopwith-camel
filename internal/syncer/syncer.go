package syncer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

type Request struct {
	HarnessIDs []string `json:"harnesses"`
	PackIDs    []string `json:"packs,omitempty"`
	AddonIDs   []string `json:"addons,omitempty"`
	SkillIDs   []string `json:"skills,omitempty"`
	DryRun     bool     `json:"dryRun"`
}

type SyncItem struct {
	Kind      string `json:"kind"` // "mcp" or "skill"
	ID        string `json:"id"`
	HarnessID string `json:"harnessId"`
	Target    string `json:"target"`
	Changed   bool   `json:"changed"`
	DryRun    bool   `json:"dryRun"`
	BackupID  string `json:"backupId,omitempty"`
	Summary   string `json:"summary"`
	Error     string `json:"error,omitempty"`
}

type Engine struct {
	homeDir string
	addons  *registry.AddonsCatalog
	backups *backup.Store
}

func NewEngine(homeDir string, addons *registry.AddonsCatalog, backups *backup.Store) *Engine {
	return &Engine{
		homeDir: homeDir,
		addons:  addons,
		backups: backups,
	}
}

func (e *Engine) Sync(req Request) ([]SyncItem, error) {
	if len(req.HarnessIDs) == 0 {
		return nil, fmt.Errorf("select at least one target harness")
	}

	addonSet := make([]string, 0)
	skillSet := make([]string, 0)
	addUnique := func(dst *[]string, id string) {
		if !slices.Contains(*dst, id) {
			*dst = append(*dst, id)
		}
	}

	for _, pid := range req.PackIDs {
		p, ok := e.addons.GetPack(pid)
		if !ok {
			return nil, fmt.Errorf("unknown pack id %q", pid)
		}
		for _, aid := range p.Addons {
			addUnique(&addonSet, aid)
		}
		for _, sid := range p.Skills {
			addUnique(&skillSet, sid)
		}
	}
	for _, aid := range req.AddonIDs {
		if _, ok := e.addons.GetAddon(aid); !ok {
			return nil, fmt.Errorf("unknown addon id %q", aid)
		}
		addUnique(&addonSet, aid)
	}
	for _, sid := range req.SkillIDs {
		if _, ok := e.addons.GetSkill(sid); !ok {
			return nil, fmt.Errorf("unknown skill id %q", sid)
		}
		addUnique(&skillSet, sid)
	}

	if len(addonSet) == 0 && len(skillSet) == 0 {
		return []SyncItem{}, nil
	}

	var results []SyncItem

	// 1. Sync MCP add-ons into each target harness config.
	for _, hid := range req.HarnessIDs {
		for _, aid := range addonSet {
			addon, _ := e.addons.GetAddon(aid)
			item := e.syncMCP(hid, addon, req.DryRun)
			results = append(results, item)
		}
	}

	// 2. Materialize canonical skills and symlink into each target harness.
	for _, sid := range skillSet {
		skill, _ := e.addons.GetSkill(sid)
		canonicalDir := filepath.Join(e.homeDir, ".agents", "skills", skill.ID)
		canonicalFile := filepath.Join(canonicalDir, "SKILL.md")

		if !req.DryRun {
			if err := e.ensureCanonicalSkill(canonicalFile, skill.Content); err != nil {
				results = append(results, SyncItem{
					Kind:    "skill",
					ID:      skill.ID,
					Target:  canonicalFile,
					Error:   err.Error(),
					Summary: "Failed writing canonical SKILL.md",
				})
				continue
			}
		}

		for _, hid := range req.HarnessIDs {
			results = append(results, e.linkSkill(hid, skill, canonicalDir, req.DryRun))
		}
	}

	return results, nil
}

func (e *Engine) syncMCP(harnessID string, addon registry.Addon, dryRun bool) SyncItem {
	switch harnessID {
	case "claude":
		return e.mergeJSONMCP(harnessID, filepath.Join(e.homeDir, ".claude.json"), "mcpServers", addon, false, dryRun)
	case "agy":
		return e.mergeJSONMCP(harnessID, filepath.Join(e.homeDir, ".gemini", "config", "mcp_config.json"), "mcpServers", addon, false, dryRun)
	case "cursor":
		return e.mergeJSONMCP(harnessID, filepath.Join(e.homeDir, ".cursor", "mcp.json"), "mcpServers", addon, false, dryRun)
	case "copilot":
		return e.mergeJSONMCP(harnessID, filepath.Join(e.homeDir, ".copilot", "mcp-config.json"), "mcpServers", addon, false, dryRun)
	case "opencode":
		return e.mergeJSONMCP(harnessID, filepath.Join(e.homeDir, ".config", "opencode", "opencode.json"), "mcp", addon, true, dryRun)
	case "codex":
		return e.upsertCodexTOMLMCP(filepath.Join(e.homeDir, ".codex", "config.toml"), addon, dryRun)
	default:
		return SyncItem{
			Kind:      "mcp",
			ID:        addon.ID,
			HarnessID: harnessID,
			Error:     fmt.Sprintf("unsupported harness %q for MCP sync", harnessID),
		}
	}
}

func (e *Engine) mergeJSONMCP(harnessID, target, rootKey string, addon registry.Addon, openCodeFormat, dryRun bool) SyncItem {
	item := SyncItem{
		Kind:      "mcp",
		ID:        addon.ID,
		HarnessID: harnessID,
		Target:    target,
		DryRun:    dryRun,
	}

	doc := make(map[string]any)
	var oldBytes []byte
	raw, err := os.ReadFile(target)
	if err == nil {
		oldBytes = raw
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &doc); err != nil {
				item.Error = fmt.Sprintf("existing JSON config %s is invalid: %v", target, err)
				return item
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		item.Error = fmt.Sprintf("read %s: %v", target, err)
		return item
	}

	servers, ok := doc[rootKey].(map[string]any)
	if !ok || servers == nil {
		servers = make(map[string]any)
		doc[rootKey] = servers
	}

	if _, exact := servers[addon.ID]; !exact {
		if alias := mcpAliasKey(addon.ID); alias != "" {
			if _, hasAlias := servers[alias]; hasAlias {
				item.Changed = false
				item.Summary = fmt.Sprintf("Preserved existing %s alias %q in %s", addon.ID, alias, target)
				return item
			}
		}
	}

	resolvedEnv := e.resolveEnv(addon.Env, dryRun)

	var entry map[string]any
	if openCodeFormat {
		if addon.Transport == "http" {
			entry = map[string]any{"type": "remote", "url": addon.URL}
		} else {
			cmd := append([]string{addon.Command}, addon.Args...)
			entry = map[string]any{"type": "local", "command": cmd}
		}
		if len(resolvedEnv) > 0 {
			entry["environment"] = resolvedEnv
		}
	} else {
		if addon.Transport == "http" {
			entry = map[string]any{"url": addon.URL}
		} else {
			entry = map[string]any{"command": addon.Command, "args": addon.Args}
		}
		if len(resolvedEnv) > 0 {
			entry["env"] = resolvedEnv
		}
	}
	servers[addon.ID] = entry

	newBytes, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		item.Error = fmt.Sprintf("marshal %s: %v", target, err)
		return item
	}
	newBytes = append(newBytes, '\n')

	changed := !jsonCanonicalEqual(oldBytes, newBytes)
	item.Changed = changed
	item.Summary = fmt.Sprintf("Sync MCP %s -> %s", addon.ID, target)
	if !changed || dryRun {
		return item
	}

	if e.backups != nil {
		snap, err := e.backups.Save(target)
		if err != nil {
			item.Error = fmt.Sprintf("backup %s: %v", target, err)
			return item
		}
		item.BackupID = snap.ID
	}

	if err := backup.WriteFileAtomic(target, newBytes, 0o600); err != nil {
		item.Error = fmt.Sprintf("write %s: %v", target, err)
		return item
	}
	return item
}

func (e *Engine) upsertCodexTOMLMCP(target string, addon registry.Addon, dryRun bool) SyncItem {
	item := SyncItem{
		Kind:      "mcp",
		ID:        addon.ID,
		HarnessID: "codex",
		Target:    target,
		DryRun:    dryRun,
	}

	var oldText string
	raw, err := os.ReadFile(target)
	if err == nil {
		oldText = string(raw)
	} else if !errors.Is(err, os.ErrNotExist) {
		item.Error = fmt.Sprintf("read %s: %v", target, err)
		return item
	}

	sectionHeader := fmt.Sprintf("[mcp_servers.%s]", addon.ID)
	if !strings.Contains(oldText, sectionHeader) {
		if alias := mcpAliasKey(addon.ID); alias != "" {
			aliasHeader := fmt.Sprintf("[mcp_servers.%s]", alias)
			if strings.Contains(oldText, aliasHeader) {
				item.Changed = false
				item.Summary = fmt.Sprintf("Preserved existing %s alias %q in %s", addon.ID, alias, target)
				return item
			}
		}
	}
	var blockLines []string
	blockLines = append(blockLines, sectionHeader)
	if addon.Transport == "http" {
		blockLines = append(blockLines, fmt.Sprintf("url = %q", addon.URL))
	} else {
		blockLines = append(blockLines, fmt.Sprintf("command = %q", addon.Command))
		quotedArgs := make([]string, 0, len(addon.Args))
		for _, a := range addon.Args {
			quotedArgs = append(quotedArgs, fmt.Sprintf("%q", a))
		}
		blockLines = append(blockLines, fmt.Sprintf("args = [%s]", strings.Join(quotedArgs, ", ")))
	}

	newText := upsertTOMLSection(oldText, sectionHeader, blockLines)
	resolvedEnv := e.resolveEnv(addon.Env, dryRun)
	if len(resolvedEnv) > 0 {
		envHeader := fmt.Sprintf("[mcp_servers.%s.env]", addon.ID)
		envLines := []string{envHeader}
		keys := make([]string, 0, len(resolvedEnv))
		for k := range resolvedEnv {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			envLines = append(envLines, fmt.Sprintf("%s = %q", k, resolvedEnv[k]))
		}
		newText = upsertTOMLSection(newText, envHeader, envLines)
	}
	changed := oldText != newText
	item.Changed = changed
	item.Summary = fmt.Sprintf("Sync MCP %s -> %s", addon.ID, target)
	if !changed || dryRun {
		return item
	}

	if e.backups != nil {
		snap, err := e.backups.Save(target)
		if err != nil {
			item.Error = fmt.Sprintf("backup %s: %v", target, err)
			return item
		}
		item.BackupID = snap.ID
	}

	if err := backup.WriteFileAtomic(target, []byte(newText), 0o600); err != nil {
		item.Error = fmt.Sprintf("write %s: %v", target, err)
		return item
	}
	return item
}

func (e *Engine) ensureCanonicalSkill(filePath, content string) error {
	oldBytes, err := os.ReadFile(filePath)
	if err == nil && string(oldBytes) == content {
		return nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if e.backups != nil {
		if _, err := e.backups.Save(filePath); err != nil {
			return err
		}
	}
	return backup.WriteFileAtomic(filePath, []byte(content), 0o644)
}

func (e *Engine) linkSkill(harnessID string, skill registry.Skill, canonicalDir string, dryRun bool) SyncItem {
	skillsRoot := e.harnessSkillsDir(harnessID)
	if skillsRoot == "" {
		return SyncItem{
			Kind:      "skill",
			ID:        skill.ID,
			HarnessID: harnessID,
			Error:     fmt.Sprintf("unknown skills directory for harness %q", harnessID),
		}
	}

	linkPath := filepath.Join(skillsRoot, skill.ID)
	item := SyncItem{
		Kind:      "skill",
		ID:        skill.ID,
		HarnessID: harnessID,
		Target:    linkPath,
		DryRun:    dryRun,
		Summary:   fmt.Sprintf("Link skill %s -> %s", skill.ID, linkPath),
	}

	if fi, err := os.Lstat(linkPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			dest, readErr := os.Readlink(linkPath)
			if readErr == nil && filepath.Clean(dest) == filepath.Clean(canonicalDir) {
				item.Changed = false
				return item
			}
			item.Changed = true
			if dryRun {
				return item
			}
			if err := os.Remove(linkPath); err != nil {
				item.Error = fmt.Sprintf("replace symlink %s: %v", linkPath, err)
				return item
			}
		} else {
			// Preserve user-owned non-symlink skill directory.
			item.Changed = false
			item.Summary = fmt.Sprintf("Preserved existing custom skill at %s", linkPath)
			return item
		}
	}

	item.Changed = true
	if dryRun {
		return item
	}

	if err := os.MkdirAll(skillsRoot, 0o755); err != nil {
		item.Error = fmt.Sprintf("create skills dir %s: %v", skillsRoot, err)
		return item
	}
	if err := linkSkillDir(canonicalDir, linkPath); err != nil {
		item.Error = fmt.Sprintf("link %s -> %s: %v", linkPath, canonicalDir, err)
		return item
	}
	return item
}

func linkSkillDir(canonicalDir, linkPath string) error {
	if err := os.Symlink(canonicalDir, linkPath); err == nil {
		return nil
	} else if runtime.GOOS != "windows" {
		return err
	}
	// On Windows without Developer Mode, NTFS directory junctions work for standard users.
	if err := exec.Command("cmd.exe", "/C", "mklink", "/J", linkPath, canonicalDir).Run(); err == nil {
		return nil
	}
	return copySkillDir(canonicalDir, linkPath)
}

func copySkillDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

func (e *Engine) resolveEnv(env map[string]string, dryRun bool) map[string]string {
	if len(env) == 0 {
		return nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		if strings.HasPrefix(v, "~/") {
			abs := filepath.Join(e.homeDir, v[2:])
			out[k] = abs
			if !dryRun {
				_ = os.MkdirAll(filepath.Dir(abs), 0o755)
			}
		} else {
			out[k] = v
		}
	}
	return out
}

type InstalledReport struct {
	Addons map[string][]string `json:"addons"`
	Skills map[string][]string `json:"skills"`
}

// InspectInstalled scans each Tier 1 harness's config and skills directory to report
// which registered MCP add-ons and skills are already installed on this machine.
func (e *Engine) InspectInstalled(harnessIDs []string) InstalledReport {
	rep := InstalledReport{
		Addons: make(map[string][]string),
		Skills: make(map[string][]string),
	}

	for _, hid := range harnessIDs {
		for _, id := range e.listInstalledMCPs(hid) {
			rep.Addons[id] = append(rep.Addons[id], hid)
		}
		skillsDir := e.harnessSkillsDir(hid)
		if skillsDir == "" {
			continue
		}
		for _, sk := range e.addons.ListSkills() {
			if _, err := os.Stat(filepath.Join(skillsDir, sk.ID, "SKILL.md")); err == nil {
				rep.Skills[sk.ID] = append(rep.Skills[sk.ID], hid)
			}
		}
	}
	return rep
}

func mcpAliasKey(addonID string) string {
	if strings.HasSuffix(addonID, "-mcp") {
		return strings.TrimSuffix(addonID, "-mcp")
	}
	return ""
}

func (e *Engine) listInstalledMCPs(harnessID string) []string {
	var path, rootKey string
	switch harnessID {
	case "claude":
		path, rootKey = filepath.Join(e.homeDir, ".claude.json"), "mcpServers"
	case "agy":
		path, rootKey = filepath.Join(e.homeDir, ".gemini", "config", "mcp_config.json"), "mcpServers"
	case "cursor":
		path, rootKey = filepath.Join(e.homeDir, ".cursor", "mcp.json"), "mcpServers"
	case "copilot":
		path, rootKey = filepath.Join(e.homeDir, ".copilot", "mcp-config.json"), "mcpServers"
	case "opencode":
		path, rootKey = filepath.Join(e.homeDir, ".config", "opencode", "opencode.json"), "mcp"
	case "codex":
		raw, err := os.ReadFile(filepath.Join(e.homeDir, ".codex", "config.toml"))
		if err != nil {
			return nil
		}
		text := string(raw)
		var found []string
		for _, a := range e.addons.ListAddons() {
			if strings.Contains(text, fmt.Sprintf("[mcp_servers.%s]", a.ID)) ||
				(strings.HasSuffix(a.ID, "-mcp") && strings.Contains(text, fmt.Sprintf("[mcp_servers.%s]", strings.TrimSuffix(a.ID, "-mcp")))) {
				found = append(found, a.ID)
			}
		}
		return found
	default:
		return nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	servers, ok := doc[rootKey].(map[string]any)
	if !ok {
		return nil
	}
	var found []string
	for _, a := range e.addons.ListAddons() {
		if _, exists := servers[a.ID]; exists {
			found = append(found, a.ID)
			continue
		}
		if strings.HasSuffix(a.ID, "-mcp") {
			if _, exists := servers[strings.TrimSuffix(a.ID, "-mcp")]; exists {
				found = append(found, a.ID)
			}
		}
	}
	return found
}

func (e *Engine) harnessSkillsDir(harnessID string) string {
	switch harnessID {
	case "claude":
		return filepath.Join(e.homeDir, ".claude", "skills")
	case "agy":
		return filepath.Join(e.homeDir, ".gemini", "skills")
	case "codex":
		return filepath.Join(e.homeDir, ".codex", "skills")
	case "opencode":
		return filepath.Join(e.homeDir, ".opencode", "skills")
	case "cursor":
		return filepath.Join(e.homeDir, ".cursor", "skills")
	case "copilot":
		return filepath.Join(e.homeDir, ".copilot", "skills")
	default:
		return ""
	}
}

func jsonCanonicalEqual(a, b []byte) bool {
	if len(bytes.TrimSpace(a)) == 0 && len(bytes.TrimSpace(b)) == 0 {
		return true
	}
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return false
	}
	ca, e1 := json.Marshal(va)
	cb, e2 := json.Marshal(vb)
	return e1 == nil && e2 == nil && bytes.Equal(ca, cb)
}

func upsertTOMLSection(src, header string, newSection []string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}

	start := -1
	end := len(lines)
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if start == -1 {
			if trimmed == header {
				start = i
			}
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			end = i
			break
		}
	}

	var out []string
	if start >= 0 {
		out = append(out, lines[:start]...)
		out = append(out, newSection...)
		if end < len(lines) {
			out = append(out, "")
			out = append(out, lines[end:]...)
		}
	} else {
		out = append(out, lines...)
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, newSection...)
	}

	res := strings.Join(out, "\n")
	if !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return res
}
