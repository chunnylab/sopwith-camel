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

	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

type Request struct {
	HarnessIDs     []string         `json:"harnesses"`
	Mode           configpatch.Mode `json:"mode"`
	DryRun         bool             `json:"dryRun"`
	ForceReinstall bool             `json:"forceReinstall,omitempty"`
}

type Event struct {
	HarnessID string `json:"harnessId"`
	Stage     string `json:"stage"` // "plan", "install", "configure", "done", "error"
	Message   string `json:"message"`
}

type ItemResult struct {
	HarnessID      string              `json:"harnessId"`
	Name           string              `json:"name"`
	Status         string              `json:"status"` // "installed", "already_installed", "dry_run", "failed"
	InstallCommand string              `json:"installCommand,omitempty"`
	ConfigResult   *configpatch.Result `json:"configResult,omitempty"`
	Output         string              `json:"output,omitempty"`
	Error          string              `json:"error,omitempty"`
}

type ShellRunner interface {
	RunShell(ctx context.Context, command string) (string, error)
}

type osShellRunner struct{}

const defaultCommandTimeout = 3 * time.Minute

func (osShellRunner) RunShell(ctx context.Context, command string) (string, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCommandTimeout)
		defer cancel()
	}
	shellBin, shellArgs := shellCommandForOS(runtime.GOOS, command)
	cmd := exec.CommandContext(ctx, shellBin, shellArgs...)
	cmd.Stdin = strings.NewReader("")
	cmd.Env = append(os.Environ(), "CI=1", "TERM=dumb", "NO_COLOR=1")
	cmd.WaitDelay = 3 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return string(out), fmt.Errorf("command timed out after %s: %s", defaultCommandTimeout, command)
	}
	return string(out), err
}

// shellCommandForOS avoids C:\Windows\System32\bash.exe (WSL) when running native Windows installers.
func shellCommandForOS(goos, command string) (string, []string) {
	if goos == "windows" {
		return "cmd.exe", []string{"/C", command}
	}
	return "bash", []string{"-lc", command}
}

type Service struct {
	catalog  *registry.Catalog
	patcher  *configpatch.Engine
	shell    ShellRunner
	lookPath func(string) (string, error)
}

func NewService(cat *registry.Catalog, patcher *configpatch.Engine) *Service {
	return &Service{
		catalog:  cat,
		patcher:  patcher,
		shell:    osShellRunner{},
		lookPath: findWindowsTool,
	}
}

