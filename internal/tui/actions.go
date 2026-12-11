package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/autoupdate"
	"github.com/sopwith-camel/sopwith-camel/internal/configaudit"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/setupsync"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

func (w *Wizard) dispatch(id string) {
	if snapID, ok := strings.CutPrefix(id, "snap:"); ok {
		w.rollbackID = snapID
		w.goTo(ScreenConfirm)
		return
	}

	switch id {
	case "install":
		w.flow = flowInstall
		w.agents = nil
		w.packs, w.mcps, w.skills = nil, nil, nil
		w.rollbackID = ""
		w.goTo(ScreenAgents)
	case "clean-install":
		w.flow = flowCleanInstall
		w.agents = nil
		w.packs, w.mcps, w.skills = nil, nil, nil
		w.rollbackID = ""
		w.goTo(ScreenAgents)
	case "add":
		w.flow = flowAdd
		w.agents = nil
		w.packs, w.mcps, w.skills = nil, nil, nil
		w.rollbackID = ""
		w.goTo(ScreenAgents)
	case "modify":
		w.flow = flowModify
		w.agents = nil
		w.rollbackID = ""
		w.goTo(ScreenAgents)
	case "audit":
		w.goTo(ScreenAudit)
	case "rollback":
		w.rollbackID = ""
		w.goTo(ScreenRollback)
	case "autoupdate":
		w.goTo(ScreenAuto)
	case "sync":
		w.goTo(ScreenSync)
	case "uninstall":
		w.flow = flowUninstall
		w.uOpts = nil
		w.uAgents = nil
		w.rollbackID = ""
		w.goTo(ScreenUninstall)

	case "mod-update", "mod-yolo", "mod-safe", "mod-unregister", "mod-uninstall":
		w.destructive = strings.TrimPrefix(id, "mod-")
		w.goTo(ScreenConfirm)

	case "exec-install":
		w.schedule(ScreenHome, func(ctx context.Context, _ io.Reader, out io.Writer) error {
			return w.Execute(ctx, out)
		})
	case "exec-clean-install":
		w.schedule(ScreenHome, func(ctx context.Context, _ io.Reader, out io.Writer) error {
			return w.execCleanInstall(ctx, out)
		})
	case "exec-uninstall":
		w.schedule(ScreenHome, func(ctx context.Context, _ io.Reader, out io.Writer) error {
			return w.execUninstall(ctx, out)
		})
	case "exec-sync":
		w.schedule(ScreenHome, func(_ context.Context, _ io.Reader, out io.Writer) error {
			return w.execSync(out)
		})
	case "exec-modify":
		w.schedule(ScreenHome, w.execModify)
	case "exec-rollback":
		snapID := w.rollbackID
		w.rollbackID = ""
		w.schedule(ScreenRollback, func(_ context.Context, _ io.Reader, out io.Writer) error {
			return w.execRollback(snapID, out)
		})
	case "audit-fix":
		w.schedule(ScreenAudit, func(_ context.Context, _ io.Reader, out io.Writer) error {
			return w.execAuditFix(out)
		})

	case "auto-run":
		w.schedule(ScreenAuto, w.execAutoRun)
	case "auto-enable":
		w.schedule(ScreenAuto, func(ctx context.Context, _ io.Reader, out io.Writer) error {
			return w.execAutoToggle(ctx, true, out)
		})
	case "auto-disable":
		w.schedule(ScreenAuto, func(ctx context.Context, _ io.Reader, out io.Writer) error {
			return w.execAutoToggle(ctx, false, out)
		})

	case "sync-login":
		w.schedule(ScreenSync, w.execSyncLogin)
	case "sync-status":
		w.schedule(ScreenSync, w.execSyncStatus)
	case "sync-push":
		w.schedule(ScreenSync, w.execSyncPush)
	case "sync-pull":
		w.schedule(ScreenSync, w.execSyncPull)
	}
}

func (w *Wizard) schedule(returnTo Screen, t task) {
	w.returnTo = returnTo
	w.pending = t
}

// Execute runs install, PATH shim setup, optional pack/MCP/skill sync, and final doctor summary.
func (w *Wizard) Execute(ctx context.Context, out io.Writer) error {
	return w.execInstall(ctx, out, false)
}

func (w *Wizard) execCleanInstall(ctx context.Context, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Clean Install (Reset & Reinstall)\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))

	if len(w.agents) > 0 {
		res, err := w.deps.Installer.Unregister(ctx, w.agents, w.deps.DryRun)
		if err != nil {
			return err
		}
		printItemResults(out, res)
	}
	if w.deps.Audit != nil {
		rep := w.deps.Audit.Run(configaudit.Options{Fix: !w.deps.DryRun, DryRun: w.deps.DryRun})
		fmt.Fprintf(out, "[%-10s] checked %d target(s), %d fixed\n", "audit", rep.CheckedFiles, rep.FixedCount)
	}
	fmt.Fprintln(out)
	return w.execInstall(ctx, out, true)
}

