package doctor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

func TestCheckAllReportsInstalledAndYoloStatus(t *testing.T) {
	home := t.TempDir()
	cat, err := registry.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	patcher := configpatch.NewEngine(home, backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups")))
	claude, _ := cat.Get("claude")
	if _, err := patcher.Apply(claude, configpatch.ModeYolo, false); err != nil {
		t.Fatal(err)
	}

	chk := NewChecker(home, patcher)
	chk.lookPath = func(bin string) (string, error) {
		if bin == "claude" {
			return "/usr/local/bin/claude", nil
		}
		return "", os.ErrNotExist
	}
	chk.runVer = func(_ context.Context, _ string, _ []string) (string, error) {
		return "2.1.300 (Claude Code)\n", nil
	}
	chk.isRoot = func() bool { return true }

	rep := chk.CheckAll(context.Background(), cat)
	if len(rep.Harnesses) != 6 {
		t.Fatalf("len(Harnesses) = %d, want 6", len(rep.Harnesses))
	}

	var claudeStatus HarnessStatus
	for _, h := range rep.Harnesses {
		if h.ID == "claude" {
			claudeStatus = h
		}
	}
	if !claudeStatus.Installed || claudeStatus.Version != "2.1.300 (Claude Code)" {
		t.Fatalf("unexpected claude status: %+v", claudeStatus)
	}
	if !claudeStatus.YoloActive {
		t.Fatalf("expected claude YoloActive=true, got %+v", claudeStatus)
	}
	if !claudeStatus.RootWarning {
		t.Fatalf("expected claude RootWarning=true when isRoot=true")
	}
}