func (s *Service) Install(ctx context.Context, req Request, emit func(Event)) ([]ItemResult, error) {
	if len(req.HarnessIDs) == 0 {
		return nil, fmt.Errorf("select at least one harness")
	}
	mode := req.Mode
	if mode == "" {
		mode = configpatch.ModeYolo
	}
	if mode != configpatch.ModeYolo && mode != configpatch.ModeSafe {
		return nil, fmt.Errorf("invalid mode %q", mode)
	}

	// Validate all IDs upfront so a typo fails before mutating anything.
	harnesses := make([]registry.Harness, 0, len(req.HarnessIDs))
	for _, id := range req.HarnessIDs {
		h, ok := s.catalog.Get(id)
		if !ok {
			return nil, fmt.Errorf("unknown harness id %q", id)
		}
		harnesses = append(harnesses, h)
	}

	send := func(ev Event) {
		if emit != nil {
			emit(ev)
		}
	}

	results := make([]ItemResult, 0, len(harnesses))
	for _, h := range harnesses {
		item := ItemResult{
			HarnessID: h.ID,
			Name:      h.Name,
		}

		_, binErr := s.lookPath(h.Binary)
		alreadyInstalled := binErr == nil

		if alreadyInstalled && !req.ForceReinstall {
			item.Status = "already_installed"
			send(Event{HarnessID: h.ID, Stage: "install", Message: h.Name + " binary already installed; applying config"})
		} else {
			method, missing := s.pickMethod(h)
			execCmd := ""
			if method == nil && runtime.GOOS == "windows" && len(missing) == 0 {
				if wslMethod := firstShellMethod(h.Install); wslMethod != nil && len(listWSLDistros(ctx)) > 0 {
					method = wslMethod
					execCmd = wrapWSLCommand(wslMethod.Command)
				}
			}
			if method == nil {
				item.Status = "failed"
				item.Error = formatMissingToolsError("install", missing)
				send(Event{HarnessID: h.ID, Stage: "error", Message: item.Error})
				results = append(results, item)
				continue
			}

			if execCmd == "" {
				execCmd = commandForMethod(*method)
			}
			item.InstallCommand = method.Command
			if req.DryRun {
				item.Status = "dry_run"
				send(Event{HarnessID: h.ID, Stage: "plan", Message: "[dry-run] " + method.Command})
			} else {
				send(Event{HarnessID: h.ID, Stage: "install", Message: "Running: " + method.Command})
				out, err := s.shell.RunShell(ctx, execCmd)
				item.Output = strings.TrimSpace(out)
				if err != nil {
					item.Status = "failed"
					item.Error = fmt.Sprintf("install command failed: %v", err)
					send(Event{HarnessID: h.ID, Stage: "error", Message: item.Error})
					results = append(results, item)
					continue
				}
				item.Status = "installed"
			}
		}

		send(Event{HarnessID: h.ID, Stage: "configure", Message: fmt.Sprintf("Applying %s mode", mode)})
		cfgRes, err := s.patcher.Apply(h, mode, req.DryRun)
		if err != nil {
			item.Status = "failed"
			item.Error = fmt.Sprintf("configure %s mode: %v", mode, err)
			send(Event{HarnessID: h.ID, Stage: "error", Message: item.Error})
			results = append(results, item)
			continue
		}
		item.ConfigResult = &cfgRes
		if req.DryRun && item.Status == "already_installed" {
			item.Status = "dry_run"
		}
		send(Event{HarnessID: h.ID, Stage: "done", Message: cfgRes.Summary})
		results = append(results, item)
	}

	return results, nil
}

// Update runs the official update command for each selected installed harness.
func (s *Service) Update(ctx context.Context, harnessIDs []string, dryRun bool) ([]ItemResult, error) {
	harnesses, err := s.resolveHarnesses(harnessIDs)
	if err != nil {
		return nil, err
	}

	results := make([]ItemResult, 0, len(harnesses))
	for _, h := range harnesses {
		item := ItemResult{HarnessID: h.ID, Name: h.Name}
		if _, err := s.lookPath(h.Binary); err != nil {
			item.Status = "failed"
			item.Error = fmt.Sprintf("%s is not installed", h.Binary)
			results = append(results, item)
			continue
		}

		methods := s.availableMethods(h.Update)
		if len(methods) == 0 {
			item.Status = "failed"
			if len(h.Update) == 0 {
				item.Error = "no official update command configured"
			} else {
				_, missing := s.pickMethodFrom(h.Update)
				item.Error = formatMissingToolsError("update", missing)
			}
			results = append(results, item)
			continue
		}

		if dryRun {
			item.InstallCommand = methods[0].Command
			item.Status = "dry_run"
			results = append(results, item)
			continue
		}

		// Older CLIs may lack a self-update command, so try each official method in order.
		var out string
		var runErr error
		var failures []string
		for _, m := range methods {
			item.InstallCommand = m.Command
			out, runErr = s.shell.RunShell(ctx, commandForMethod(m))
			if runErr == nil {
				break
			}
			failures = append(failures, fmt.Sprintf("%q: %v", m.Command, runErr))
		}
		item.Output = strings.TrimSpace(out)
		if runErr != nil {
			item.Status = "failed"
			item.Error = "update command failed: " + strings.Join(failures, "; ")
			results = append(results, item)
			continue
		}
		lowerOut := strings.ToLower(item.Output)
		if strings.Contains(lowerOut, "up to date") || strings.Contains(lowerOut, "up-to-date") || strings.Contains(lowerOut, "already latest") {
			item.Status = "up_to_date"
		} else {
			item.Status = "updated"
		}
		results = append(results, item)
	}
	return results, nil
}

