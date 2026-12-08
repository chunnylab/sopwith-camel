package installer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/crewfitter/crewfitter/internal/backup"
	"github.com/crewfitter/crewfitter/internal/configpatch"
	"github.com/crewfitter/crewfitter/internal/registry"
)

type fakeShell struct {
	ran []string
}

func (f *fakeShell) RunShell(_ context.Context, command string) (string, error) {
	f.ran = append(f.ran, command)
	return "ok", nil
}

func TestInstallDryRunAndLiveExecution(t *testing.T) {
	home := t.TempDir()
	cat, err := registry.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	patcher := configpatch.NewEngine(home, backup.NewStore(filepath.Join(home, ".crewfitter", "backups")))
	svc := NewService(cat, patcher)
	fs := &fakeShell{}
	svc.shell = fs
	svc.lookPath = func(bin string) (string, error) {
		if bin == "curl" || bin == "bash" {
			return "/usr/bin/" + bin, nil
		}
		return "", os.ErrNotExist
	}

	// Dry-run should not run shell commands or write files.
	dryRes, err := svc.Install(context.Background(), Request{
		HarnessIDs: []string{"claude"},
		Mode:       configpatch.ModeYolo,
		DryRun:     true,
	}, nil)
	if err != nil {
		t.Fatalf("dry-run Install() error = %v", err)
	}
	if len(fs.ran) != 0 {
		t.Fatalf("dry-run executed shell commands: %v", fs.ran)
	}
	if dryRes[0].Status != "dry_run" {
		t.Fatalf("status = %q, want dry_run", dryRes[0].Status)
	}

	// Live install runs shell command and writes YOLO config.
	liveRes, err := svc.Install(context.Background(), Request{
		HarnessIDs: []string{"claude"},
		Mode:       configpatch.ModeYolo,
		DryRun:     false,
	}, nil)
	if err != nil {
		t.Fatalf("live Install() error = %v", err)
	}
	if len(fs.ran) != 1 {
		t.Fatalf("expected 1 shell command, got %d", len(fs.ran))
	}
	if liveRes[0].Status != "installed" || liveRes[0].ConfigResult == nil || !liveRes[0].ConfigResult.Changed {
		t.Fatalf("unexpected live result: %+v", liveRes[0])
	}
}

func TestInstallRejectsUnknownHarnessID(t *testing.T) {
	home := t.TempDir()
	cat, _ := registry.LoadDefault()
	svc := NewService(cat, configpatch.NewEngine(home, nil))
	if _, err := svc.Install(context.Background(), Request{HarnessIDs: []string{"does-not-exist"}}, nil); err == nil {
		t.Fatal("expected error for unknown harness ID, got nil")
	}
}