func (w *Wizard) execInstall(ctx context.Context, out io.Writer, forceReinstall bool) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Installing\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))

	ids := w.agents
	mode := w.SelectedMode()
	results, err := w.deps.Installer.Install(ctx, installer.Request{
		HarnessIDs:     ids,
		Mode:           mode,
		DryRun:         w.deps.DryRun,
		ForceReinstall: forceReinstall,
	}, func(ev installer.Event) {
		fmt.Fprintf(out, "[%-10s] (%-9s) %s\n", ev.HarnessID, ev.Stage, ev.Message)
	})
	if err != nil {
		return err
	}

	okIDs := successfulIDs(results, ids)
	if mode != configpatch.ModeSafe && w.hasWrapperShim(okIDs) {
		pr, pathErr := w.deps.Patcher.EnsureShimPath("", w.deps.DryRun)
		if pathErr != nil {
			return pathErr
		}
		fmt.Fprintf(out, "[%-10s] (%-9s) %s\n", "path", "shim", pr.Summary)
	}

	if len(w.packs)+len(w.mcps)+len(w.skills) > 0 && len(okIDs) > 0 && w.deps.Syncer != nil {
		items, syncErr := w.deps.Syncer.Sync(syncer.Request{
			HarnessIDs: okIDs,
			PackIDs:    w.packs,
			AddonIDs:   w.mcps,
			SkillIDs:   w.skills,
			DryRun:     w.deps.DryRun,
		})
		if syncErr != nil {
			return syncErr
		}
		for _, it := range items {
			fmt.Fprintf(out, "[%-10s] (%-9s) %s: %s\n", it.HarnessID, it.Kind, it.ID, it.Summary)
		}
	}

	w.printDoctor(ctx, out)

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

func (w *Wizard) execSync(out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Syncing MCP & Skills\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	if w.deps.Syncer == nil {
		return fmt.Errorf("sync engine unavailable")
	}
	items, err := w.deps.Syncer.Sync(syncer.Request{
		HarnessIDs: w.agents,
		PackIDs:    w.packs,
		AddonIDs:   w.mcps,
		SkillIDs:   w.skills,
		DryRun:     w.deps.DryRun,
	})
	if err != nil {
		return err
	}
	for _, it := range items {
		fmt.Fprintf(out, "[%-10s] (%-9s) %s: %s\n", it.HarnessID, it.Kind, it.ID, it.Summary)
	}
	if w.deps.Audit != nil {
		rep := w.deps.Audit.Run(configaudit.Options{Fix: !w.deps.DryRun, DryRun: w.deps.DryRun})
		fmt.Fprintf(out, "\nAudit: checked %d target(s), %d finding(s), %d fixed.\n",
			rep.CheckedFiles, len(rep.Findings), rep.FixedCount)
	}
	fmt.Fprintln(out, "\nDone.")
	return nil
}

func (w *Wizard) execModify(ctx context.Context, _ io.Reader, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Modify (%s)\n", w.deps.Version, w.destructive)
	fmt.Fprintln(out, strings.Repeat("─", 60))

	switch w.destructive {
	case "yolo", "safe":
		mode := configpatch.ModeYolo
		if w.destructive == "safe" {
			mode = configpatch.ModeSafe
		}
		for _, id := range w.agents {
			h, ok := w.deps.Catalog.Get(id)
			if !ok {
				continue
			}
			res, err := w.deps.Patcher.Apply(h, mode, w.deps.DryRun)
			if err != nil {
				fmt.Fprintf(out, "[%-10s] error: %v\n", id, err)
				continue
			}
			fmt.Fprintf(out, "[%-10s] %s\n", id, res.Summary)
		}
		if mode == configpatch.ModeYolo && w.hasWrapperShim(w.agents) {
			if pr, err := w.deps.Patcher.EnsureShimPath("", w.deps.DryRun); err == nil {
				fmt.Fprintf(out, "[%-10s] %s\n", "path", pr.Summary)
			}
		}
	case "update":
		results, err := w.deps.Installer.Update(ctx, w.agents, w.deps.DryRun)
		if err != nil {
			return err
		}
		printItemResults(out, results)
	case "unregister":
		results, err := w.deps.Installer.Unregister(ctx, w.agents, w.deps.DryRun)
		if err != nil {
			return err
		}
		printItemResults(out, results)
	case "uninstall":
		results, err := w.deps.Installer.Uninstall(ctx, w.agents, w.deps.DryRun)
		if err != nil {
			return err
		}
		printItemResults(out, results)
	}

	w.printDoctor(ctx, out)
	fmt.Fprintln(out, "\nDone.")
	return nil
}

