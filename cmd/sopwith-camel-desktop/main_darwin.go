//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
#include "webview_darwin.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/server"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

var version = "0.3.4"

func main() {
	runtime.LockOSThread()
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

	cURL := C.CString("http://" + ln.Addr().String())
	cTitle := C.CString(fmt.Sprintf("Sopwith Camel v%s", version))
	defer C.free(unsafe.Pointer(cURL))
	defer C.free(unsafe.Pointer(cTitle))

	C.sopwith_open_webview(cURL, cTitle, 1120, 780)
	return nil
}
