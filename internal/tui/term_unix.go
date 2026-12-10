//go:build !windows

package tui

import (
	"os"
	"os/exec"
	"strings"
)

func openTTY() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

// enterRawMode puts stdin into non-canonical, no-echo mode via stty and returns a restore function.
func enterRawMode() (func(), error) {
	saveCmd := exec.Command("stty", "-g")
	saveCmd.Stdin = nil
	if f, err := openTTY(); err == nil {
		defer f.Close()
		saveCmd.Stdin = f
	}
	out, err := saveCmd.Output()
	if err != nil {
		// Fallback: run without raw mode if stty is unavailable (e.g. non-tty pipe).
		return func() {}, nil
	}
	saved := strings.TrimSpace(string(out))

	rawCmd := exec.Command("stty", "-icanon", "-echo", "min", "1", "time", "0")
	if f, err := openTTY(); err == nil {
		defer f.Close()
		rawCmd.Stdin = f
	}
	if err := rawCmd.Run(); err != nil {
		return func() {}, nil
	}

	return func() {
		restore := exec.Command("stty", saved)
		if f, err := openTTY(); err == nil {
			defer f.Close()
			restore.Stdin = f
		}
		_ = restore.Run()
	}, nil
}
