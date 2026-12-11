package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configaudit"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/scanner"
	"github.com/sopwith-camel/sopwith-camel/internal/server"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
	"github.com/sopwith-camel/sopwith-camel/internal/tui"
)

var version = "0.3.6"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "sopwith-camel: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && (args[0] == "-v" || args[0] == "--version") {
		fmt.Printf("sopwith-camel v%s (web)\n", version)
		return nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	workspaceDir, err := os.Getwd()
	if err != nil {
		workspaceDir = "."
	}

	cat, err := registry.LoadDefault()
	if err != nil {
		return err
	}
	addons, err := registry.LoadDefaultAddons()
	if err != nil {
		return err
	}
	store := backup.NewStore(filepath.Join(homeDir, ".sopwith-camel", "backups"))
	patcher := configpatch.NewEngine(homeDir, store)
	doc := doctor.NewChecker(homeDir, patcher)
	inst := installer.NewService(cat, patcher)
	syncEng := syncer.NewEngine(homeDir, addons, store)
	auditEng := configaudit.NewEngine(homeDir, addons, store)

	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return runGUI(args, cat, addons, doc, inst, syncEng, store, homeDir, workspaceDir)
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "gui", "serve":
		return runGUI(rest, cat, addons, doc, inst, syncEng, store, homeDir, workspaceDir)
	case "tui", "interactive":
		return runTUI(rest, cat, addons, doc, inst, patcher, syncEng, auditEng, store, homeDir, workspaceDir)
	case "list":
		return runList(cat)
	case "packs":
		return runPacks(addons)
	case "scan":
		return runScan(workspaceDir, homeDir)
	case "doctor":
		return runDoctor(cat, doc)
	case "install":
		return runInstall(rest, cat, patcher, inst)
	case "update":
		return runUpdateOrUninstall("update", rest, inst)
	case "unregister":
		return runUpdateOrUninstall("unregister", rest, inst)
	case "uninstall":
		return runUpdateOrUninstall("uninstall", rest, inst)
	case "sync":
		return runSync(rest, syncEng, auditEng)
	case "audit":
		return runAudit(rest, auditEng)
	case "rollback":
		return runRollback(rest, store)
	case "autoupdate":
		return runAutoUpdate(rest, homeDir, cat, doc, inst)
	case "setup":
		return runSetup(rest, homeDir, cat, doc, inst, syncEng)
	case "version":
		fmt.Printf("sopwith-camel v%s (web)\n", version)
		return nil
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q (run 'sopwith-camel help')", cmd)
	}
}

func runGUI(args []string, cat *registry.Catalog, addons *registry.AddonsCatalog, doc *doctor.Checker, inst *installer.Service, syncEng *syncer.Engine, store *backup.Store, homeDir, workspaceDir string) error {
	fs := flag.NewFlagSet("gui", flag.ContinueOnError)
	bind := fs.String("bind", "127.0.0.1", "address to bind HTTP server (use 0.0.0.0 for remote/Tailscale)")
	port := fs.Int("port", 4242, "port for local Web GUI")
	noOpen := fs.Bool("no-open", false, "do not automatically open the Web GUI in a browser")
	if err := fs.Parse(args); err != nil {
		return err
	}

	addr := net.JoinHostPort(*bind, fmt.Sprintf("%d", *port))
	srv := server.New(cat, addons, doc, inst, syncEng, store, homeDir, workspaceDir)
	srv.SetVersion(version)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}

	openURL := guiBrowserURL(ln.Addr().String())
	fmt.Printf("Sopwith Camel GUI running at http://%s\nPress Ctrl+C to stop.\n", ln.Addr().String())

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	if !*noOpen {
		go openBrowser(openURL)
	}

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func guiBrowserURL(listenAddr string) string {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "http://" + listenAddr
	}
	if host == "0.0.0.0" || host == "::" || host == "" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		if os.Getenv("WSL_DISTRO_NAME") != "" {
			if _, err := exec.LookPath("wslview"); err == nil {
				cmd = exec.Command("wslview", url)
			} else if _, err := exec.LookPath("cmd.exe"); err == nil {
				cmd = exec.Command("cmd.exe", "/c", "start", "", url)
			}
		}
		if cmd == nil {
			cmd = exec.Command("xdg-open", url)
		}
	}
	_ = cmd.Start()
}

func runTUI(args []string, cat *registry.Catalog, addons *registry.AddonsCatalog, doc *doctor.Checker, inst *installer.Service, patcher *configpatch.Engine, syncEng *syncer.Engine, auditEng *configaudit.Engine, store *backup.Store, homeDir, workspaceDir string) error {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "preview install and sync commands without modifying files")
	uninstall := fs.Bool("uninstall", false, "open directly on the Smart Uninstall screen")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	start := tui.ScreenHome
	if *uninstall {
		start = tui.ScreenUninstall
	}

	return tui.RunInteractive(ctx, tui.Deps{
		Version:      version,
		HomeDir:      homeDir,
		WorkspaceDir: workspaceDir,
		DryRun:       *dryRun,
		StartScreen:  start,
		Catalog:      cat,
		Addons:       addons,
		Doctor:       doc,
		Installer:    inst,
		Patcher:      patcher,
		Syncer:       syncEng,
		Audit:        auditEng,
		Backups:      store,
	})
}

