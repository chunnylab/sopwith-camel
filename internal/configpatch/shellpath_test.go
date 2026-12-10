package configpatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
)

func TestEnsureShimPathBashZshFishAndIdempotent(t *testing.T) {
	home := t.TempDir()
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	eng := NewEngine(home, store)

	// Pre-populate .bashrc without trailing newline and an existing .bash_profile.
	bashrc := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(bashrc, []byte("export EDITOR=nano"), 0o644); err != nil {
		t.Fatal(err)
	}
	bashProfile := filepath.Join(home, ".bash_profile")
	if err := os.WriteFile(bashProfile, []byte("# existing profile\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Dry-run must not modify files.
	dryRes, err := eng.EnsureShimPath("/bin/bash", true)
	if err != nil {
		t.Fatalf("dry-run EnsureShimPath: %v", err)
	}
	if !dryRes.Changed || len(dryRes.Files) != 2 {
		t.Fatalf("unexpected dry-run result: %+v", dryRes)
	}
	gotDry, _ := os.ReadFile(bashrc)
	if strings.Contains(string(gotDry), ".sopwith-camel/bin") {
		t.Fatalf("dry-run modified .bashrc")
	}

	// Live run updates both .bashrc and .bash_profile with backups.
	res, err := eng.EnsureShimPath("/bin/bash", false)
	if err != nil {
		t.Fatalf("EnsureShimPath bash: %v", err)
	}
	if !res.Configured || !res.Changed || len(res.BackupIDs) != 2 {
		t.Fatalf("unexpected live result: %+v", res)
	}
	gotBashrc, _ := os.ReadFile(bashrc)
	if !strings.Contains(string(gotBashrc), pathBlockStart) || !strings.Contains(string(gotBashrc), `export PATH="$HOME/.sopwith-camel/bin:$PATH"`) {
		t.Fatalf("unexpected .bashrc:\n%s", gotBashrc)
	}

	// Second run is idempotent.
	res2, err := eng.EnsureShimPath("/bin/bash", false)
	if err != nil {
		t.Fatalf("second EnsureShimPath: %v", err)
	}
	if res2.Changed || !res2.Configured {
		t.Fatalf("expected idempotent no-op, got %+v", res2)
	}

	// Zsh and Fish targets.
	zshRes, err := eng.EnsureShimPath("/usr/bin/zsh", false)
	if err != nil || !zshRes.Changed {
		t.Fatalf("zsh EnsureShimPath failed: %+v, err=%v", zshRes, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err != nil {
		t.Fatalf("expected .zshrc created: %v", err)
	}

	fishRes, err := eng.EnsureShimPath("/usr/bin/fish", false)
	if err != nil || !fishRes.Changed {
		t.Fatalf("fish EnsureShimPath failed: %+v, err=%v", fishRes, err)
	}
	gotFish, _ := os.ReadFile(filepath.Join(home, ".config", "fish", "config.fish"))
	if !strings.Contains(string(gotFish), `fish_add_path "$HOME/.sopwith-camel/bin"`) {
		t.Fatalf("unexpected fish config:\n%s", gotFish)
	}
}
