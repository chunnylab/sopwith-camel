package tui

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

func testDeps(t *testing.T) Deps {
	t.Helper()
	home := t.TempDir()
	cat, err := registry.LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault: %v", err)
	}
	addons, err := registry.LoadDefaultAddons()
	if err != nil {
		t.Fatalf("LoadDefaultAddons: %v", err)
	}
	store := backup.NewStore(filepath.Join(home, ".sopwith-camel", "backups"))
	patcher := configpatch.NewEngine(home, store)
	doc := doctor.NewChecker(home, patcher)
	inst := installer.NewService(cat, patcher)
	syncEng := syncer.NewEngine(home, addons, store)

	return Deps{
		Version:      "0.2.0",
		HomeDir:      home,
		WorkspaceDir: home,
		DryRun:       true,
		Catalog:      cat,
		Addons:       addons,
		Doctor:       doc,
		Installer:    inst,
		Patcher:      patcher,
		Syncer:       syncEng,
	}
}

func TestReadKey(t *testing.T) {
	input := bytes.NewBufferString("\x1b[A\x1b[B \rjqb\x1b")
	want := []Key{KeyUp, KeyDown, KeySpace, KeyEnter, KeyDown, KeyQuit, KeyBack, KeyBack}
	for i, w := range want {
		got, err := ReadKey(input)
		if err != nil {
			t.Fatalf("step %d ReadKey: %v", i, err)
		}
		if got != w {
			t.Fatalf("step %d: got %v, want %v", i, got, w)
		}
	}
}

func TestWizardAutopilotDefaultAndNavigation(t *testing.T) {
	w := NewWizard(context.Background(), testDeps(t))
	if w.SelectedMode() != configpatch.ModeYolo {
		t.Fatalf("expected Autopilot (yolo) default, got %v", w.SelectedMode())
	}

	// StepWelcome -> StepHarnesses
	done, exec := w.HandleKey(KeyEnter)
	if done || exec || w.step != StepHarnesses {
		t.Fatalf("expected StepHarnesses, got step=%v done=%v exec=%v", w.step, done, exec)
	}

	// StepHarnesses -> StepMode -> toggle Safe -> Back -> StepMode -> back to Autopilot -> StepAddons -> StepConfirm
	w.HandleKey(KeyEnter)
	if w.step != StepMode {
		t.Fatalf("expected StepMode, got %v", w.step)
	}
	w.HandleKey(KeyDown)
	if w.SelectedMode() != configpatch.ModeSafe {
		t.Fatalf("expected Safe after KeyDown")
	}
	w.HandleKey(KeyUp)
	if w.SelectedMode() != configpatch.ModeYolo {
		t.Fatalf("expected Autopilot after KeyUp")
	}
	w.HandleKey(KeyEnter)
	if w.step != StepAddons {
		t.Fatalf("expected StepAddons, got %v", w.step)
	}
	w.HandleKey(KeyEnter)
	if w.step != StepConfirm {
		t.Fatalf("expected StepConfirm, got %v", w.step)
	}

	done, exec = w.HandleKey(KeyEnter)
	if !done || !exec {
		t.Fatalf("expected execute on confirm Enter, got done=%v exec=%v", done, exec)
	}
}

func TestWizardRunDryRunAndQuit(t *testing.T) {
	w := NewWizard(context.Background(), testDeps(t))
	var out bytes.Buffer
	// Enter (Welcome) -> Enter (Harnesses) -> Enter (Mode) -> Enter (Addons) -> Enter (Confirm & Execute)
	in := bytes.NewBufferString("\r\r\r\r\r")
	if err := w.Run(context.Background(), in, &out); err != nil {
		t.Fatalf("Run dry-run: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "Doctor Summary") || !strings.Contains(text, "Done.") {
		t.Fatalf("expected Doctor Summary and Done in output, got:\n%s", text)
	}

	w2 := NewWizard(context.Background(), testDeps(t))
	var out2 bytes.Buffer
	if err := w2.Run(context.Background(), bytes.NewBufferString("q"), &out2); err != nil {
		t.Fatalf("Run quit: %v", err)
	}
	if !strings.Contains(out2.String(), "Exited without changes.") {
		t.Fatalf("expected clean exit message, got:\n%s", out2.String())
	}
}
