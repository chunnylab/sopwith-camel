package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/crewfitter/crewfitter/internal/backup"
	"github.com/crewfitter/crewfitter/internal/configpatch"
	"github.com/crewfitter/crewfitter/internal/doctor"
	"github.com/crewfitter/crewfitter/internal/installer"
	"github.com/crewfitter/crewfitter/internal/registry"
	"github.com/crewfitter/crewfitter/internal/scanner"
	"github.com/crewfitter/crewfitter/internal/server"
	"github.com/crewfitter/crewfitter/internal/syncer"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "crewfitter: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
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
	store := backup.NewStore(filepath.Join(homeDir, ".crewfitter", "backups"))
	patcher := configpatch.NewEngine(homeDir, store)
	doc := doctor.NewChecker(homeDir, patcher)
	inst := installer.NewService(cat, patcher)
	syncEng := syncer.NewEngine(homeDir, addons, store)

	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return runGUI(args, cat, addons, doc, inst, syncEng, store, homeDir, workspaceDir)
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "gui", "serve":
		return runGUI(rest, cat, addons, doc, inst, syncEng, store, homeDir, workspaceDir)
	case "list":
		return runList(cat)
	case "packs":
		return runPacks(addons)
	case "scan":
		return runScan(workspaceDir, homeDir)
	case "doctor":
		return runDoctor(cat, doc)
	case "install":
		return runInstall(rest, inst)
	case "sync":
		return runSync(rest, syncEng)
	case "rollback":
		return runRollback(rest, store)
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q (run 'crewfitter help')", cmd)
	}
}

func runGUI(args []string, cat *registry.Catalog, addons *registry.AddonsCatalog, doc *doctor.Checker, inst *installer.Service, syncEng *syncer.Engine, store *backup.Store, homeDir, workspaceDir string) error {
	fs := flag.NewFlagSet("gui", flag.ContinueOnError)
	bind := fs.String("bind", "127.0.0.1", "address to bind HTTP server (use 0.0.0.0 for remote/Tailscale)")
	port := fs.Int("port", 4242, "port for local Web GUI")
	if err := fs.Parse(args); err != nil {
		return err
	}

	addr := net.JoinHostPort(*bind, fmt.Sprintf("%d", *port))
	srv := server.New(cat, addons, doc, inst, syncEng, store, homeDir, workspaceDir)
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

	fmt.Printf("Crewfitter GUI running at http://%s\nPress Ctrl+C to stop.\n", ln.Addr().String())

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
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
	fmt.Printf("Platform: %s/%s | Root: %v | ~/.crewfitter/bin in PATH: %v\n\n", rep.OS, rep.Arch, rep.IsRoot, rep.LocalBinInPath)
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

func runInstall(args []string, inst *installer.Service) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "preview install commands and config changes without writing")
	mode := fs.String("mode", string(configpatch.ModeYolo), "permission mode: yolo or safe")
	force := fs.Bool("force", false, "re-run install command even if binary already exists")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ids := fs.Args()
	if len(ids) == 0 {
		return fmt.Errorf("usage: crewfitter install [--dry-run] [--mode yolo|safe] <harness-id...>")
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
	if failed > 0 {
		return fmt.Errorf("%d harness(es) failed", failed)
	}
	return nil
}

func runSync(args []string, syncEng *syncer.Engine) error {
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
	fmt.Print(`Crewfitter: GUI-first outfitter for AI coding agent harnesses.

Usage:
  crewfitter [--bind 127.0.0.1] [--port 4242]   Start local Installer GUI (default)
  crewfitter list                               List Tier 1 harnesses
  crewfitter packs                              List Role Packs and MCP add-ons
  crewfitter scan                               Scan machine and workspace for recommendations
  crewfitter doctor                             Verify installed harnesses and YOLO status
  crewfitter install [--dry-run] [--mode yolo|safe] <id...>
  crewfitter sync [--dry-run] --to claude,agy [--pack frontend-pack] [--addon aws-mcp]
  crewfitter rollback [snapshot-id]             List or restore config backups
`)
}
