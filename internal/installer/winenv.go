package installer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// WindowsEnv summarizes CLI prerequisites and terminal tools on Windows.
type WindowsEnv struct {
	OS            string   `json:"os"`
	NPMReady      bool     `json:"npmReady"`
	NPMPath       string   `json:"npmPath,omitempty"`
	WingetReady   bool     `json:"wingetReady"`
	WSLInstalled  bool     `json:"wslInstalled"`
	WSLDistros    []string `json:"wslDistros,omitempty"`
	DefaultDistro string   `json:"defaultDistro,omitempty"`
	TerminalReady bool     `json:"terminalReady"`
}

// DetectWindowsEnv inspects Node/npm, winget, WSL2 distros, and Windows Terminal.
func DetectWindowsEnv(ctx context.Context) WindowsEnv {
	env := WindowsEnv{OS: runtime.GOOS}
	if runtime.GOOS != "windows" {
		return env
	}

	if p, err := findWindowsTool("npm"); err == nil {
		env.NPMReady = true
		env.NPMPath = p
	}
	if _, err := exec.LookPath("winget"); err == nil {
		env.WingetReady = true
	}
	if _, err := exec.LookPath("wt"); err == nil {
		env.TerminalReady = true
	}

	distros := listWSLDistros(ctx)
	if len(distros) > 0 {
		env.WSLInstalled = true
		env.WSLDistros = distros
		env.DefaultDistro = distros[0]
	}
	return env
}

// InstallWindowsNode installs Node.js LTS via winget.
func InstallWindowsNode(ctx context.Context) (string, error) {
	if runtime.GOOS != "windows" {
		return "", fmt.Errorf("winget Node.js install is only supported on Windows")
	}
	if _, err := exec.LookPath("winget"); err != nil {
		return "", fmt.Errorf("winget not found; install Node.js LTS from https://nodejs.org")
	}
	cmd := exec.CommandContext(ctx, "winget", "install", "--id", "OpenJS.NodeJS.LTS", "-e", "--accept-package-agreements", "--accept-source-agreements")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("winget install Node.js: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// LaunchWSLInstall triggers an elevated `wsl --install` prompt on Windows.
func LaunchWSLInstall(ctx context.Context) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("WSL2 install is only supported on Windows")
	}
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", "Start-Process wsl -ArgumentList '--install' -Verb RunAs")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("launch WSL2 installer: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// LaunchCrewTerminal opens Windows Terminal (or PowerShell fallback) with tabs for installed CLIs.
func LaunchCrewTerminal(binaries []string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("terminal launcher is only supported on Windows")
	}
	if _, err := exec.LookPath("wt"); err == nil {
		if len(binaries) == 0 {
			return exec.Command("wt", "powershell", "-NoExit").Start()
		}
		var args []string
		for i, bin := range binaries {
			if i > 0 {
				args = append(args, ";", "new-tab")
			}
			args = append(args, "--title", bin, "powershell", "-NoExit", "-Command", fmt.Sprintf("Write-Host 'Sopwith Camel: %s ready (type %s to start)' -ForegroundColor Cyan", bin, bin))
		}
		return exec.Command("wt", args...).Start()
	}
	return exec.Command("cmd.exe", "/C", "start", "powershell", "-NoExit").Start()
}

func findWindowsTool(bin string) (string, error) {
	if p, err := exec.LookPath(bin); err == nil {
		return p, nil
	}
	if runtime.GOOS != "windows" {
		return "", exec.ErrNotFound
	}
	if bin == "npm" {
		candidates := []string{
			filepath.Join(os.Getenv("ProgramFiles"), "nodejs", "npm.cmd"),
			filepath.Join(os.Getenv("LocalAppData"), "Programs", "nodejs", "npm.cmd"),
		}
		for _, c := range candidates {
			if c != "" {
				if _, err := os.Stat(c); err == nil {
					return c, nil
				}
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates := []string{
			filepath.Join(home, ".local", "bin", bin+".exe"),
			filepath.Join(home, ".sopwith-camel", "bin", bin+".cmd"),
			filepath.Join(os.Getenv("APPDATA"), "npm", bin+".cmd"),
		}
		for _, c := range candidates {
			if c != "" {
				if _, err := os.Stat(c); err == nil {
					return c, nil
				}
			}
		}
	}
	return "", exec.ErrNotFound
}

func listWSLDistros(ctx context.Context) []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	if _, err := exec.LookPath("wsl"); err != nil {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, "wsl", "-l", "-q")
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseWSLDistros(string(out))
}

func parseWSLDistros(raw string) []string {
	cleaned := strings.ReplaceAll(raw, "\x00", "")
	var distros []string
	for _, line := range strings.Split(cleaned, "\n") {
		name := strings.TrimSpace(strings.TrimPrefix(line, "*"))
		if name == "" || strings.HasPrefix(strings.ToLower(name), "windows subsystem for linux") {
			continue
		}
		distros = append(distros, name)
	}
	return distros
}
