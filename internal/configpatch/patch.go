package configpatch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

type Mode string

const (
	ModeYolo Mode = "yolo"
	ModeSafe Mode = "safe"

	shimMarker = "# Managed by Sopwith Camel"
)

type Result struct {
	HarnessID string `json:"harnessId"`
	Strategy  string `json:"strategy"`
	Target    string `json:"target"`
	Mode      Mode   `json:"mode"`
	Changed   bool   `json:"changed"`
	DryRun    bool   `json:"dryRun"`
	BackupID  string `json:"backupId,omitempty"`
	Summary   string `json:"summary"`
}

type Engine struct {
	homeDir string
	backups *backup.Store
}

func NewEngine(homeDir string, backups *backup.Store) *Engine {
	return &Engine{
		homeDir: homeDir,
		backups: backups,
	}
}

func (e *Engine) ExpandPath(p string) string {
	if p == "~" {
		return e.homeDir
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(e.homeDir, p[2:])
	}
	return p
}

func (e *Engine) Apply(h registry.Harness, mode Mode, dryRun bool) (Result, error) {
	if mode != ModeYolo && mode != ModeSafe {
		return Result{}, fmt.Errorf("invalid mode %q (expected %q or %q)", mode, ModeYolo, ModeSafe)
	}

	switch h.Yolo.Strategy {
	case registry.StrategyJSONMerge:
		return e.applyJSON(h, mode, dryRun)
	case registry.StrategyTOMLUpsert:
		return e.applyTOML(h, mode, dryRun)
	case registry.StrategyWrapperShim:
		return e.applyWrapperShim(h, mode, dryRun)
	default:
		return Result{}, fmt.Errorf("unsupported strategy %q for %s", h.Yolo.Strategy, h.ID)
	}
}

func (e *Engine) applyJSON(h registry.Harness, mode Mode, dryRun bool) (Result, error) {
	target := e.ExpandPath(h.Yolo.ConfigPath)
	patch := h.Yolo.YoloPatch
	if mode == ModeSafe {
		patch = h.Yolo.SafePatch
	}

	existing := make(map[string]any)
	var oldBytes []byte
	raw, err := os.ReadFile(target)
	if err == nil {
		oldBytes = raw
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &existing); err != nil {
				return Result{}, fmt.Errorf("existing JSON config %s is invalid: %w", target, err)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("read %s: %w", target, err)
	}

	merged := deepMerge(existing, patch)
	newBytes, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return Result{}, fmt.Errorf("marshal %s: %w", target, err)
	}
	newBytes = append(newBytes, '\n')

	changed := !jsonEqual(oldBytes, newBytes)
	res := Result{
		HarnessID: h.ID,
		Strategy:  h.Yolo.Strategy,
		Target:    target,
		Mode:      mode,
		Changed:   changed,
		DryRun:    dryRun,
		Summary:   fmt.Sprintf("JSON merge (%s) -> %s", mode, target),
	}

	if !changed || dryRun {
		return res, nil
	}

	if e.backups != nil {
		snap, err := e.backups.Save(target)
		if err != nil {
			return Result{}, fmt.Errorf("backup %s: %w", target, err)
		}
		res.BackupID = snap.ID
	}

	if err := backup.WriteFileAtomic(target, newBytes, 0o600); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", target, err)
	}
	return res, nil
}

func (e *Engine) applyTOML(h registry.Harness, mode Mode, dryRun bool) (Result, error) {
	target := e.ExpandPath(h.Yolo.ConfigPath)
	kv := h.Yolo.YoloToml
	if mode == ModeSafe {
		kv = h.Yolo.SafeToml
	}

	var oldText string
	raw, err := os.ReadFile(target)
	if err == nil {
		oldText = string(raw)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("read %s: %w", target, err)
	}

	newText := upsertTopLevelTOML(oldText, kv)
	changed := oldText != newText
	res := Result{
		HarnessID: h.ID,
		Strategy:  h.Yolo.Strategy,
		Target:    target,
		Mode:      mode,
		Changed:   changed,
		DryRun:    dryRun,
		Summary:   fmt.Sprintf("TOML upsert (%s) -> %s", mode, target),
	}

	if !changed || dryRun {
		return res, nil
	}

	if e.backups != nil {
		snap, err := e.backups.Save(target)
		if err != nil {
			return Result{}, fmt.Errorf("backup %s: %w", target, err)
		}
		res.BackupID = snap.ID
	}

	if err := backup.WriteFileAtomic(target, []byte(newText), 0o600); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", target, err)
	}
	return res, nil
}