// Unregister reverts Sopwith Camel-managed Autopilot config and wrapper shims without uninstalling the CLI binary.
func (s *Service) Unregister(ctx context.Context, harnessIDs []string, dryRun bool) ([]ItemResult, error) {
	harnesses, err := s.resolveHarnesses(harnessIDs)
	if err != nil {
		return nil, err
	}

	results := make([]ItemResult, 0, len(harnesses))
	for _, h := range harnesses {
		item := ItemResult{HarnessID: h.ID, Name: h.Name}
		cfgRes, err := s.patcher.Apply(h, configpatch.ModeSafe, dryRun)
		if err != nil {
			item.Status = "failed"
			item.Error = fmt.Sprintf("unregister config/shim: %v", err)
			results = append(results, item)
			continue
		}
		item.ConfigResult = &cfgRes
		if dryRun {
			item.Status = "dry_run"
		} else {
			item.Status = "unregistered"
		}
		results = append(results, item)
	}
	return results, nil
}

// Uninstall reverts Sopwith Camel-managed config/shims, runs official uninstall commands, and verifies binary removal.
func (s *Service) Uninstall(ctx context.Context, harnessIDs []string, dryRun bool) ([]ItemResult, error) {
	harnesses, err := s.resolveHarnesses(harnessIDs)
	if err != nil {
		return nil, err
	}

	results := make([]ItemResult, 0, len(harnesses))
	for _, h := range harnesses {
		item := ItemResult{HarnessID: h.ID, Name: h.Name}

		cfgRes, err := s.patcher.Apply(h, configpatch.ModeSafe, dryRun)
		if err != nil {
			item.Status = "failed"
			item.Error = fmt.Sprintf("revert config/shim: %v", err)
			results = append(results, item)
			continue
		}
		item.ConfigResult = &cfgRes

		methods := s.availableMethods(h.Uninstall)
		if len(methods) == 0 {
			item.Status = "failed"
			if len(h.Uninstall) == 0 {
				item.Error = "no official uninstall command configured"
			} else {
				_, missing := s.pickMethodFrom(h.Uninstall)
				item.Error = formatMissingToolsError("uninstall", missing)
			}
			results = append(results, item)
			continue
		}

		if dryRun {
			cmds := make([]string, 0, len(methods))
			for _, m := range methods {
				cmds = append(cmds, m.Command)
			}
			item.InstallCommand = strings.Join(cmds, " ; ")
			item.Status = "dry_run"
			results = append(results, item)
			continue
		}

		var ranCmds []string
		var outputs []string
		var lastErr error
		for _, m := range methods {
			ranCmds = append(ranCmds, m.Command)
			out, runErr := s.shell.RunShell(ctx, commandForMethod(m))
			if trimmed := strings.TrimSpace(out); trimmed != "" {
				outputs = append(outputs, trimmed)
			}
			if runErr != nil {
				lastErr = runErr
			}
			if _, lookErr := s.lookPath(h.Binary); lookErr != nil {
				lastErr = nil
				break
			}
		}

		item.InstallCommand = strings.Join(ranCmds, " ; ")
		if remainingPath, lookErr := s.lookPath(h.Binary); lookErr == nil {
			if lastErr != nil {
				item.Status = "failed"
				item.Error = fmt.Sprintf("uninstall command failed (%v); %s still exists at %s", lastErr, h.Binary, remainingPath)
			} else {
				item.Status = "partial"
				resolved, _ := filepath.EvalSymlinks(remainingPath)
				if strings.Contains(resolved, "copilot-shim") || strings.Contains(resolved, "/usr/share/code/") {
					item.Output = fmt.Sprintf("Reverted Sopwith Camel config, but %s at %s is bundled with VS Code (%s). Keep it or remove with sudo if needed.", h.Binary, remainingPath, resolved)
				} else {
					item.Output = fmt.Sprintf("Reverted Sopwith Camel config, but %s is still present at %s (installed via system package manager or root)", h.Binary, remainingPath)
				}
			}
			results = append(results, item)
			continue
		}

		if len(outputs) > 0 {
			item.Output = strings.Join(outputs, "\n")
		} else {
			item.Output = fmt.Sprintf("Uninstalled %s (%s) and reverted Sopwith Camel config", h.Binary, item.InstallCommand)
		}
		item.Status = "uninstalled"
		results = append(results, item)
	}
	return results, nil
}

