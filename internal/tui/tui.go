package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configaudit"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/scanner"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

// Screen identifies the active menu in the terminal app.
type Screen int

const (
	ScreenHome Screen = iota
	ScreenAgents
	ScreenMode
	ScreenAddons
	ScreenConfirm
	ScreenModifyAct
	ScreenAudit
	ScreenRollback
	ScreenAuto
	ScreenSync
	ScreenUninstall
)

type flow int

const (
	flowInstall flow = iota
	flowCleanInstall
	flowAdd
	flowModify
	flowUninstall
)

// Deps groups the services required by the interactive TUI.
type Deps struct {
	Version      string
	HomeDir      string
	WorkspaceDir string
	DryRun       bool
	StartScreen  Screen
	Catalog      *registry.Catalog
	Addons       *registry.AddonsCatalog
	Doctor       *doctor.Checker
	Installer    *installer.Service
	Patcher      *configpatch.Engine
	Syncer       *syncer.Engine
	Audit        *configaudit.Engine
	Backups      *backup.Store
}

// task is work scheduled by a menu action; Run executes it outside raw key handling.
type task func(ctx context.Context, in io.Reader, out io.Writer) error

// Wizard is the state machine behind `sopwith-camel tui`.
type Wizard struct {
	deps   Deps
	screen Screen
	flow   flow
	menu   *menu
	notice string
	scan   scanner.Report
	report doctor.Report

	agents    []string // chosen harness ids for the current flow
	autopilot bool
	packs     []string
	mcps      []string
	skills    []string

	destructive   string // "unregister" or "uninstall" awaiting confirmation
	rollbackID    string
	uOpts         map[string]bool
	uAgents       []string
	exitAfterTask bool

	pending     task
	returnTo    Screen
	quit        bool
	installedID map[string]bool
}

// NewWizard initializes the wizard from current machine state.
func NewWizard(ctx context.Context, deps Deps) *Wizard {
	w := &Wizard{
		deps:      deps,
		autopilot: true, // Autopilot-first default per AGENTS.md
		scan:      scanner.Scan(ctx, deps.WorkspaceDir, deps.HomeDir),
	}
	w.refresh(ctx)
	if deps.StartScreen == ScreenUninstall {
		w.flow = flowUninstall
		w.goTo(ScreenUninstall)
	} else {
		w.goTo(ScreenHome)
	}
	return w
}

func (w *Wizard) refresh(ctx context.Context) {
	w.report = w.deps.Doctor.CheckAll(ctx, w.deps.Catalog)
	w.installedID = map[string]bool{}
	for _, h := range w.report.Harnesses {
		if h.Installed {
			w.installedID[h.ID] = true
		}
	}
}

// RunInteractive enters raw terminal mode on stdin and runs the app on stdout.
func RunInteractive(ctx context.Context, deps Deps) error {
	restore, err := enterRawMode()
	if err != nil {
		return err
	}
	defer restore()

	w := NewWizard(ctx, deps)
	return w.Run(ctx, os.Stdin, os.Stdout)
}

// Run executes the interactive loop against any io.Reader/io.Writer (testable without a TTY).
func (w *Wizard) Run(ctx context.Context, in io.Reader, out io.Writer) error {
	for {
		w.Render(out)
		key, err := ReadKey(in)
		if err != nil {
			if err == io.EOF {
				fmt.Fprintln(out, "\nCancelled.")
				return nil
			}
			return err
		}
		if key == KeyNone {
			continue
		}
		if w.HandleKey(key) {
			fmt.Fprintln(out, "\nExited. Run 'sopwith-camel tui' any time to come back.")
			return nil
		}
		if w.pending == nil {
			continue
		}
		t := w.pending
		w.pending = nil
		fmt.Fprint(out, "\x1b[2J\x1b[H")
		if err := t(ctx, in, out); err != nil {
			fmt.Fprintf(out, "\nError: %v\n", err)
		}
		fmt.Fprint(out, "\n  Press Enter to continue.\n")
		for {
			k, err := ReadKey(in)
			if err != nil {
				fmt.Fprintln(out, "\nCancelled.")
				return nil
			}
			if k == KeyEnter || k == KeyQuit || k == KeyBack {
				break
			}
		}
		if w.exitAfterTask {
			return nil
		}
		w.refresh(ctx)
		w.goTo(w.returnTo)
	}
}

