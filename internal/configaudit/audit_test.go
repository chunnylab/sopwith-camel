package configaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

func TestAuditFixesBloatWithBackups(t *testing.T) {
	home := t.TempDir()
	cat, err := registry.LoadDefaultAddons()
	if err != nil {
		t.Fatal(err)
	}
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, cat, store)

	// 1. JSON duplicate alias pair in ~/.claude.json
	claudePath := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claudePath, []byte(`{"mcpServers":{"github":{"command":"npx"},"github-mcp":{"command":"npx"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Codex TOML duplicate section + alias pair + blank bloat
	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	codexPath := filepath.Join(codexDir, "config.toml")
	codexRaw := "[mcp_servers.memory]\ncommand = \"npx\"\n\n\n\n\n[mcp_servers.memory-mcp]\ncommand = \"npx\"\n\n[mcp_servers.memory-mcp.env]\nMEMORY_FILE_PATH = \"/tmp/m\"\n\n[mcp_servers.extra]\ncommand = \"old\"\n\n[mcp_servers.extra]\ncommand = \"new\"\n"
	if err := os.WriteFile(codexPath, []byte(codexRaw), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3. Broken skill symlink
	skillsDir := filepath.Join(home, ".claude", "skills")
	if err := os.MkdirAll(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(skillsDir, "broken-skill")
	if err := os.Symlink(filepath.Join(home, ".agents", "skills", "missing"), dangling); err != nil {
		t.Fatal(err)
	}

	rep := eng.Run(Options{Fix: true})
	if rep.FixedCount < 4 {
		t.Fatalf("expected at least 4 fixed findings, got %+v", rep)
	}

	gotClaude, _ := os.ReadFile(claudePath)
	if strings.Contains(string(gotClaude), "github-mcp") || !strings.Contains(string(gotClaude), `"github"`) {
		t.Fatalf("expected github-mcp removed and github kept in claude.json:\n%s", gotClaude)
	}

	gotCodex, _ := os.ReadFile(codexPath)
	if strings.Contains(string(gotCodex), "memory-mcp") || strings.Contains(string(gotCodex), `command = "old"`) || strings.Contains(string(gotCodex), "\n\n\n") {
		t.Fatalf("unexpected bloat left in codex config.toml:\n%s", gotCodex)
	}
	if !strings.Contains(string(gotCodex), `command = "new"`) {
		t.Fatalf("expected latest duplicate section kept:\n%s", gotCodex)
	}

	if _, err := os.Lstat(dangling); !os.IsNotExist(err) {
		t.Fatalf("expected dangling symlink removed")
	}

	snaps, err := store.List()
	if err != nil || len(snaps) < 2 {
		t.Fatalf("expected backups saved for modified files, got %v (err=%v)", snaps, err)
	}
}

func TestAuditReportsInvalidJSONWithoutOverwriting(t *testing.T) {
	home := t.TempDir()
	cat, err := registry.LoadDefaultAddons()
	if err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(home, cat, backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups")))

	claudePath := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claudePath, []byte(`{"mcpServers": broken`), 0o600); err != nil {
		t.Fatal(err)
	}

	rep := eng.Run(Options{Fix: true})
	if len(rep.Findings) != 1 || rep.Findings[0].Kind != "invalid_json" || rep.Findings[0].Fixed {
		t.Fatalf("expected unfixed invalid_json finding, got %+v", rep.Findings)
	}
}
