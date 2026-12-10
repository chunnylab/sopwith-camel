package syncer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

func TestSyncPackAcrossAllSixTier1Harnesses(t *testing.T) {
	home := t.TempDir()
	ac, err := registry.LoadDefaultAddons()
	if err != nil {
		t.Fatal(err)
	}
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, ac, store)

	// Pre-seed Claude config with unrelated keys to prove preservation.
	claudeCfg := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claudeCfg, []byte(`{"numStartups":42,"mcpServers":{"existing":{"command":"echo"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	allHarnesses := []string{"claude", "agy", "codex", "opencode", "cursor", "copilot"}
	items, err := eng.Sync(Request{
		HarnessIDs: allHarnesses,
		PackIDs:    []string{"frontend-pack"},
		AddonIDs:   []string{"aws-mcp"},
		DryRun:     false,
	})
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	for _, it := range items {
		if it.Error != "" {
			t.Fatalf("unexpected item error: %+v", it)
		}
	}

	// Verify Claude JSON merge preserved existing keys and added playwright-mcp & aws-mcp.
	rawClaude, err := os.ReadFile(claudeCfg)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawClaude, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["numStartups"].(float64) != 42 {
		t.Fatalf("lost unrelated key in ~/.claude.json")
	}
	servers := parsed["mcpServers"].(map[string]any)
	for _, want := range []string{"existing", "playwright-mcp", "context7-mcp", "aws-mcp"} {
		if _, ok := servers[want]; !ok {
			t.Errorf("missing MCP %q in ~/.claude.json", want)
		}
	}

	// Verify Codex TOML section created cleanly.
	codexRaw, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(codexRaw), "[mcp_servers.aws-mcp]") {
		t.Fatalf("missing [mcp_servers.aws-mcp] in codex config.toml:\n%s", codexRaw)
	}

	// Verify OpenCode local format.
	ocRaw, err := os.ReadFile(filepath.Join(home, ".config", "opencode", "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ocRaw), `"type": "local"`) {
		t.Fatalf("expected OpenCode local MCP format:\n%s", ocRaw)
	}

	// Verify skill symlinked into ~/.claude/skills/frontend-craft and ~/.gemini/skills/frontend-craft.
	for _, link := range []string{
		filepath.Join(home, ".claude", "skills", "frontend-craft"),
		filepath.Join(home, ".gemini", "skills", "frontend-craft"),
	} {
		if _, err := os.Stat(filepath.Join(link, "SKILL.md")); err != nil {
			t.Errorf("expected linked SKILL.md at %s: %v", link, err)
		}
	}

	// Verify second run is 100% idempotent (changed=false for all items).
	items2, err := eng.Sync(Request{
		HarnessIDs: allHarnesses,
		PackIDs:    []string{"frontend-pack"},
		AddonIDs:   []string{"aws-mcp"},
		DryRun:     false,
	})
	if err != nil {
		t.Fatalf("Sync(2) error = %v", err)
	}
	for _, it := range items2 {
		if it.Changed {
			t.Errorf("expected second Sync to be idempotent, got changed=true for %+v", it)
		}
	}
}

func TestSyncDryRunLeavesDiskUntouched(t *testing.T) {
	home := t.TempDir()
	ac, _ := registry.LoadDefaultAddons()
	eng := NewEngine(home, ac, nil)

	items, err := eng.Sync(Request{
		HarnessIDs: []string{"claude", "codex"},
		PackIDs:    []string{"cloud-devops-pack"},
		DryRun:     true,
	})
	if err != nil {
		t.Fatalf("Sync(dryRun) error = %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected dry-run items")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); !os.IsNotExist(err) {
		t.Fatal("dry-run should not write ~/.claude.json")
	}
}

func TestSyncMemoryMCPInjectsAbsoluteEnvAndInspectInstalledFindsIt(t *testing.T) {
	home := t.TempDir()
	ac, err := registry.LoadDefaultAddons()
	if err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(home, ac, nil)

	items, err := eng.Sync(Request{
		HarnessIDs: []string{"claude", "agy", "codex"},
		AddonIDs:   []string{"memory-mcp"},
		SkillIDs:   []string{"frontend-craft"},
		DryRun:     false,
	})
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	for _, it := range items {
		if it.Error != "" {
			t.Fatalf("item error: %+v", it)
		}
	}

	wantPath := filepath.Join(home, ".agents", "memory.jsonl")
	rawClaude, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawClaude), wantPath) {
		t.Fatalf("expected absolute MEMORY_FILE_PATH %q in ~/.claude.json:\n%s", wantPath, rawClaude)
	}

	rawCodex, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCodex), "[mcp_servers.memory-mcp.env]") || !strings.Contains(string(rawCodex), wantPath) {
		t.Fatalf("expected [mcp_servers.memory-mcp.env] in codex config.toml:\n%s", rawCodex)
	}

	rep := eng.InspectInstalled([]string{"claude", "agy", "codex"})
	if len(rep.Addons["memory-mcp"]) != 3 {
		t.Fatalf("InspectInstalled memory-mcp = %v, want 3 harnesses", rep.Addons["memory-mcp"])
	}
	if len(rep.Skills["frontend-craft"]) != 3 {
		t.Fatalf("InspectInstalled frontend-craft = %v, want 3 harnesses", rep.Skills["frontend-craft"])
	}
}

func TestSyncPreservesExistingAlias(t *testing.T) {
	home := t.TempDir()
	cat, err := registry.LoadDefaultAddons()
	if err != nil {
		t.Fatal(err)
	}
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, cat, store)

	// Pre-populate claude and codex with un-suffixed "github" alias.
	claudeCfg := `{"mcpServers":{"github":{"command":"npx","args":["custom-github"]}}}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(claudeCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	codexCfg := "[mcp_servers.github]\ncommand = \"npx\"\n"
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(codexCfg), 0o600); err != nil {
		t.Fatal(err)
	}

	items, err := eng.Sync(Request{
		HarnessIDs: []string{"claude", "codex"},
		AddonIDs:   []string{"github-mcp"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Error != "" {
			t.Fatalf("unexpected error: %v", it.Error)
		}
		if it.Changed {
			t.Fatalf("expected existing alias to prevent duplicate write for %s, got changed=true", it.HarnessID)
		}
	}

	gotClaude, _ := os.ReadFile(filepath.Join(home, ".claude.json"))
	if strings.Contains(string(gotClaude), "github-mcp") {
		t.Fatalf("claude config should not contain duplicate github-mcp:\n%s", gotClaude)
	}
	gotCodex, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if strings.Contains(string(gotCodex), "github-mcp") {
		t.Fatalf("codex config should not contain duplicate github-mcp:\n%s", gotCodex)
	}
}