func (w *Wizard) execUninstall(ctx context.Context, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Smart Uninstall\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))

	if len(w.uAgents) > 0 {
		results, err := w.deps.Installer.Uninstall(ctx, w.uAgents, w.deps.DryRun)
		if err != nil {
			return err
		}
		printItemResults(out, results)
	}

	if w.uOpts["shims"] {
		var toUnreg []string
		uninstalled := toSet(w.uAgents)
		for id := range w.installedID {
			if !uninstalled[id] {
				toUnreg = append(toUnreg, id)
			}
		}
		if len(toUnreg) > 0 {
			res, err := w.deps.Installer.Unregister(ctx, toUnreg, w.deps.DryRun)
			if err != nil {
				fmt.Fprintf(out, "[%-10s] warning: %v\n", "shims", err)
			} else {
				printItemResults(out, res)
			}
		}
		binDir := filepath.Join(w.deps.HomeDir, ".sopwith-camel", "bin")
		if w.deps.DryRun {
			fmt.Fprintf(out, "[%-10s] [dry-run] would remove %s\n", "shims", binDir)
		} else if err := os.RemoveAll(binDir); err != nil {
			fmt.Fprintf(out, "[%-10s] warning: %v\n", "shims", err)
		} else {
			fmt.Fprintf(out, "[%-10s] removed %s\n", "shims", binDir)
		}
	}

	if w.uOpts["autoupdate"] {
		if w.deps.DryRun {
			fmt.Fprintf(out, "[%-10s] [dry-run] would disable scheduled auto-update\n", "autoupdate")
		} else if err := autoupdate.NewScheduler().Disable(ctx); err != nil {
			fmt.Fprintf(out, "[%-10s] warning: %v\n", "autoupdate", err)
		} else {
			fmt.Fprintf(out, "[%-10s] disabled schedule\n", "autoupdate")
		}
	}

	if w.uOpts["data"] {
		dataDir := filepath.Join(w.deps.HomeDir, ".sopwith-camel")
		if w.deps.DryRun {
			fmt.Fprintf(out, "[%-10s] [dry-run] would delete %s\n", "data", dataDir)
		} else if err := os.RemoveAll(dataDir); err != nil {
			return fmt.Errorf("remove %s: %w", dataDir, err)
		} else {
			fmt.Fprintf(out, "[%-10s] deleted %s\n", "data", dataDir)
		}
	}

	if w.uOpts["self"] {
		if err := removeSelfBinary(w.deps.HomeDir, w.deps.DryRun, out); err != nil {
			return err
		}
		if !w.deps.DryRun {
			w.exitAfterTask = true
		}
	}

	fmt.Fprintln(out, "\nUninstall complete.")
	return nil
}

func removeSelfBinary(homeDir string, dryRun bool, out io.Writer) error {
	var targets []string
	if exe, err := os.Executable(); err == nil && exe != "" {
		targets = append(targets, exe)
	}
	if runtime.GOOS == "windows" {
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			p := filepath.Join(localApp, "sopwith-camel", "bin", "sopwith-camel.exe")
			if !containsString(targets, p) {
				targets = append(targets, p)
			}
		}
	} else if homeDir != "" {
		p := filepath.Join(homeDir, ".local", "bin", "sopwith-camel")
		if !containsString(targets, p) {
			targets = append(targets, p)
		}
	}

	for _, p := range targets {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if dryRun {
			fmt.Fprintf(out, "[%-10s] [dry-run] would remove %s\n", "binary", p)
			continue
		}
		if runtime.GOOS == "windows" {
			// Running .exe cannot be unlinked directly on Windows; delete shortly after exit.
			cmd := exec.Command("cmd.exe", "/C", fmt.Sprintf("timeout /t 2 /nobreak >nul & del /f /q \"%s\"", p))
			if err := cmd.Start(); err != nil {
				fmt.Fprintf(out, "[%-10s] could not schedule removal of %s: %v\n", "binary", p, err)
				continue
			}
			fmt.Fprintf(out, "[%-10s] scheduled removal on exit: %s\n", "binary", p)
		} else {
			if err := os.Remove(p); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
			fmt.Fprintf(out, "[%-10s] removed %s\n", "binary", p)
		}
	}
	return nil
}

