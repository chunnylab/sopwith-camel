package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/autoupdate"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/setupsync"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

func runAutoUpdate(args []string, homeDir string, cat *registry.Catalog, doc *doctor.Checker, inst *installer.Service) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: sopwith-camel autoupdate run|enable|disable|status")
	}
	ctx := context.Background()
	sched := autoupdate.NewScheduler()
	switch args[0] {
	case "run":
		fs := flag.NewFlagSet("autoupdate run", flag.ContinueOnError)
		dry := fs.Bool("dry-run", false, "show which agents would be updated")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		check := func(c context.Context) []doctor.HarnessStatus { return doc.CheckAll(c, cat).Harnesses }
		rec, err := autoupdate.Run(ctx, homeDir, check, inst, *dry, time.Now())
		if err != nil {
			return err
		}
		if len(rec.Entries) == 0 {
			fmt.Println("No installed agents to update.")
			return nil
		}
		for _, e := range rec.Entries {
			line := fmt.Sprintf("%-10s %-10s %s -> %s", e.HarnessID, e.Status, orDash(e.Before), orDash(e.After))
			if e.Error != "" {
				line += "  (" + e.Error + ")"
			}
			fmt.Println(line)
		}
		if n := rec.Failed(); n > 0 {
			return fmt.Errorf("%d agent(s) failed to update", n)
		}
		return nil
	case "enable":
		fs := flag.NewFlagSet("autoupdate enable", flag.ContinueOnError)
		hours := fs.Int("hours", autoupdate.DefaultHours, "run every N hours (24 = daily at 04:00)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := sched.Enable(ctx, exe, *hours); err != nil {
			return fmt.Errorf("enable schedule: %w", err)
		}
		fmt.Printf("Auto-update enabled (every %d h). Disable with: sopwith-camel autoupdate disable\n", *hours)
		return nil
	case "disable":
		if err := sched.Disable(ctx); err != nil {
			return fmt.Errorf("disable schedule: %w", err)
		}
		fmt.Println("Auto-update disabled.")
		return nil
	case "status":
		fmt.Printf("Scheduled: %v\n", sched.Enabled(ctx))
		st, err := autoupdate.LoadState(homeDir)
		if err != nil {
			return err
		}
		if len(st.History) == 0 {
			fmt.Println("Last run: never")
			return nil
		}
		last := st.History[len(st.History)-1]
		fmt.Printf("Last run: %s (%d agent(s), %d failed)\n", last.At.Local().Format(time.RFC1123), len(last.Entries), last.Failed())
		return nil
	}
	return fmt.Errorf("unknown autoupdate command %q", args[0])
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func readPassphrase(confirm bool) (string, error) {
	if p := os.Getenv("SOPWITH_PASSPHRASE"); p != "" {
		return p, nil
	}
	rd := bufio.NewReader(os.Stdin)
	fmt.Fprint(os.Stderr, "Setup Sync passphrase (it encrypts your snapshot; we cannot recover it): ")
	p, _ := rd.ReadString('\n')
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("passphrase must not be empty (or set SOPWITH_PASSPHRASE)")
	}
	if confirm {
		fmt.Fprint(os.Stderr, "Repeat passphrase: ")
		p2, _ := rd.ReadString('\n')
		if strings.TrimSpace(p2) != p {
			return "", fmt.Errorf("passphrases do not match")
		}
	}
	return p, nil
}