func (s *Service) resolveHarnesses(harnessIDs []string) ([]registry.Harness, error) {
	if len(harnessIDs) == 0 {
		return nil, fmt.Errorf("select at least one harness")
	}
	harnesses := make([]registry.Harness, 0, len(harnessIDs))
	for _, id := range harnessIDs {
		h, ok := s.catalog.Get(id)
		if !ok {
			return nil, fmt.Errorf("unknown harness id %q", id)
		}
		harnesses = append(harnesses, h)
	}
	return harnesses, nil
}

func (s *Service) pickMethod(h registry.Harness) (*registry.InstallMethod, []string) {
	return s.pickMethodFrom(h.Install)
}

func methodSupportedOnOS(goos string, m registry.InstallMethod) bool {
	if goos == "windows" && m.Kind == "shell" {
		return false
	}
	if goos != "windows" && m.Kind == "powershell" {
		return false
	}
	return true
}

func commandForMethod(m registry.InstallMethod) string {
	if m.Kind == "powershell" {
		escaped := strings.ReplaceAll(m.Command, `"`, `\"`)
		return `powershell -NoProfile -ExecutionPolicy Bypass -Command "` + escaped + `"`
	}
	return m.Command
}

func formatMissingToolsError(action string, missing []string) string {
	seen := make(map[string]bool, len(missing))
	unique := make([]string, 0, len(missing))
	hasNPM := false
	for _, m := range missing {
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		unique = append(unique, m)
		if m == "npm" {
			hasNPM = true
		}
	}
	if len(unique) == 0 {
		return fmt.Sprintf("no native %s method supported on %s (click 'Install WSL2' in Manage Hub)", action, runtime.GOOS)
	}
	msg := fmt.Sprintf("missing prerequisite tools: %s", strings.Join(unique, ", "))
	if runtime.GOOS == "windows" && hasNPM {
		msg += " (click 'Install Node.js' in Manage Hub or run: winget install OpenJS.NodeJS.LTS)"
	}
	return msg
}

func firstShellMethod(methods []registry.InstallMethod) *registry.InstallMethod {
	for i := range methods {
		if methods[i].Kind == "shell" {
			return &methods[i]
		}
	}
	return nil
}

func wrapWSLCommand(cmd string) string {
	escaped := strings.ReplaceAll(cmd, `"`, `\"`)
	return `wsl -e bash -lc "` + escaped + `"`
}

func (s *Service) availableMethods(methods []registry.InstallMethod) []registry.InstallMethod {
	var out []registry.InstallMethod
	for _, m := range methods {
		if !methodSupportedOnOS(runtime.GOOS, m) {
			continue
		}
		ok := true
		for _, dep := range m.Requires {
			if _, err := s.lookPath(dep); err != nil {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, m)
		}
	}
	return out
}

func (s *Service) pickMethodFrom(methods []registry.InstallMethod) (*registry.InstallMethod, []string) {
	var allMissing []string
	for i := range methods {
		m := &methods[i]
		if !methodSupportedOnOS(runtime.GOOS, *m) {
			continue
		}
		var missing []string
		for _, dep := range m.Requires {
			if _, err := s.lookPath(dep); err != nil {
				missing = append(missing, dep)
			}
		}
		if len(missing) == 0 {
			return m, nil
		}
		allMissing = append(allMissing, missing...)
	}
	return nil, allMissing
}