func containsString(items []string, target string) bool {
	for _, it := range items {
		if it == target {
			return true
		}
	}
	return false
}

func (w *Wizard) execAuditFix(out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Audit & Fix\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	if w.deps.Audit == nil {
		return fmt.Errorf("audit engine unavailable")
	}
	rep := w.deps.Audit.Run(configaudit.Options{Fix: !w.deps.DryRun, DryRun: w.deps.DryRun})
	fmt.Fprintf(out, "Checked %d target(s): %d finding(s), %d fixed.\n",
		rep.CheckedFiles, len(rep.Findings), rep.FixedCount)
	for _, f := range rep.Findings {
		state := "open"
		if f.Fixed {
			state = "fixed"
		}
		fmt.Fprintf(out, "  [%s] %-10s %-16s %s\n", state, f.HarnessID, f.Kind, f.Detail)
	}
	return nil
}

func (w *Wizard) execRollback(snapID string, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Rollback\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	if w.deps.Backups == nil {
		return fmt.Errorf("backup store unavailable")
	}
	if w.deps.DryRun {
		fmt.Fprintf(out, "[dry-run] Would restore snapshot %s\n", snapID)
		return nil
	}
	if err := w.deps.Backups.Restore(snapID); err != nil {
		return err
	}
	fmt.Fprintf(out, "Restored snapshot %s.\n", snapID)
	return nil
}

func (w *Wizard) execAutoRun(ctx context.Context, _ io.Reader, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Auto-Update\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	check := func(c context.Context) []doctor.HarnessStatus {
		return w.deps.Doctor.CheckAll(c, w.deps.Catalog).Harnesses
	}
	rec, err := autoupdate.Run(ctx, w.deps.HomeDir, check, w.deps.Installer, w.deps.DryRun, time.Now())
	if err != nil {
		return err
	}
	if len(rec.Entries) == 0 {
		fmt.Fprintln(out, "No installed agents to update.")
		return nil
	}
	for _, e := range rec.Entries {
		line := fmt.Sprintf("%-10s %-10s %s -> %s", e.HarnessID, e.Status, dashIfEmpty(e.Before), dashIfEmpty(e.After))
		if e.Error != "" {
			line += "  (" + e.Error + ")"
		}
		fmt.Fprintln(out, line)
	}
	if n := rec.Failed(); n > 0 {
		return fmt.Errorf("%d agent(s) failed to update", n)
	}
	return nil
}

