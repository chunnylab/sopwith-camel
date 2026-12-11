package tui

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configaudit"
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
	auditEng := configaudit.NewEngine(home, addons, store)

	return Deps{
		Version:      "0.3.4",
		HomeDir:      home,
		WorkspaceDir: home,
		DryRun:       true,
		Catalog:      cat,
		Addons:       addons,
		Doctor:       doc,
		Installer:    inst,
		Patcher:      patcher,
		Syncer:       syncEng,
		Audit:        auditEng,
		Backups:      store,
	}
}

func moveToAction(w *Wizard, id string) bool {
	for i, it := range w.menu.items {
		if it.kind == kindAction && it.id == id {
			w.menu.cursor = i
			return true
		}
	}
	return false
}

func moveToItem(w *Wizard, group, id string) bool {
	for i, it := range w.menu.items {
		if it.group == group && it.id == id {
			w.menu.cursor = i
			return true
		}
	}
	return false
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

func TestWizardEnterFirstToggleAndNavigation(t *testing.T) {
	w := NewWizard(context.Background(), testDeps(t))
	if w.screen != ScreenHome {
		t.Fatalf("expected ScreenHome, got %v", w.screen)
	}
	if w.SelectedMode() != configpatch.ModeYolo {
		t.Fatalf("expected Autopilot (yolo) default, got %v", w.SelectedMode())
	}

	// Home -> Install flow -> ScreenAgents
	w.HandleKey(KeyEnter)
	if w.screen != ScreenAgents {
		t.Fatalf("expected ScreenAgents, got %v", w.screen)
	}

	// Pressing Enter on first agent toggles it instead of advancing.
	firstID := w.menu.items[w.menu.cursor].id
	wasOn := w.menu.items[w.menu.cursor].on
	w.HandleKey(KeyEnter)
	if w.screen != ScreenAgents || w.menu.items[w.menu.cursor].on == wasOn {
		t.Fatalf("expected Enter to toggle %s in place", firstID)
	}
	// Toggle it back on.
	w.HandleKey(KeyEnter)

	// Move to bottom "next" action and press Enter -> ScreenMode
	if !moveToAction(w, "next") {
		t.Fatal("missing next action on ScreenAgents")
	}
	w.HandleKey(KeyEnter)
	if w.screen != ScreenMode {
		t.Fatalf("expected ScreenMode, got %v", w.screen)
	}

	// Select Safe with Enter, then back to Autopilot with Enter, then Next -> ScreenAddons
	if !moveToItem(w, "mode", "safe") {
		t.Fatal("missing safe radio")
	}
	w.HandleKey(KeyEnter)
	if w.menu.chosen("mode") != "safe" {
		t.Fatal("expected safe radio selected")
	}
	if !moveToItem(w, "mode", "yolo") {
		t.Fatal("missing yolo radio")
	}
	w.HandleKey(KeyEnter)
	if !moveToAction(w, "next") {
		t.Fatal("missing next action on ScreenMode")
	}
	w.HandleKey(KeyEnter)
	if w.screen != ScreenAddons {
		t.Fatalf("expected ScreenAddons, got %v", w.screen)
	}

	// Verify individual MCP servers and skills are selectable with Enter.
	if !moveToItem(w, "mcp", "context7-mcp") {
		t.Fatal("expected individual MCP context7-mcp in ScreenAddons")
	}
	w.HandleKey(KeyEnter)
	if !moveToItem(w, "skill", "frontend-craft") {
		t.Fatal("expected individual skill frontend-craft in ScreenAddons")
	}
	w.HandleKey(KeyEnter)

	if !moveToAction(w, "next") {
		t.Fatal("missing next action on ScreenAddons")
	}
	w.HandleKey(KeyEnter)
	if w.screen != ScreenConfirm {
		t.Fatalf("expected ScreenConfirm, got %v", w.screen)
	}
	if len(w.mcps) != 1 || w.mcps[0] != "context7-mcp" {
		t.Fatalf("expected context7-mcp selected, got %v", w.mcps)
	}
	if len(w.skills) != 1 || w.skills[0] != "frontend-craft" {
		t.Fatalf("expected frontend-craft selected, got %v", w.skills)
	}

	// Confirm schedules pending install task.
	w.HandleKey(KeyEnter)
	if w.pending == nil {
		t.Fatal("expected pending install task on Confirm")
	}
}

func TestWizardModifyAndScreens(t *testing.T) {
	w := NewWizard(context.Background(), testDeps(t))
	if !moveToAction(w, "modify") {
		t.Fatal("missing modify action on Home")
	}
	w.HandleKey(KeyEnter)
	if w.screen != ScreenAgents {
		t.Fatalf("expected ScreenAgents for modify, got %v", w.screen)
	}
	if !moveToItem(w, "agent", "claude") {
		t.Fatal("missing claude agent")
	}
	w.HandleKey(KeyEnter)
	moveToAction(w, "next")
	w.HandleKey(KeyEnter)
	if w.screen != ScreenModifyAct {
		t.Fatalf("expected ScreenModifyAct, got %v", w.screen)
	}

	// Choose Switch to Safe -> ScreenConfirm -> schedule execModify
	if !moveToAction(w, "mod-safe") {
		t.Fatal("missing mod-safe action")
	}
	w.HandleKey(KeyEnter)
	if w.screen != ScreenConfirm || w.destructive != "safe" {
		t.Fatalf("expected ScreenConfirm with safe, got screen=%v act=%s", w.screen, w.destructive)
	}
	w.HandleKey(KeyEnter)
	if w.pending == nil {
		t.Fatal("expected pending modify task")
	}

	// Check Audit, Rollback, AutoUpdate, Sync screens render cleanly.
	for _, act := range []string{"audit", "rollback", "autoupdate", "sync"} {
		w.goTo(ScreenHome)
		if !moveToAction(w, act) {
			t.Fatalf("missing %s on Home", act)
		}
		w.HandleKey(KeyEnter)
		var buf bytes.Buffer
		w.Render(&buf)
		if buf.Len() == 0 {
			t.Fatalf("empty render for %s", act)
		}
	}
}

func TestWizardCleanInstallAndSmartUninstall(t *testing.T) {
	deps := testDeps(t)
	w := NewWizard(context.Background(), deps)

	// Clean Install flow: Home -> clean-install -> Agents -> Mode -> Addons -> Confirm
	if !moveToAction(w, "clean-install") {
		t.Fatal("missing clean-install on Home")
	}
	w.HandleKey(KeyEnter)
	if w.screen != ScreenAgents || w.flow != flowCleanInstall {
		t.Fatalf("expected ScreenAgents with flowCleanInstall, got screen=%v flow=%v", w.screen, w.flow)
	}
	moveToAction(w, "next")
	w.HandleKey(KeyEnter) // ScreenMode
	moveToAction(w, "next")
	w.HandleKey(KeyEnter) // ScreenAddons
	moveToAction(w, "next")
	w.HandleKey(KeyEnter) // ScreenConfirm
	if w.screen != ScreenConfirm || w.flow != flowCleanInstall {
		t.Fatalf("expected ScreenConfirm for clean-install, got screen=%v flow=%v", w.screen, w.flow)
	}
	if !moveToAction(w, "exec-clean-install") {
		t.Fatal("missing exec-clean-install action on Confirm")
	}
	w.HandleKey(KeyEnter)
	if w.pending == nil {
		t.Fatal("expected pending clean-install task")
	}

	// Smart Uninstall flow via StartScreen
	deps.StartScreen = ScreenUninstall
	wu := NewWizard(context.Background(), deps)
	if wu.screen != ScreenUninstall || wu.flow != flowUninstall {
		t.Fatalf("expected ScreenUninstall, got screen=%v flow=%v", wu.screen, wu.flow)
	}
	if !moveToAction(wu, "next") {
		t.Fatal("missing next on ScreenUninstall")
	}
	wu.HandleKey(KeyEnter)
	if wu.screen != ScreenConfirm {
		t.Fatalf("expected ScreenConfirm from ScreenUninstall, got %v", wu.screen)
	}
	if !moveToAction(wu, "exec-uninstall") {
		t.Fatal("missing exec-uninstall on ScreenConfirm")
	}
	wu.HandleKey(KeyEnter)
	if wu.pending == nil {
		t.Fatal("expected pending uninstall task")
	}
	var out bytes.Buffer
	if err := wu.pending(context.Background(), bytes.NewBuffer(nil), &out); err != nil {
		t.Fatalf("dry-run uninstall failed: %v", err)
	}
	if !strings.Contains(out.String(), "Uninstall complete.") {
		t.Fatalf("expected Uninstall complete in output, got:\n%s", out.String())
	}
}

func TestWizardRunQuit(t *testing.T) {
	w := NewWizard(context.Background(), testDeps(t))
	var out bytes.Buffer
	if err := w.Run(context.Background(), bytes.NewBufferString("q"), &out); err != nil {
		t.Fatalf("Run quit: %v", err)
	}
	if !strings.Contains(out.String(), "Exited.") {
		t.Fatalf("expected clean exit message, got:\n%s", out.String())
	}
}