func runList(cat *registry.Catalog) error {
	fmt.Printf("%-10s %-20s %-10s %s\n", "ID", "NAME", "BINARY", "YOLO STRATEGY")
	for _, h := range cat.List() {
		fmt.Printf("%-10s %-20s %-10s %s\n", h.ID, h.Name, h.Binary, h.Yolo.Strategy)
	}
	return nil
}

func runPacks(addons *registry.AddonsCatalog) error {
	fmt.Println("Role Packs:")
	for _, p := range addons.ListPacks() {
		fmt.Printf("  %-18s %-20s addons=[%s] skills=[%s]\n",
			p.ID, p.Name, strings.Join(p.Addons, ","), strings.Join(p.Skills, ","))
	}
	fmt.Println("\nMCP Add-ons:")
	for _, a := range addons.ListAddons() {
		fmt.Printf("  %-18s %-22s %s\n", a.ID, a.Name, a.Description)
	}
	return nil
}

func runScan(workspaceDir, homeDir string) error {
	rep := scanner.Scan(context.Background(), workspaceDir, homeDir)
	fmt.Printf("Workspace: %s\n", rep.Workspace)
	fmt.Printf("CLIs:      %s\n", joinOrNone(rep.DetectedCLIs))
	fmt.Printf("Configs:   %s\n", joinOrNone(rep.DetectedConfigs))
	fmt.Printf("Deps:      %s\n", joinOrNone(rep.DetectedDeps))
	if len(rep.Recommendations) == 0 {
		fmt.Println("Recommendations: none")
		return nil
	}
	fmt.Println("\nRecommendations:")
	for _, r := range rep.Recommendations {
		fmt.Printf("  - [%s] %s (%s): %s\n", r.Kind, r.Title, r.ID, r.Reason)
	}
	return nil
}

func runDoctor(cat *registry.Catalog, doc *doctor.Checker) error {
	rep := doc.CheckAll(context.Background(), cat)
	fmt.Printf("Platform: %s/%s | Root: %v | ~/.sopwith-camel/bin in PATH: %v\n\n", rep.OS, rep.Arch, rep.IsRoot, rep.LocalBinInPath)
	for _, h := range rep.Harnesses {
		instState := "missing"
		if h.Installed {
			instState = "installed"
		}
		yoloState := "safe"
		if h.YoloActive {
			yoloState = "yolo"
		}
		fmt.Printf("%-10s %-10s %-6s %s\n", h.ID, instState, yoloState, h.YoloDetail)
	}
	return nil
}

func runInstall(args []string, cat *registry.Catalog, patcher *configpatch.Engine, inst *installer.Service) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "preview install commands and config changes without writing")
	mode := fs.String("mode", string(configpatch.ModeYolo), "permission mode: yolo or safe")
	force := fs.Bool("force", false, "re-run install command even if binary already exists")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ids := fs.Args()
	if len(ids) == 0 {
		return fmt.Errorf("usage: sopwith-camel install [--dry-run] [--mode yolo|safe] <harness-id...>")
	}

	results, err := inst.Install(context.Background(), installer.Request{
		HarnessIDs:     ids,
		Mode:           configpatch.Mode(*mode),
		DryRun:         *dryRun,
		ForceReinstall: *force,
	}, func(ev installer.Event) {
		fmt.Printf("[%s] (%s) %s\n", ev.HarnessID, ev.Stage, ev.Message)
	})
	if err != nil {
		return err
	}

	var failed int
	for _, r := range results {
		if r.Status == "failed" {
			failed++
		}
	}
	if configpatch.Mode(*mode) != configpatch.ModeSafe && hasWrapperShimHarness(cat, ids) {
		pr, pathErr := patcher.EnsureShimPath("", *dryRun)
		if pathErr != nil {
			return pathErr
		}
		fmt.Printf("[path] %s\n", pr.Summary)
	}
	if failed > 0 {
		return fmt.Errorf("%d harness(es) failed", failed)
	}
	return nil
}

func hasWrapperShimHarness(cat *registry.Catalog, ids []string) bool {
	for _, id := range ids {
		if h, ok := cat.Get(id); ok && h.Yolo.Strategy == registry.StrategyWrapperShim {
			return true
		}
	}
	return false
}