func (w *Wizard) execAutoToggle(ctx context.Context, enable bool, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Auto-Update Schedule\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	sched := autoupdate.NewScheduler()
	if !enable {
		if err := sched.Disable(ctx); err != nil {
			return err
		}
		fmt.Fprintln(out, "Auto-update schedule disabled.")
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := sched.Enable(ctx, exe, autoupdate.DefaultHours); err != nil {
		return err
	}
	fmt.Fprintf(out, "Auto-update enabled (every %dh).\n", autoupdate.DefaultHours)
	return nil
}

func (w *Wizard) execSyncLogin(ctx context.Context, in io.Reader, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Setup Sync Login\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	key, err := readLineInput(in, out, "License key: ", false)
	if err != nil {
		return err
	}
	if key == "" {
		return fmt.Errorf("license key cannot be empty")
	}
	cfg := setupsync.Config{Server: setupsync.DefaultServer, LicenseKey: key}
	st, err := setupsync.NewClient(cfg).License(ctx)
	if err != nil {
		return err
	}
	if err := setupsync.SaveConfig(w.deps.HomeDir, cfg); err != nil {
		return err
	}
	fmt.Fprintf(out, "Signed in. License valid until %s.\n", st.ExpiresAt.Local().Format("2006-01-02"))
	return nil
}

func (w *Wizard) execSyncStatus(ctx context.Context, _ io.Reader, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Setup Sync Status\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	cfg, err := setupsync.LoadConfig(w.deps.HomeDir)
	if err != nil {
		return err
	}
	st, err := setupsync.NewClient(cfg).License(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Server:   %s\nExpires:  %s\nRevision: %d\n",
		cfg.Server, st.ExpiresAt.Local().Format("2006-01-02"), cfg.LastRevision)
	return nil
}

func (w *Wizard) execSyncPush(ctx context.Context, in io.Reader, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Setup Sync Push\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	cfg, err := setupsync.LoadConfig(w.deps.HomeDir)
	if err != nil {
		return err
	}
	client := setupsync.NewClient(cfg)
	base := 0
	if cur, err := client.Pull(ctx); err == nil {
		base = cur.Revision
	} else if !setupsync.IsNotFound(err) {
		return err
	}
	pass, err := readLineInput(in, out, "Encryption passphrase: ", true)
	if err != nil {
		return err
	}
	if pass == "" {
		return fmt.Errorf("passphrase cannot be empty")
	}
	host, _ := os.Hostname()
	var ids []string
	for _, h := range w.deps.Catalog.List() {
		ids = append(ids, h.ID)
	}
	snap := setupsync.Build(w.deps.Doctor.CheckAll(ctx, w.deps.Catalog), w.deps.Syncer.InspectInstalled(ids), host, time.Now())
	env, err := setupsync.EncryptJSON(snap, pass)
	if err != nil {
		return err
	}
	rev, err := client.Push(ctx, env, base)
	if err != nil {
		return err
	}
	cfg.LastRevision = rev
	if err := setupsync.SaveConfig(w.deps.HomeDir, cfg); err != nil {
		return err
	}
	fmt.Fprintf(out, "Pushed revision %d: %s\n", rev, snap.Summary())
	return nil
}

func (w *Wizard) execSyncPull(ctx context.Context, in io.Reader, out io.Writer) error {
	fmt.Fprintf(out, "Sopwith Camel v%s · Setup Sync Pull\n", w.deps.Version)
	fmt.Fprintln(out, strings.Repeat("─", 60))
	cfg, err := setupsync.LoadConfig(w.deps.HomeDir)
	if err != nil {
		return err
	}
	stored, err := setupsync.NewClient(cfg).Pull(ctx)
	if err != nil {
		return err
	}
	pass, err := readLineInput(in, out, "Encryption passphrase: ", true)
	if err != nil {
		return err
	}
	plain, err := setupsync.Decrypt(stored.Envelope, pass)
	if err != nil {
		return err
	}
	snap, err := setupsync.ParseSnapshot(plain)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Restoring revision %d: %s\n", stored.Revision, snap.Summary())
	if err := setupsync.Restore(ctx, snap, w.deps.Installer, w.deps.Syncer, w.deps.DryRun, func(s string) {
		fmt.Fprintln(out, s)
	}); err != nil {
		return err
	}
	if !w.deps.DryRun {
		cfg.LastRevision = stored.Revision
		return setupsync.SaveConfig(w.deps.HomeDir, cfg)
	}
	return nil
}

func (w *Wizard) printDoctor(ctx context.Context, out io.Writer) {
	fmt.Fprintln(out, "\nDoctor Summary")
	fmt.Fprintln(out, strings.Repeat("─", 60))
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
}

func (w *Wizard) hasWrapperShim(ids []string) bool {
	for _, id := range ids {
		if h, ok := w.deps.Catalog.Get(id); ok && h.Yolo.Strategy == registry.StrategyWrapperShim {
			return true
		}
	}
	return false
}

func successfulIDs(results []installer.ItemResult, fallback []string) []string {
	var okIDs []string
	for _, r := range results {
		if r.Status != "failed" {
			okIDs = append(okIDs, r.HarnessID)
		}
	}
	if len(okIDs) == 0 && len(results) == 0 {
		return fallback
	}
	return okIDs
}

func printItemResults(out io.Writer, results []installer.ItemResult) {
	for _, r := range results {
		detail := r.Status
		if r.Error != "" {
			detail += ": " + r.Error
		} else if r.ConfigResult != nil && r.ConfigResult.Summary != "" {
			detail += " · " + r.ConfigResult.Summary
		}
		fmt.Fprintf(out, "[%-10s] %s\n", r.HarnessID, detail)
	}
}

func dashIfEmpty(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func readLineInput(in io.Reader, out io.Writer, prompt string, secret bool) (string, error) {
	fmt.Fprint(out, prompt)
	var buf []byte
	var b [1]byte
	for {
		n, err := in.Read(b[:])
		if err != nil {
			if err == io.EOF && len(buf) > 0 {
				break
			}
			return "", err
		}
		if n == 0 {
			continue
		}
		switch b[0] {
		case 3: // Ctrl+C
			return "", fmt.Errorf("cancelled")
		case '\r', '\n':
			fmt.Fprintln(out)
			return strings.TrimSpace(string(buf)), nil
		case 127, 8: // Backspace
			if len(buf) > 0 {
				buf = buf[:len(buf)-1]
				fmt.Fprint(out, "\b \b")
			}
		default:
			if b[0] >= 32 {
				buf = append(buf, b[0])
				if secret {
					fmt.Fprint(out, "*")
				} else {
					fmt.Fprintf(out, "%c", b[0])
				}
			}
		}
	}
	fmt.Fprintln(out)
	return strings.TrimSpace(string(buf)), nil
}