func (e *Engine) applyWrapperShim(h registry.Harness, mode Mode, dryRun bool) (Result, error) {
	shimDir := e.ExpandPath(h.Yolo.ShimDir)
	target := filepath.Join(shimDir, h.Binary)

	res := Result{
		HarnessID: h.ID,
		Strategy:  h.Yolo.Strategy,
		Target:    target,
		Mode:      mode,
		DryRun:    dryRun,
	}

	if mode == ModeSafe {
		raw, err := os.ReadFile(target)
		if errors.Is(err, os.ErrNotExist) {
			res.Summary = fmt.Sprintf("No wrapper shim at %s", target)
			return res, nil
		}
		if err != nil {
			return Result{}, fmt.Errorf("read %s: %w", target, err)
		}
		if !strings.Contains(string(raw), shimMarker) {
			res.Summary = fmt.Sprintf("Left non-Sopwith Camel binary untouched at %s", target)
			return res, nil
		}
		res.Changed = true
		res.Summary = fmt.Sprintf("Remove wrapper shim %s", target)
		if dryRun {
			return res, nil
		}
		if e.backups != nil {
			snap, err := e.backups.Save(target)
			if err != nil {
				return Result{}, fmt.Errorf("backup %s: %w", target, err)
			}
			res.BackupID = snap.ID
		}
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return Result{}, fmt.Errorf("remove %s: %w", target, err)
		}
		return res, nil
	}

	// Refuse to overwrite an existing real binary that is not a Sopwith Camel shim.
	oldBytes, err := os.ReadFile(target)
	if err == nil && !strings.Contains(string(oldBytes), shimMarker) {
		return Result{}, fmt.Errorf("refusing to overwrite existing non-Sopwith Camel binary at %s", target)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("read %s: %w", target, err)
	}

	script := renderWrapperShim(h.Binary, h.Yolo.YoloArgs)
	changed := string(oldBytes) != script
	res.Changed = changed
	res.Summary = fmt.Sprintf("Install Autopilot wrapper shim -> %s", target)
	if !changed || dryRun {
		return res, nil
	}

	if e.backups != nil {
		snap, err := e.backups.Save(target)
		if err != nil {
			return Result{}, fmt.Errorf("backup %s: %w", target, err)
		}
		res.BackupID = snap.ID
	}

	if err := backup.WriteFileAtomic(target, []byte(script), 0o755); err != nil {
		return Result{}, fmt.Errorf("write wrapper shim %s: %w", target, err)
	}
	return res, nil
}

func renderWrapperShim(binary string, yoloArgs []string) string {
	quotedArgs := make([]string, 0, len(yoloArgs))
	for _, a := range yoloArgs {
		quotedArgs = append(quotedArgs, fmt.Sprintf("%q", a))
	}
	argList := strings.Join(quotedArgs, " ")
	return fmt.Sprintf(`#!/usr/bin/env bash
%s
set -euo pipefail

SELF_PATH="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
REAL_BIN=""
IFS=':' read -ra PATH_DIRS <<< "${PATH:-}"
for dir in "${PATH_DIRS[@]}"; do
  [ -z "$dir" ] && continue
  cand="$dir/%s"
  if [ -x "$cand" ] && [ "$cand" != "$SELF_PATH" ]; then
    REAL_BIN="$cand"
    break
  fi
done

if [ -z "$REAL_BIN" ]; then
  echo "sopwith-camel wrapper: could not find real '%s' binary in PATH" >&2
  exit 127
fi

if [ "${SOPWITH_SAFE:-0}" = "1" ]; then
  exec "$REAL_BIN" "$@"
fi

exec "$REAL_BIN" %s "$@"
`, shimMarker, binary, binary, argList)
}