func runSetup(args []string, homeDir string, cat *registry.Catalog, doc *doctor.Checker, inst *installer.Service, syncEng *syncer.Engine) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: sopwith-camel setup login|status|push|pull|serve|license")
	}
	ctx := context.Background()
	switch args[0] {
	case "login":
		fs := flag.NewFlagSet("setup login", flag.ContinueOnError)
		server := fs.String("server", setupsync.DefaultServer, "Setup Sync server URL")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: sopwith-camel setup login [--server URL] <license-key>")
		}
		cfg := setupsync.Config{Server: *server, LicenseKey: fs.Arg(0)}
		st, err := setupsync.NewClient(cfg).License(ctx)
		if err != nil {
			return err
		}
		if err := setupsync.SaveConfig(homeDir, cfg); err != nil {
			return err
		}
		fmt.Printf("Signed in. License valid until %s.\n", st.ExpiresAt.Local().Format("2006-01-02"))
		return nil
	case "status":
		cfg, err := setupsync.LoadConfig(homeDir)
		if err != nil {
			return err
		}
		st, err := setupsync.NewClient(cfg).License(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("Server: %s\nLicense valid until: %s\nLast synced revision: %d\n", cfg.Server, st.ExpiresAt.Local().Format("2006-01-02"), cfg.LastRevision)
		return nil
	case "push":
		fs := flag.NewFlagSet("setup push", flag.ContinueOnError)
		force := fs.Bool("force", false, "overwrite even if another machine pushed since your last sync")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		cfg, err := setupsync.LoadConfig(homeDir)
		if err != nil {
			return err
		}
		client := setupsync.NewClient(cfg)
		base := 0
		if cur, err := client.Pull(ctx); err == nil {
			base = cur.Revision
			if base != cfg.LastRevision && !*force {
				return fmt.Errorf("another machine pushed revision %d (you have %d): run 'setup pull' first or use --force", base, cfg.LastRevision)
			}
		} else if !setupsync.IsNotFound(err) {
			return err
		}
		pass, err := readPassphrase(base == 0)
		if err != nil {
			return err
		}
		host, _ := os.Hostname()
		harnessIDs := make([]string, 0)
		for _, h := range cat.List() {
			harnessIDs = append(harnessIDs, h.ID)
		}
		snap := setupsync.Build(doc.CheckAll(ctx, cat), syncEng.InspectInstalled(harnessIDs), host, time.Now())
		env, err := setupsync.EncryptJSON(snap, pass)
		if err != nil {
			return err
		}
		rev, err := client.Push(ctx, env, base)
		if err != nil {
			return err
		}
		cfg.LastRevision = rev
		if err := setupsync.SaveConfig(homeDir, cfg); err != nil {
			return err
		}
		fmt.Printf("Pushed revision %d: %s\n", rev, snap.Summary())
		return nil
	case "pull":
		fs := flag.NewFlagSet("setup pull", flag.ContinueOnError)
		dry := fs.Bool("dry-run", false, "show what would be restored without changing this machine")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		cfg, err := setupsync.LoadConfig(homeDir)
		if err != nil {
			return err
		}
		stored, err := setupsync.NewClient(cfg).Pull(ctx)
		if err != nil {
			return err
		}
		pass, err := readPassphrase(false)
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
		fmt.Printf("Restoring revision %d: %s\n", stored.Revision, snap.Summary())
		if err := setupsync.Restore(ctx, snap, inst, syncEng, *dry, func(s string) { fmt.Println(s) }); err != nil {
			return err
		}
		if !*dry {
			cfg.LastRevision = stored.Revision
			return setupsync.SaveConfig(homeDir, cfg)
		}
		return nil
	case "serve":
		fs := flag.NewFlagSet("setup serve", flag.ContinueOnError)
		dir := fs.String("data", "./setup-sync-data", "directory for licenses and encrypted snapshots")
		bind := fs.String("bind", "0.0.0.0", "bind address")
		port := fs.Int("port", 4343, "port")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		store, err := setupsync.NewStore(*dir)
		if err != nil {
			return err
		}
		addr := net.JoinHostPort(*bind, fmt.Sprint(*port))
		fmt.Printf("Setup Sync server on http://%s (data: %s)\n", addr, *dir)
		srv := &http.Server{Addr: addr, Handler: store.Handler(), ReadHeaderTimeout: 10 * time.Second}
		return srv.ListenAndServe()
	case "license":
		fs := flag.NewFlagSet("setup license", flag.ContinueOnError)
		dir := fs.String("data", "./setup-sync-data", "server data directory")
		days := fs.Int("days", 365, "validity in days")
		note := fs.String("note", "", "private note, e.g. customer email")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		store, err := setupsync.NewStore(*dir)
		if err != nil {
			return err
		}
		key, lic, err := store.IssueLicense(time.Duration(*days)*24*time.Hour, *note)
		if err != nil {
			return err
		}
		fmt.Printf("License key (shown once): %s\nExpires: %s\n", key, lic.ExpiresAt.Format("2006-01-02"))
		return nil
	}
	return fmt.Errorf("unknown setup command %q", args[0])
}
