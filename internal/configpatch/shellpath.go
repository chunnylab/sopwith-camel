package configpatch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	pathBlockStart = "# >>> sopwith-camel PATH >>>"
	pathBlockEnd   = "# <<< sopwith-camel PATH <<<"
)

// PathResult describes the outcome of ensuring ~/.sopwith-camel/bin is in the user's shell profile.
type PathResult struct {
	Configured bool     `json:"configured"`
	Changed    bool     `json:"changed"`
	Files      []string `json:"files,omitempty"`
	BackupIDs  []string `json:"backupIds,omitempty"`
	Shell      string   `json:"shell,omitempty"`
	Summary    string   `json:"summary"`
}

// EnsureShimPath ensures $HOME/.sopwith-camel/bin is added to the user's shell profile(s).
// It is idempotent and creates a backup via Engine.store before modifying any existing file.
func (e *Engine) EnsureShimPath(shellEnv string, dryRun bool) (PathResult, error) {
	if runtime.GOOS == "windows" && strings.TrimSpace(shellEnv) == "" {
		return e.ensureWindowsUserPath(dryRun)
	}
	if strings.TrimSpace(shellEnv) == "" {
		shellEnv = os.Getenv("SHELL")
	}
	shellName := detectShellName(shellEnv)
	targets, line := e.shellProfileTargets(shellName)

	res := PathResult{
		Shell: shellName,
		Files: make([]string, 0, len(targets)),
	}

	var updated []string
	var planned []string

	for _, target := range targets {
		raw, err := os.ReadFile(target)
		if err != nil && !os.IsNotExist(err) {
			return res, fmt.Errorf("read %s: %w", target, err)
		}
		content := string(raw)
		if strings.Contains(content, ".sopwith-camel/bin") {
			res.Configured = true
			continue
		}

		if dryRun {
			planned = append(planned, target)
			res.Changed = true
			res.Files = append(res.Files, target)
			continue
		}

		snap, err := e.backups.Save(target)
		if err != nil {
			return res, fmt.Errorf("backup %s: %w", target, err)
		}
		if snap.ID != "" {
			res.BackupIDs = append(res.BackupIDs, snap.ID)
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return res, fmt.Errorf("mkdir %s: %w", filepath.Dir(target), err)
		}

		block := fmt.Sprintf("%s\n%s\n%s\n", pathBlockStart, line, pathBlockEnd)
		var next strings.Builder
		next.WriteString(content)
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			next.WriteByte('\n')
		}
		if len(content) > 0 && !strings.HasSuffix(content, "\n\n") {
			next.WriteByte('\n')
		}
		next.WriteString(block)

		perm := os.FileMode(0o644)
		if info, statErr := os.Stat(target); statErr == nil {
			perm = info.Mode().Perm()
		}
		if err := os.WriteFile(target, []byte(next.String()), perm); err != nil {
			return res, fmt.Errorf("write %s: %w", target, err)
		}

		res.Configured = true
		res.Changed = true
		res.Files = append(res.Files, target)
		updated = append(updated, target)
	}

	switch {
	case dryRun && len(planned) > 0:
		res.Summary = fmt.Sprintf("[dry-run] Would add ~/.sopwith-camel/bin to %s", strings.Join(planned, ", "))
	case len(updated) > 0:
		res.Summary = fmt.Sprintf("Added ~/.sopwith-camel/bin to %s (open a new terminal or run: source %s)", strings.Join(updated, ", "), updated[0])
	default:
		res.Configured = true
		res.Summary = fmt.Sprintf("~/.sopwith-camel/bin already configured in %s", strings.Join(targets, ", "))
	}

	return res, nil
}

func detectShellName(shellEnv string) string {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(shellEnv)))
	switch base {
	case "zsh":
		return "zsh"
	case "fish":
		return "fish"
	default:
		return "bash"
	}
}

func (e *Engine) shellProfileTargets(shellName string) ([]string, string) {
	switch shellName {
	case "fish":
		return []string{filepath.Join(e.homeDir, ".config", "fish", "config.fish")},
			`fish_add_path "$HOME/.sopwith-camel/bin"`
	case "zsh":
		return []string{filepath.Join(e.homeDir, ".zshrc")},
			`export PATH="$HOME/.sopwith-camel/bin:$PATH"`
	default:
		targets := []string{filepath.Join(e.homeDir, ".bashrc")}
		bashProfile := filepath.Join(e.homeDir, ".bash_profile")
		if _, err := os.Stat(bashProfile); err == nil {
			targets = append(targets, bashProfile)
		}
		return targets, `export PATH="$HOME/.sopwith-camel/bin:$PATH"`
	}
}

func (e *Engine) ensureWindowsUserPath(dryRun bool) (PathResult, error) {
	shimDir := filepath.Join(e.homeDir, ".sopwith-camel", "bin")
	localBin := filepath.Join(e.homeDir, ".local", "bin")
	res := PathResult{
		Shell: "powershell",
		Files: []string{"HKCU\\Environment\\Path"},
	}
	if dryRun {
		res.Summary = fmt.Sprintf("[dry-run] Would ensure %s and %s in Windows User PATH", shimDir, localBin)
		return res, nil
	}
	ps := fmt.Sprintf(
		`$p=[Environment]::GetEnvironmentVariable('Path','User'); if(-not $p){$p=''}; $parts=$p -split ';' | Where-Object { $_ }; $add=@(%q,%q); $changed=$false; foreach($d in $add){ if($parts -notcontains $d){ $parts+=$d; $changed=$true } }; if($changed){ [Environment]::SetEnvironmentVariable('Path',($parts -join ';'),'User'); Write-Output 'CHANGED' } else { Write-Output 'OK' }`,
		shimDir, localBin,
	)
	out, err := exec.Command("powershell", "-NoProfile", "-Command", ps).CombinedOutput()
	if err != nil {
		return res, fmt.Errorf("update Windows User PATH: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	res.Configured = true
	res.Changed = strings.Contains(string(out), "CHANGED")
	if res.Changed {
		res.Summary = fmt.Sprintf("Added %s and %s to Windows User PATH (open a new terminal to apply)", shimDir, localBin)
	} else {
		res.Summary = fmt.Sprintf("Windows User PATH already includes %s and %s", shimDir, localBin)
	}
	return res, nil
}