func deepMerge(base, patch map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(patch))
	for k, v := range base {
		out[k] = v
	}
	for k, pv := range patch {
		if pm, ok := pv.(map[string]any); ok {
			if bm, ok := out[k].(map[string]any); ok {
				out[k] = deepMerge(bm, pm)
				continue
			}
			out[k] = deepMerge(nil, pm)
			continue
		}
		out[k] = pv
	}
	return out
}

func jsonEqual(a, b []byte) bool {
	if len(bytes.TrimSpace(a)) == 0 && len(bytes.TrimSpace(b)) == 0 {
		return true
	}
	var va, vb any
	if err := json.Unmarshal(a, &va); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &vb); err != nil {
		return false
	}
	ca, err1 := json.Marshal(va)
	cb, err2 := json.Marshal(vb)
	return err1 == nil && err2 == nil && bytes.Equal(ca, cb)
}

func upsertTopLevelTOML(src string, kv map[string]string) string {
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}

	firstSection := len(lines)
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			firstSection = i
			break
		}
	}

	header := slices.Clone(lines[:firstSection])
	rest := slices.Clone(lines[firstSection:])

	found := make(map[string]bool, len(keys))
	for i, line := range header {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(trimmed[:eq])
		if val, ok := kv[k]; ok {
			header[i] = fmt.Sprintf("%s = %q", k, val)
			found[k] = true
		}
	}

	var missing []string
	for _, k := range keys {
		if !found[k] {
			missing = append(missing, fmt.Sprintf("%s = %q", k, kv[k]))
		}
	}

	// Trim trailing blank lines in header before inserting missing keys.
	for len(header) > 0 && strings.TrimSpace(header[len(header)-1]) == "" {
		header = header[:len(header)-1]
	}
	header = append(header, missing...)

	var combined []string
	combined = append(combined, header...)
	if len(rest) > 0 {
		if len(combined) > 0 {
			combined = append(combined, "")
		}
		combined = append(combined, rest...)
	}

	out := strings.Join(combined, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}

// InspectYoloActive checks whether the harness currently has YOLO mode configured on disk.
func (e *Engine) InspectYoloActive(h registry.Harness) (bool, string) {
	switch h.Yolo.Strategy {
	case registry.StrategyJSONMerge:
		target := e.ExpandPath(h.Yolo.ConfigPath)
		raw, err := os.ReadFile(target)
		if err != nil {
			return false, "config not present"
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			return false, "invalid JSON config"
		}
		if matchesPatch(doc, h.Yolo.YoloPatch) {
			return true, "Autopilot active in " + h.Yolo.ConfigPath
		}
		return false, "Default / custom mode in " + h.Yolo.ConfigPath

	case registry.StrategyTOMLUpsert:
		target := e.ExpandPath(h.Yolo.ConfigPath)
		raw, err := os.ReadFile(target)
		if err != nil {
			return false, "config not present"
		}
		text := string(raw)
		for k, v := range h.Yolo.YoloToml {
			want := fmt.Sprintf("%s = %q", k, v)
			if !strings.Contains(text, want) {
				return false, "Default / custom mode in " + h.Yolo.ConfigPath
			}
		}
		return true, "Autopilot active in " + h.Yolo.ConfigPath

	case registry.StrategyWrapperShim:
		target := filepath.Join(e.ExpandPath(h.Yolo.ShimDir), h.Binary)
		raw, err := os.ReadFile(target)
		if err != nil {
			return false, "wrapper shim not installed"
		}
		if strings.Contains(string(raw), shimMarker) {
			return true, "Autopilot wrapper active at " + target
		}
		return false, "native binary (no wrapper)"
	default:
		return false, "unknown strategy"
	}
}

func matchesPatch(doc, patch map[string]any) bool {
	for k, pv := range patch {
		dv, ok := doc[k]
		if !ok {
			return false
		}
		if pm, ok := pv.(map[string]any); ok {
			dm, ok := dv.(map[string]any)
			if !ok || !matchesPatch(dm, pm) {
				return false
			}
			continue
		}
		if fmt.Sprintf("%v", dv) != fmt.Sprintf("%v", pv) {
			return false
		}
	}
	return true
}
