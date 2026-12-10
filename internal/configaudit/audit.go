package configaudit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

type Options struct {
	Fix    bool
	DryRun bool
}

type Finding struct {
	HarnessID string `json:"harnessId"`
	Kind      string `json:"kind"`     // "duplicate_alias", "duplicate_section", "blank_bloat", "broken_symlink", "invalid_json"
	Severity  string `json:"severity"` // "warn", "error"
	Target    string `json:"target"`
	Detail    string `json:"detail"`
	Fixed     bool   `json:"fixed"`
	BackupID  string `json:"backupId,omitempty"`
}

type Report struct {
	CheckedFiles int       `json:"checkedFiles"`
	Findings     []Finding `json:"findings"`
	FixedCount   int       `json:"fixedCount"`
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

func (e *Engine) Run(opts Options) Report {
	rep := Report{Findings: []Finding{}}

	jsonTargets := []struct {
		harnessID string
		path      string
		rootKey   string
	}{
		{"claude", filepath.Join(e.homeDir, ".claude.json"), "mcpServers"},
		{"agy", filepath.Join(e.homeDir, ".gemini", "config", "mcp_config.json"), "mcpServers"},
		{"cursor", filepath.Join(e.homeDir, ".cursor", "mcp.json"), "mcpServers"},
		{"copilot", filepath.Join(e.homeDir, ".copilot", "mcp-config.json"), "mcpServers"},
		{"opencode", filepath.Join(e.homeDir, ".config", "opencode", "opencode.json"), "mcp"},
	}

	for _, t := range jsonTargets {
		findings, checked := e.auditJSONConfig(t.harnessID, t.path, t.rootKey, opts)
		if checked {
			rep.CheckedFiles++
		}
		rep.Findings = append(rep.Findings, findings...)
	}

	codexPath := filepath.Join(e.homeDir, ".codex", "config.toml")
	if findings, checked := e.auditCodexTOML(codexPath, opts); checked {
		rep.CheckedFiles++
		rep.Findings = append(rep.Findings, findings...)
	}

	skillRoots := []struct {
		harnessID string
		dir       string
	}{
		{"claude", filepath.Join(e.homeDir, ".claude", "skills")},
		{"agy", filepath.Join(e.homeDir, ".gemini", "skills")},
		{"codex", filepath.Join(e.homeDir, ".codex", "skills")},
		{"opencode", filepath.Join(e.homeDir, ".opencode", "skills")},
		{"cursor", filepath.Join(e.homeDir, ".cursor", "skills")},
		{"copilot", filepath.Join(e.homeDir, ".copilot", "skills")},
	}
	for _, sr := range skillRoots {
		findings, checked := e.auditSkillDir(sr.harnessID, sr.dir, opts)
		if checked {
			rep.CheckedFiles++
		}
		rep.Findings = append(rep.Findings, findings...)
	}

	for _, f := range rep.Findings {
		if f.Fixed {
			rep.FixedCount++
		}
	}
	return rep
}

func (e *Engine) auditJSONConfig(harnessID, target, rootKey string, opts Options) ([]Finding, bool) {
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false
		}
		return []Finding{{
			HarnessID: harnessID,
			Kind:      "read_error",
			Severity:  "error",
			Target:    target,
			Detail:    err.Error(),
		}}, true
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, true
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return []Finding{{
			HarnessID: harnessID,
			Kind:      "invalid_json",
			Severity:  "error",
			Target:    target,
			Detail:    fmt.Sprintf("Invalid JSON syntax: %v", err),
		}}, true
	}

	servers, ok := doc[rootKey].(map[string]any)
	if !ok || len(servers) == 0 {
		return nil, true
	}

	var duplicates []string
	for key := range servers {
		if strings.HasSuffix(key, "-mcp") {
			base := strings.TrimSuffix(key, "-mcp")
			if _, hasBase := servers[base]; hasBase {
				duplicates = append(duplicates, key)
			}
		}
	}
	if len(duplicates) == 0 {
		return nil, true
	}

	var findings []Finding
	var backupID string
	fixed := false
	if opts.Fix && !opts.DryRun {
		for _, key := range duplicates {
			delete(servers, key)
		}
		out, err := json.MarshalIndent(doc, "", "  ")
		if err == nil {
			out = append(out, '\n')
			if e.backups != nil {
				if snap, bErr := e.backups.Save(target); bErr == nil {
					backupID = snap.ID
				}
			}
			if wErr := backup.WriteFileAtomic(target, out, 0o600); wErr == nil {
				fixed = true
			}
		}
	}

	for _, key := range duplicates {
		base := strings.TrimSuffix(key, "-mcp")
		findings = append(findings, Finding{
			HarnessID: harnessID,
			Kind:      "duplicate_alias",
			Severity:  "warn",
			Target:    target,
			Detail:    fmt.Sprintf("Duplicate MCP entry %q alongside %q", key, base),
			Fixed:     fixed,
			BackupID:  backupID,
		})
	}
	return findings, true
}

