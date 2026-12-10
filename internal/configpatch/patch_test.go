package configpatch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

func TestJSONMergePreservesExistingKeysAndIsIdempotent(t *testing.T) {
	home := t.TempDir()
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, store)

	cat, err := registry.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	claude, _ := cat.Get("claude")

	cfgPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"model":"opus","permissions":{"deny":["Bash(rm -rf /)"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	res1, err := eng.Apply(claude, ModeYolo, false)
	if err != nil {
		t.Fatalf("Apply(1) error = %v", err)
	}
	if !res1.Changed || res1.BackupID == "" {
		t.Fatalf("expected changed=true and backupID, got %+v", res1)
	}

	res2, err := eng.Apply(claude, ModeYolo, false)
	if err != nil {
		t.Fatalf("Apply(2) error = %v", err)
	}
	if res2.Changed {
		t.Fatalf("expected second Apply to be idempotent (changed=false), got %+v", res2)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["model"] != "opus" {
		t.Fatalf("existing key model lost: %+v", parsed)
	}
	perms := parsed["permissions"].(map[string]any)
	if perms["defaultMode"] != "bypassPermissions" {
		t.Fatalf("defaultMode = %v, want bypassPermissions", perms["defaultMode"])
	}
	if len(perms["deny"].([]any)) != 1 {
		t.Fatalf("existing deny rule lost: %+v", perms)
	}
}

func TestJSONMergeRejectsMalformedExistingConfig(t *testing.T) {
	home := t.TempDir()
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, store)
	cat, _ := registry.LoadDefault()
	claude, _ := cat.Get("claude")

	cfgPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := eng.Apply(claude, ModeYolo, false); err == nil {
		t.Fatal("expected error on malformed JSON config, got nil")
	}
}

func TestTOMLUpsertPreservesSectionsAndAvoidsDuplicates(t *testing.T) {
	home := t.TempDir()
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, store)
	cat, _ := registry.LoadDefault()
	codex, _ := cat.Get("codex")

	cfgPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := "model = \"o3\"\n\n[mcp_servers.aws]\ncommand = \"uvx\"\n"
	if err := os.WriteFile(cfgPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := eng.Apply(codex, ModeYolo, false); err != nil {
		t.Fatalf("Apply(yolo) error = %v", err)
	}
	res2, err := eng.Apply(codex, ModeYolo, false)
	if err != nil {
		t.Fatalf("Apply(yolo repeat) error = %v", err)
	}
	if res2.Changed {
		t.Fatalf("expected idempotent TOML upsert, got changed=true")
	}

	gotBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	if !strings.Contains(got, `model = "o3"`) || !strings.Contains(got, `[mcp_servers.aws]`) {
		t.Fatalf("existing TOML content lost:\n%s", got)
	}
	if strings.Count(got, "approval_policy =") != 1 {
		t.Fatalf("expected exactly one approval_policy key:\n%s", got)
	}
	if !strings.Contains(got, `approval_policy = "never"`) || !strings.Contains(got, `sandbox_mode = "danger-full-access"`) {
		t.Fatalf("missing YOLO keys:\n%s", got)
	}
}

func TestWrapperShimCreateAndSafeRemove(t *testing.T) {
	home := t.TempDir()
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, store)
	cat, _ := registry.LoadDefault()
	agy, _ := cat.Get("agy")

	res, err := eng.Apply(agy, ModeYolo, false)
	if err != nil {
		t.Fatalf("Apply(yolo) error = %v", err)
	}
	if !res.Changed {
		t.Fatal("expected wrapper shim creation to report changed=true")
	}

	shimPath := filepath.Join(home, ".sopwith-camel", "bin", "agy")
	raw, err := os.ReadFile(shimPath)
	if err != nil {
		t.Fatalf("read shim: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, shimMarker) || !strings.Contains(content, "--dangerously-skip-permissions") || !strings.Contains(content, "SOPWITH_SAFE") {
		t.Fatalf("unexpected shim content:\n%s", content)
	}

	// Safe mode removes the Sopwith Camel-managed shim cleanly.
	safeRes, err := eng.Apply(agy, ModeSafe, false)
	if err != nil {
		t.Fatalf("Apply(safe) error = %v", err)
	}
	if !safeRes.Changed {
		t.Fatal("expected safe mode to remove shim")
	}
	if _, err := os.Stat(shimPath); !os.IsNotExist(err) {
		t.Fatalf("expected shim to be removed, stat err = %v", err)
	}
}

func TestDryRunDoesNotWriteDisk(t *testing.T) {
	home := t.TempDir()
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, store)
	cat, _ := registry.LoadDefault()
	claude, _ := cat.Get("claude")

	res, err := eng.Apply(claude, ModeYolo, true)
	if err != nil {
		t.Fatalf("Apply(dryRun) error = %v", err)
	}
	if !res.DryRun {
		t.Fatal("expected DryRun=true")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatal("dry-run should not write settings.json")
	}
}
