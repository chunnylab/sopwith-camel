package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/scanner"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

// Step identifies the active screen in the terminal wizard.
type Step int

const (
	StepWelcome Step = iota
	StepHarnesses
	StepMode
	StepAddons
	StepConfirm
)

// Deps groups the services required by the interactive TUI.
type Deps struct {
	Version      string
	HomeDir      string
	WorkspaceDir string
	DryRun       bool
	Catalog      *registry.Catalog
	Addons       *registry.AddonsCatalog
	Doctor       *doctor.Checker
	Installer    *installer.Service
	Patcher      *configpatch.Engine
	Syncer       *syncer.Engine
}

type harnessItem struct {
	ID        string
	Name      string
	Binary    string
	Installed bool
	Selected  bool
}

type packItem struct {
	ID       string
	Name     string
	Summary  string
	Selected bool
}

// Wizard holds the interactive state machine for sopwith-camel tui.
type Wizard struct {
	deps      Deps
	step      Step
	cursor    int
	notice    string
	scan      scanner.Report
	report    doctor.Report
	harnesses []harnessItem
	modeIndex int // 0 = yolo (Autopilot default), 1 = safe
	packs     []packItem
}

// NewWizard initializes the wizard from current machine state.
func NewWizard(ctx context.Context, deps Deps) *Wizard {
	rep := deps.Doctor.CheckAll(ctx, deps.Catalog)
	scanRep := scanner.Scan(ctx, deps.WorkspaceDir, deps.HomeDir)

	installedMap := make(map[string]bool, len(rep.Harnesses))
	anyInstalled := false
	for _, h := range rep.Harnesses {
		if h.Installed {
			installedMap[h.ID] = true
			anyInstalled = true
		}
	}

	var items []harnessItem
	for _, h := range deps.Catalog.List() {
		inst := installedMap[h.ID]
		sel := inst
		if !anyInstalled && (h.ID == "claude" || h.ID == "codex" || h.ID == "opencode") {
			sel = true
		}
		items = append(items, harnessItem{
			ID:        h.ID,
			Name:      h.Name,
			Binary:    h.Binary,
			Installed: inst,
			Selected:  sel,
		})
	}

	var packs []packItem
	if deps.Addons != nil {
		for _, p := range deps.Addons.ListPacks() {
			packs = append(packs, packItem{
				ID:      p.ID,
				Name:    p.Name,
				Summary: p.Description,
			})
		}
	}

	return &Wizard{
		deps:      deps,
		step:      StepWelcome,
		scan:      scanRep,
		report:    rep,
		harnesses: items,
		modeIndex: 0, // Autopilot-first default per AGENTS.md
		packs:     packs,
	}
}

// RunInteractive enters raw terminal mode on stdin and runs the wizard on stdout.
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
		done, execute := w.HandleKey(key)
		if done {
			if !execute {
				fmt.Fprintln(out, "\nExited without changes.")
				return nil
			}
			return w.Execute(ctx, out)
		}
	}
}

// HandleKey updates wizard state for one keystroke. Returns (done, shouldExecute).
func (w *Wizard) HandleKey(k Key) (bool, bool) {
	w.notice = ""

	if k == KeyQuit {
		return true, false
	}

	switch w.step {
	case StepWelcome:
		if k == KeyEnter {
			w.step = StepHarnesses
			w.cursor = 0
		}
	case StepHarnesses:
		switch k {
		case KeyUp:
			if w.cursor > 0 {
				w.cursor--
			}
		case KeyDown:
			if w.cursor < len(w.harnesses)-1 {
				w.cursor++
			}
		case KeySpace:
			if w.cursor >= 0 && w.cursor < len(w.harnesses) {
				w.harnesses[w.cursor].Selected = !w.harnesses[w.cursor].Selected
			}
		case KeyBack:
			w.step = StepWelcome
			w.cursor = 0
		case KeyEnter:
			if len(w.SelectedHarnesses()) == 0 {
				w.notice = "Select at least one agent with Space before continuing."
				return false, false
			}
			w.step = StepMode
			w.cursor = w.modeIndex
		}
	case StepMode:
		switch k {
		case KeyUp, KeyDown:
			if k == KeyUp {
				w.modeIndex = 0
			} else {
				w.modeIndex = 1
			}
			w.cursor = w.modeIndex
		case KeySpace:
			w.modeIndex = 1 - w.modeIndex
			w.cursor = w.modeIndex
		case KeyBack:
			w.step = StepHarnesses
			w.cursor = 0
		case KeyEnter:
			if len(w.packs) > 0 {
				w.step = StepAddons
				w.cursor = 0
			} else {
				w.step = StepConfirm
				w.cursor = 0
			}
		}
	case StepAddons:
		switch k {
		case KeyUp:
			if w.cursor > 0 {
				w.cursor--
			}
		case KeyDown:
			if w.cursor < len(w.packs)-1 {
				w.cursor++
			}
		case KeySpace:
			if w.cursor >= 0 && w.cursor < len(w.packs) {
				w.packs[w.cursor].Selected = !w.packs[w.cursor].Selected
			}
		case KeyBack:
			w.step = StepMode
			w.cursor = w.modeIndex
		case KeyEnter:
			w.step = StepConfirm
			w.cursor = 0
		}
	case StepConfirm:
		switch k {
		case KeyBack:
			if len(w.packs) > 0 {
				w.step = StepAddons
			} else {
				w.step = StepMode
			}
			w.cursor = 0
		case KeyEnter:
			return true, true
		}
	}

	return false, false
}

