package installer

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/crewfitter/crewfitter/internal/configpatch"
	"github.com/crewfitter/crewfitter/internal/registry"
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

func (osShellRunner) RunShell(ctx context.Context, command string) (string, error) {
	cmd := exec.CommandContext(ctx, "bash", "-lc", command)
	out, err := cmd.CombinedOutput()
	return string(out), err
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
		lookPath: exec.LookPath,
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
			if method == nil {
				item.Status = "failed"
				item.Error = fmt.Sprintf("missing prerequisite tools: %s", strings.Join(missing, ", "))
				send(Event{HarnessID: h.ID, Stage: "error", Message: item.Error})
				results = append(results, item)
				continue
			}

			item.InstallCommand = method.Command
			if req.DryRun {
				item.Status = "dry_run"
				send(Event{HarnessID: h.ID, Stage: "plan", Message: "[dry-run] " + method.Command})
			} else {
				send(Event{HarnessID: h.ID, Stage: "install", Message: "Running: " + method.Command})
				out, err := s.shell.RunShell(ctx, method.Command)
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

func (s *Service) pickMethod(h registry.Harness) (*registry.InstallMethod, []string) {
	var allMissing []string
	for i := range h.Install {
		m := &h.Install[i]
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
