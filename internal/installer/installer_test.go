package installer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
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
	patcher := configpatch.NewEngine(home, backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups")))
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

func TestUpdateAndUninstallOfficialCommands(t *testing.T) {
	home := t.TempDir()
	cat, err := registry.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	patcher := configpatch.NewEngine(home, backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups")))
	svc := NewService(cat, patcher)
	fs := &fakeShell{}
	svc.shell = fs
	binInstalled := true
	svc.lookPath = func(bin string) (string, error) {
		if bin == "agy" {
			if binInstalled {
				return "/home/test/.local/bin/agy", nil
			}
			return "", os.ErrNotExist
		}
		if bin == "rm" {
			return "/usr/bin/rm", nil
		}
		return "", os.ErrNotExist
	}

	// Create Autopilot shim first.
	h, _ := cat.Get("agy")
	if _, err := patcher.Apply(h, configpatch.ModeYolo, false); err != nil {
		t.Fatalf("apply shim: %v", err)
	}

	updRes, err := svc.Update(context.Background(), []string{"agy"}, false)
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if len(updRes) != 1 || updRes[0].Status != "updated" || updRes[0].InstallCommand != "agy update" {
		t.Fatalf("unexpected Update() result: %+v", updRes)
	}

	// Unregister removes shim/config without running CLI uninstall.
	unregRes, err := svc.Unregister(context.Background(), []string{"agy"}, false)
	if err != nil {
		t.Fatalf("Unregister() error = %v", err)
	}
	if len(unregRes) != 1 || unregRes[0].Status != "unregistered" {
		t.Fatalf("unexpected Unregister() result: %+v", unregRes)
	}
	shimPath := filepath.Join(home, ".sopwith-camel", "bin", "agy")
	if _, err := os.Stat(shimPath); !os.IsNotExist(err) {
		t.Fatalf("expected shim %s removed on Unregister", shimPath)
	}

	// Re-apply shim, then test Uninstall when binary is actually removed.
	if _, err := patcher.Apply(h, configpatch.ModeYolo, false); err != nil {
		t.Fatalf("re-apply shim: %v", err)
	}
	binInstalled = false
	unRes, err := svc.Uninstall(context.Background(), []string{"agy"}, false)
	if err != nil {
		t.Fatalf("Uninstall() error = %v", err)
	}
	if len(unRes) != 1 || unRes[0].Status != "uninstalled" {
		t.Fatalf("unexpected Uninstall() result: %+v", unRes)
	}
}

func TestWindowsShellRouting(t *testing.T) {
	bin, args := shellCommandForOS("windows", "npm install -g @openai/codex")
	if bin != "cmd.exe" || len(args) != 2 || args[0] != "/C" {
		t.Fatalf("expected cmd.exe /C on windows, got %q %v", bin, args)
	}
	bin, args = shellCommandForOS("linux", "echo ok")
	if bin != "bash" || len(args) != 2 || args[0] != "-lc" {
		t.Fatalf("expected bash -lc on linux, got %q %v", bin, args)
	}
	if methodSupportedOnOS("windows", registry.InstallMethod{Kind: "shell"}) {
		t.Fatalf("expected unix shell method to be skipped on windows")
	}
	if !methodSupportedOnOS("windows", registry.InstallMethod{Kind: "npm"}) {
		t.Fatalf("expected npm method to be supported on windows")
	}
}

type scriptedShell struct {
	ran  []string
	fail map[string]bool
}

func (s *scriptedShell) RunShell(_ context.Context, command string) (string, error) {
	s.ran = append(s.ran, command)
	if s.fail[command] {
		return "unknown command", os.ErrInvalid
	}
	return "ok", nil
}

func TestUpdateFallsBackToNextMethodWhenFirstFails(t *testing.T) {
	home := t.TempDir()
	cat, _ := registry.LoadDefault()
	patcher := configpatch.NewEngine(home, backup.NewStore(filepath.Join(home, "b")))
	svc := NewService(cat, patcher)
	sh := &scriptedShell{fail: map[string]bool{"codex update": true}}
	svc.shell = sh
	svc.lookPath = func(bin string) (string, error) { return "/usr/bin/" + bin, nil }

	res, err := svc.Update(context.Background(), []string{"codex"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Status != "updated" {
		t.Fatalf("status = %q (%s), want updated via fallback; ran %v", res[0].Status, res[0].Error, sh.ran)
	}
	if len(sh.ran) != 2 || sh.ran[1] != "npm install -g @openai/codex@latest" {
		t.Fatalf("expected fallback to npm @latest, ran %v", sh.ran)
	}
}

func TestUpdateFailsOnlyWhenAllMethodsFail(t *testing.T) {
	home := t.TempDir()
	cat, _ := registry.LoadDefault()
	patcher := configpatch.NewEngine(home, backup.NewStore(filepath.Join(home, "b")))
	svc := NewService(cat, patcher)
	svc.shell = &scriptedShell{fail: map[string]bool{
		"codex update":                        true,
		"npm install -g @openai/codex@latest": true,
	}}
	svc.lookPath = func(bin string) (string, error) { return "/usr/bin/" + bin, nil }

	res, _ := svc.Update(context.Background(), []string{"codex"}, false)
	if res[0].Status != "failed" || res[0].Error == "" {
		t.Fatalf("want failed with error, got %+v", res[0])
	}
}

func TestMethodSupportedOnOSAndPowerShellCommand(t *testing.T) {
	ps := registry.InstallMethod{Kind: "powershell", Command: "irm https://claude.ai/install.ps1 | iex"}
	sh := registry.InstallMethod{Kind: "shell", Command: "curl -fsSL https://claude.ai/install.sh | bash"}

	if !methodSupportedOnOS("windows", ps) || methodSupportedOnOS("linux", ps) {
		t.Fatalf("powershell support mismatch")
	}
	if methodSupportedOnOS("windows", sh) || !methodSupportedOnOS("linux", sh) {
		t.Fatalf("shell support mismatch")
	}
	if got := commandForMethod(ps); !strings.Contains(got, "powershell -NoProfile -ExecutionPolicy Bypass -Command") {
		t.Fatalf("unexpected powershell command: %s", got)
	}
	if got := formatMissingToolsError("install", nil); strings.Contains(got, "missing prerequisite tools:") || !strings.Contains(got, "no native install method") {
		t.Fatalf("unexpected empty missing error: %q", got)
	}
}

func TestParseWSLDistrosAndWrapCommand(t *testing.T) {
	raw := "U\x00b\x00u\x00n\x00t\x00u\x00\r\x00\n\x00D\x00e\x00b\x00i\x00a\x00n\x00\r\x00\n\x00"
	got := parseWSLDistros(raw)
	if len(got) != 2 || got[0] != "Ubuntu" || got[1] != "Debian" {
		t.Fatalf("unexpected distros: %#v", got)
	}
	wrapped := wrapWSLCommand("curl -fsSL https://cursor.com/install | bash")
	if !strings.HasPrefix(wrapped, "wsl -e bash -lc ") {
		t.Fatalf("unexpected wrapped wsl command: %s", wrapped)
	}
}