func (e *Engine) auditCodexTOML(target string, opts Options) ([]Finding, bool) {
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false
		}
		return []Finding{{
			HarnessID: "codex",
			Kind:      "read_error",
			Severity:  "error",
			Target:    target,
			Detail:    err.Error(),
		}}, true
	}

	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(src, "\n")

	sections := parseTOMLSections(lines)
	sectionNames := make(map[string]int)
	for _, s := range sections {
		if s.header != "" {
			sectionNames[s.header]++
		}
	}

	var findings []Finding
	dropHeaders := make(map[string]bool)

	for hdr, count := range sectionNames {
		if count > 1 {
			findings = append(findings, Finding{
				HarnessID: "codex",
				Kind:      "duplicate_section",
				Severity:  "warn",
				Target:    target,
				Detail:    fmt.Sprintf("Section %s appears %d times", hdr, count),
			})
		}
		if strings.HasPrefix(hdr, "[mcp_servers.") && strings.HasSuffix(hdr, "-mcp]") {
			name := strings.TrimSuffix(strings.TrimPrefix(hdr, "[mcp_servers."), "]")
			base := strings.TrimSuffix(name, "-mcp")
			baseHdr := fmt.Sprintf("[mcp_servers.%s]", base)
			if sectionNames[baseHdr] > 0 {
				dropHeaders[hdr] = true
				dropHeaders[fmt.Sprintf("[mcp_servers.%s.env]", name)] = true
				findings = append(findings, Finding{
					HarnessID: "codex",
					Kind:      "duplicate_alias",
					Severity:  "warn",
					Target:    target,
					Detail:    fmt.Sprintf("Duplicate MCP section %s alongside %s", hdr, baseHdr),
				})
			}
		}
	}

	hasBlankBloat := strings.Contains(src, "\n\n\n\n")
	if hasBlankBloat {
		findings = append(findings, Finding{
			HarnessID: "codex",
			Kind:      "blank_bloat",
			Severity:  "warn",
			Target:    target,
			Detail:    "Excessive consecutive blank lines in config.toml",
		})
	}

	if len(findings) == 0 {
		return nil, true
	}

	if opts.Fix && !opts.DryRun {
		cleaned := rebuildCleanTOML(sections, dropHeaders)
		if cleaned != src {
			var backupID string
			if e.backups != nil {
				if snap, bErr := e.backups.Save(target); bErr == nil {
					backupID = snap.ID
				}
			}
			if wErr := backup.WriteFileAtomic(target, []byte(cleaned), 0o600); wErr == nil {
				for i := range findings {
					findings[i].Fixed = true
					findings[i].BackupID = backupID
				}
			}
		}
	}

	return findings, true
}

func (e *Engine) auditSkillDir(harnessID, dir string, opts Options) ([]Finding, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false
		}
		return nil, true
	}

	var findings []Finding
	for _, entry := range entries {
		full := filepath.Join(dir, entry.Name())
		fi, err := os.Lstat(full)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			continue
		}
		if _, err := os.Stat(full); errors.Is(err, os.ErrNotExist) {
			fixed := false
			if opts.Fix && !opts.DryRun {
				if rmErr := os.Remove(full); rmErr == nil {
					fixed = true
				}
			}
			findings = append(findings, Finding{
				HarnessID: harnessID,
				Kind:      "broken_symlink",
				Severity:  "warn",
				Target:    full,
				Detail:    fmt.Sprintf("Removed dangling skill symlink %s", entry.Name()),
				Fixed:     fixed,
			})
		}
	}
	return findings, true
}

type tomlSection struct {
	header string
	lines  []string
}

func parseTOMLSections(lines []string) []tomlSection {
	var sections []tomlSection
	cur := tomlSection{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sections = append(sections, cur)
			cur = tomlSection{header: trimmed, lines: []string{line}}
			continue
		}
		cur.lines = append(cur.lines, line)
	}
	sections = append(sections, cur)
	return sections
}

func rebuildCleanTOML(sections []tomlSection, dropHeaders map[string]bool) string {
	// Keep the last occurrence of any duplicate named section, and drop aliased duplicates.
	lastIdx := make(map[string]int)
	for i, s := range sections {
		if s.header != "" {
			lastIdx[s.header] = i
		}
	}

	var out []string
	for i, s := range sections {
		if s.header != "" {
			if dropHeaders[s.header] || lastIdx[s.header] != i {
				continue
			}
		}
		out = append(out, s.lines...)
	}

	// Collapse 3+ consecutive blank lines into a single blank line.
	var compact []string
	blanks := 0
	for _, line := range out {
		if strings.TrimSpace(line) == "" {
			blanks++
			if blanks > 1 {
				continue
			}
		} else {
			blanks = 0
		}
		compact = append(compact, line)
	}
	for len(compact) > 0 && strings.TrimSpace(compact[len(compact)-1]) == "" {
		compact = compact[:len(compact)-1]
	}
	if len(compact) == 0 {
		return ""
	}
	return strings.Join(compact, "\n") + "\n"
}