// SelectedHarnesses returns the IDs of all toggled harnesses.
func (w *Wizard) SelectedHarnesses() []string {
	var ids []string
	for _, h := range w.harnesses {
		if h.Selected {
			ids = append(ids, h.ID)
		}
	}
	return ids
}

// SelectedPacks returns the IDs of all toggled packs.
func (w *Wizard) SelectedPacks() []string {
	var ids []string
	for _, p := range w.packs {
		if p.Selected {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// SelectedMode returns configpatch.ModeYolo or configpatch.ModeSafe.
func (w *Wizard) SelectedMode() configpatch.Mode {
	if w.modeIndex == 1 {
		return configpatch.ModeSafe
	}
	return configpatch.ModeYolo
}

// Render draws the current step to out.
func (w *Wizard) Render(out io.Writer) {
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	modeTag := ""
	if w.deps.DryRun {
		modeTag = " [DRY-RUN]"
	}
	fmt.Fprintf(&b, "Sopwith Camel v%s · Interactive CLI%s\n", w.deps.Version, modeTag)
	b.WriteString(strings.Repeat("─", 56) + "\n\n")

	switch w.step {
	case StepWelcome:
		b.WriteString("Step 1/5: Machine Scan\n\n")
		fmt.Fprintf(&b, "  Platform:  %s/%s\n", w.report.OS, w.report.Arch)
		fmt.Fprintf(&b, "  Workspace: %s\n", w.scan.Workspace)
		fmt.Fprintf(&b, "  PATH shim: ~/.sopwith-camel/bin (in PATH: %v)\n", w.report.LocalBinInPath)
		installedCount := 0
		for _, h := range w.harnesses {
			if h.Installed {
				installedCount++
			}
		}
		fmt.Fprintf(&b, "  Agents:    %d/%d detected on this machine\n\n", installedCount, len(w.harnesses))
		b.WriteString("  [Enter] Start Setup   [q] Quit\n")

	case StepHarnesses:
		b.WriteString("Step 2/5: Choose AI Coding Agents\n\n")
		for i, h := range w.harnesses {
			pointer := "  "
			if i == w.cursor {
				pointer = "> "
			}
			check := "[ ]"
			if h.Selected {
				check = "[x]"
			}
			status := ""
			if h.Installed {
				status = " (installed)"
			}
			fmt.Fprintf(&b, "%s%s %-22s [%s]%s\n", pointer, check, h.Name, h.ID, status)
		}
		b.WriteString("\n  [Up/Down] Move   [Space] Toggle   [Enter] Next   [b] Back   [q] Quit\n")

	case StepMode:
		b.WriteString("Step 3/5: Permission Mode\n\n")
		modes := []struct {
			title string
			desc  string
		}{
			{"Autopilot (Recommended)", "Agents edit files and run commands right away without prompting."},
			{"Ask First (Safe)", "Agents pause and ask permission before editing files or running commands."},
		}
		for i, m := range modes {
			pointer := "  "
			if i == w.cursor {
				pointer = "> "
			}
			radio := "( )"
			if i == w.modeIndex {
				radio = "(*)"
			}
			fmt.Fprintf(&b, "%s%s %s\n      %s\n", pointer, radio, m.title, m.desc)
		}
		b.WriteString("\n  [Up/Down] Choose   [Enter] Next   [b] Back   [q] Quit\n")

	case StepAddons:
		b.WriteString("Step 4/5: Optional MCP & Skill Packs\n")
		b.WriteString("Leave all unchecked to install harnesses only.\n\n")
		for i, p := range w.packs {
			pointer := "  "
			if i == w.cursor {
				pointer = "> "
			}
			check := "[ ]"
			if p.Selected {
				check = "[x]"
			}
			fmt.Fprintf(&b, "%s%s %-24s %s\n", pointer, check, p.Name, p.Summary)
		}
		b.WriteString("\n  [Up/Down] Move   [Space] Toggle   [Enter] Next   [b] Back   [q] Quit\n")

	case StepConfirm:
		b.WriteString("Step 5/5: Confirm & Install\n\n")
		fmt.Fprintf(&b, "  Agents: %s\n", strings.Join(w.SelectedHarnesses(), ", "))
		modeLabel := "Autopilot (yolo)"
		if w.SelectedMode() == configpatch.ModeSafe {
			modeLabel = "Ask First (safe)"
		}
		fmt.Fprintf(&b, "  Mode:   %s\n", modeLabel)
		packs := w.SelectedPacks()
		if len(packs) == 0 {
			b.WriteString("  Packs:  None (harnesses only)\n")
		} else {
			fmt.Fprintf(&b, "  Packs:  %s\n", strings.Join(packs, ", "))
		}
		if w.deps.DryRun {
			b.WriteString("  Action: Dry-run preview (no files modified)\n")
		}
		b.WriteString("\n  [Enter] Install Now   [b] Back   [q] Quit\n")
	}

	if w.notice != "" {
		fmt.Fprintf(&b, "\n! %s\n", w.notice)
	}

	_, _ = io.WriteString(out, b.String())
}

// Execute runs install, PATH shim setup, optional pack sync, and final doctor summary.
func (w *Wizard) Execute(ctx context.Context, out io.Writer) error {
	fmt.Fprint(out, "\x1b[2J\x1b[H")
	fmt.Fprintf(out, "Sopwith Camel v%s · Installing\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 56))

	ids := w.SelectedHarnesses()
	mode := w.SelectedMode()
	results, err := w.deps.Installer.Install(ctx, installer.Request{
		HarnessIDs: ids,
		Mode:       mode,
		DryRun:     w.deps.DryRun,
	}, func(ev installer.Event) {
		fmt.Fprintf(out, "[%-10s] (%-9s) %s\n", ev.HarnessID, ev.Stage, ev.Message)
	})
	if err != nil {
		return err
	}

	if mode != configpatch.ModeSafe && w.hasWrapperShim(ids) {
		pr, pathErr := w.deps.Patcher.EnsureShimPath("", w.deps.DryRun)
		if pathErr != nil {
			return pathErr
		}
		fmt.Fprintf(out, "[%-10s] (%-9s) %s\n", "path", "shim", pr.Summary)
	}

	if packs := w.SelectedPacks(); len(packs) > 0 && w.deps.Syncer != nil {
		items, syncErr := w.deps.Syncer.Sync(syncer.Request{
			HarnessIDs: ids,
			PackIDs:    packs,
			DryRun:     w.deps.DryRun,
		})
		if syncErr != nil {
			return syncErr
		}
		for _, it := range items {
			fmt.Fprintf(out, "[%-10s] (%-9s) %s: %s\n", it.HarnessID, it.Kind, it.ID, it.Summary)
		}
	}

	fmt.Fprintln(out, "\nDoctor Summary")
	fmt.Fprintln(out, strings.Repeat("─", 56))
	rep := w.deps.Doctor.CheckAll(ctx, w.deps.Catalog)
	for _, h := range rep.Harnesses {
		instState := "missing"
		if h.Installed {
			instState = "installed"
		}
		modeState := "safe"
		if h.YoloActive {
			modeState = "yolo"
		}
		fmt.Fprintf(out, "%-10s %-10s %-6s %s\n", h.ID, instState, modeState, h.YoloDetail)
	}

	failed := 0
	for _, r := range results {
		if r.Status == "failed" {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d agent(s) failed to install", failed)
	}
	fmt.Fprintln(out, "\nDone.")
	return nil
}

func (w *Wizard) hasWrapperShim(ids []string) bool {
	for _, id := range ids {
		if h, ok := w.deps.Catalog.Get(id); ok && h.Yolo.Strategy == registry.StrategyWrapperShim {
			return true
		}
	}
	return false
}