// HandleKey updates state for one keystroke and reports whether the app should exit.
func (w *Wizard) HandleKey(k Key) bool {
	w.notice = ""
	switch k {
	case KeyQuit:
		return true
	case KeyBack:
		w.back()
	case KeyUp:
		w.menu.move(-1)
	case KeyDown:
		w.menu.move(1)
	case KeyEnter, KeySpace:
		if cur, ok := w.menu.current(); ok && k == KeySpace && cur.kind == kindAction {
			break
		}
		if id, isAction := w.menu.activate(); isAction {
			w.capture()
			w.act(id)
		}
	}
	return w.quit
}

// capture stores the current menu's selections into wizard state.
func (w *Wizard) capture() {
	switch w.screen {
	case ScreenAgents:
		w.agents = w.menu.checked("agent")
	case ScreenMode:
		w.autopilot = w.menu.chosen("mode") != "safe"
	case ScreenAddons:
		w.packs = w.menu.checked("pack")
		w.mcps = w.menu.checked("mcp")
		w.skills = w.menu.checked("skill")
	case ScreenUninstall:
		w.uOpts = toSet(w.menu.checked("uopt"))
		w.uAgents = w.menu.checked("uagent")
	}
}

func (w *Wizard) back() {
	w.capture()
	switch w.screen {
	case ScreenHome:
	case ScreenAgents, ScreenAudit, ScreenRollback, ScreenAuto, ScreenSync, ScreenUninstall:
		w.goTo(ScreenHome)
	case ScreenMode:
		w.goTo(ScreenAgents)
	case ScreenAddons:
		if w.flow == flowInstall || w.flow == flowCleanInstall {
			w.goTo(ScreenMode)
		} else {
			w.goTo(ScreenAgents)
		}
	case ScreenConfirm:
		switch {
		case w.rollbackID != "":
			w.goTo(ScreenRollback)
		case w.flow == flowUninstall:
			w.goTo(ScreenUninstall)
		case w.flow == flowModify:
			w.goTo(ScreenModifyAct)
		default:
			w.goTo(ScreenAddons)
		}
	case ScreenModifyAct:
		w.goTo(ScreenAgents)
	}
}

func (w *Wizard) act(id string) {
	switch id {
	case "back":
		w.back()
	case "quit":
		w.quit = true
	case "next":
		w.next()
	default:
		w.dispatch(id)
	}
}

func (w *Wizard) next() {
	switch w.screen {
	case ScreenAgents:
		if len(w.agents) == 0 {
			w.notice = "Pick at least one agent first (highlight it and press Enter)."
			return
		}
		switch w.flow {
		case flowInstall, flowCleanInstall:
			w.goTo(ScreenMode)
		case flowAdd:
			w.goTo(ScreenAddons)
		default:
			w.goTo(ScreenModifyAct)
		}
	case ScreenMode:
		w.goTo(ScreenAddons)
	case ScreenAddons:
		if w.flow == flowAdd && len(w.packs)+len(w.mcps)+len(w.skills) == 0 {
			w.notice = "Pick at least one pack, MCP server, or skill first."
			return
		}
		w.goTo(ScreenConfirm)
	case ScreenUninstall:
		if len(w.uOpts) == 0 && len(w.uAgents) == 0 {
			w.notice = "Select at least one item to remove."
			return
		}
		w.goTo(ScreenConfirm)
	}
}

// SelectedMode returns configpatch.ModeYolo or configpatch.ModeSafe.
func (w *Wizard) SelectedMode() configpatch.Mode {
	if w.autopilot {
		return configpatch.ModeYolo
	}
	return configpatch.ModeSafe
}

// Render draws the current screen to out.
func (w *Wizard) Render(out io.Writer) {
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	tag := ""
	if w.deps.DryRun {
		tag = " [DRY-RUN]"
	}
	fmt.Fprintf(&b, "Sopwith Camel v%s · Interactive CLI%s\n", w.deps.Version, tag)
	b.WriteString(strings.Repeat("─", 60) + "\n\n")
	w.menu.render(&b)
	b.WriteString("\n" + strings.Repeat("─", 60) + "\n")
	b.WriteString("  ↑/↓ move   Enter select   Esc back   q quit\n")
	if w.notice != "" {
		fmt.Fprintf(&b, "\n! %s\n", w.notice)
	}
	_, _ = io.WriteString(out, b.String())
}