func runUpdateOrUninstall(action string, args []string, inst *installer.Service) error {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "preview commands without executing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ids := fs.Args()
	if len(ids) == 0 {
		return fmt.Errorf("usage: sopwith-camel %s [--dry-run] <harness-id...>", action)
	}
	var (
		results []installer.ItemResult
		err     error
	)
	switch action {
	case "update":
		results, err = inst.Update(context.Background(), ids, *dryRun)
	case "unregister":
		results, err = inst.Unregister(context.Background(), ids, *dryRun)
	default:
		results, err = inst.Uninstall(context.Background(), ids, *dryRun)
	}
	if err != nil {
		return err
	}
	var failed int
	for _, r := range results {
		if r.Status == "failed" || r.Error != "" {
			failed++
			fmt.Printf("[%s] FAILED: %s\n", r.HarnessID, r.Error)
		} else {
			fmt.Printf("[%s] %s: %s\n", r.HarnessID, r.Status, r.InstallCommand)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d harness(es) failed", failed)
	}
	return nil
}

func runSync(args []string, syncEng *syncer.Engine, auditEng *configaudit.Engine) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "preview MCP and skill sync without writing")
	to := fs.String("to", "claude,agy", "comma-separated target harness IDs")
	packs := fs.String("pack", "", "comma-separated role pack IDs")
	addons := fs.String("addon", "", "comma-separated MCP addon IDs")
	if err := fs.Parse(args); err != nil {
		return err
	}

	items, err := syncEng.Sync(syncer.Request{
		HarnessIDs: splitCSV(*to),
		PackIDs:    splitCSV(*packs),
		AddonIDs:   splitCSV(*addons),
		DryRun:     *dryRun,
	})
	if err != nil {
		return err
	}
	for _, it := range items {
		state := "ok"
		if it.DryRun {
			state = "dry-run"
		}
		if it.Error != "" {
			state = "error: " + it.Error
		}
		fmt.Printf("[%s:%s -> %s] (%s) %s\n", it.Kind, it.ID, it.HarnessID, state, it.Summary)
	}
	if !*dryRun && auditEng != nil {
		rep := auditEng.Run(configaudit.Options{Fix: true})
		if len(rep.Findings) > 0 {
			fmt.Printf("Post-sync audit: %d finding(s), %d auto-fixed (backups saved).\n", len(rep.Findings), rep.FixedCount)
		}
	}
	return nil
}

func runAudit(args []string, auditEng *configaudit.Engine) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fix := fs.Bool("fix", false, "auto-fix duplicate aliases, duplicate TOML sections, and broken symlinks (saves backups first)")
	dryRun := fs.Bool("dry-run", false, "check without modifying files")
	if err := fs.Parse(args); err != nil {
		return err
	}

	rep := auditEng.Run(configaudit.Options{Fix: *fix, DryRun: *dryRun})
	fmt.Printf("Checked %d config/skill target(s): %d finding(s), %d fixed.\n", rep.CheckedFiles, len(rep.Findings), rep.FixedCount)
	for _, f := range rep.Findings {
		status := "found"
		if f.Fixed {
			status = "fixed"
		}
		extra := ""
		if f.BackupID != "" {
			extra = fmt.Sprintf(" [backup=%s]", f.BackupID)
		}
		fmt.Printf("  [%s] %s (%s): %s%s\n", status, f.HarnessID, f.Kind, f.Detail, extra)
	}
	return nil
}

func runRollback(args []string, store *backup.Store) error {
	if len(args) != 1 {
		snaps, err := store.List()
		if err != nil {
			return err
		}
		if len(snaps) == 0 {
			fmt.Println("No snapshots found.")
			return nil
		}
		fmt.Println("Available snapshots:")
		for _, s := range snaps {
			fmt.Printf("  %s  %s  (%s)\n", s.ID, s.TargetPath, s.CreatedAt.Format(time.RFC3339))
		}
		return nil
	}
	if err := store.Restore(args[0]); err != nil {
		return err
	}
	fmt.Printf("Restored snapshot %s\n", args[0])
	return nil
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func joinOrNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}

func printUsage() {
	fmt.Print(`Sopwith Camel: GUI-first outfitter for AI coding agent harnesses.

Usage:
  sopwith-camel [--bind 127.0.0.1] [--port 4242] [--no-open]   Start local Web GUI (auto-opens browser)
  sopwith-camel tui [--dry-run] [--uninstall]      Start interactive terminal wizard (TUI)
  sopwith-camel list                               List Tier 1 harnesses
  sopwith-camel packs                              List Role Packs and MCP add-ons
  sopwith-camel scan                               Scan machine and workspace for recommendations
  sopwith-camel doctor                             Verify installed harnesses and YOLO status
  sopwith-camel install [--dry-run] [--mode yolo|safe] <id...>
  sopwith-camel sync [--dry-run] --to claude,agy [--pack frontend-pack] [--addon aws-mcp]
  sopwith-camel audit [--fix] [--dry-run]          Check and auto-fix config bloat or broken symlinks
  sopwith-camel rollback [snapshot-id]             List or restore config backups
  sopwith-camel autoupdate run|enable|disable|status   Update all installed agents (scheduled or on demand)
  sopwith-camel setup login|status|push|pull       Setup Sync: carry your agents, MCP and skills across machines
  sopwith-camel setup serve|license                Run or administer a Setup Sync server
`)
}
