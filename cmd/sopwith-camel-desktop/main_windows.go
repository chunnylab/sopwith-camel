//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jchv/go-webview2"
	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/server"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

var version = "0.3.3"

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	workspaceDir, err := os.Getwd()
	if err != nil {
		workspaceDir = homeDir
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

	srv := server.New(cat, addons, doc, inst, syncEng, store, homeDir, workspaceDir)
	srv.SetVersion(version)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return
		}
	}()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  fmt.Sprintf("Sopwith Camel v%s", version),
			Width:  1120,
			Height: 780,
			Center: true,
		},
	})
	if w == nil {
		return fmt.Errorf("failed to initialize WebView2")
	}
	defer w.Destroy()

	w.SetSize(1120, 780, webview2.HintNone)
	w.Navigate("http://" + ln.Addr().String())
	w.Run()
	return nil
}
