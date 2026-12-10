package autoupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
)

const (
	cronMarker   = "# sopwith-camel-autoupdate"
	taskName     = "SopwithCamelAutoUpdate"
	maxHistory   = 30
	DefaultHours = 24
)

// Entry records one agent's update outcome.
type Entry struct {
	HarnessID string `json:"harnessId"`
	Before    string `json:"before"`
	After     string `json:"after"`
	Status    string `json:"status"` // updated, unchanged, failed, dry_run
	Error     string `json:"error,omitempty"`
}

type RunRecord struct {
	At      time.Time `json:"at"`
	Entries []Entry   `json:"entries"`
}

type State struct {
	History []RunRecord `json:"history"`
}

type Updater interface {
	Update(ctx context.Context, ids []string, dryRun bool) ([]installer.ItemResult, error)
}

type Checker interface {
	Installed(ctx context.Context) []doctor.HarnessStatus
}

func StatePath(home string) string {
	return filepath.Join(home, ".sopwith-camel", "autoupdate.json")
}

func LoadState(home string) (State, error) {
	var s State
	b, err := os.ReadFile(StatePath(home))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func saveState(home string, s State) error {
	if len(s.History) > maxHistory {
		s.History = s.History[len(s.History)-maxHistory:]
	}
	p := StatePath(home)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Run updates every installed agent and records before/after versions.
// A failure for one agent never stops the others.
func Run(ctx context.Context, home string, check func(context.Context) []doctor.HarnessStatus, up Updater, dryRun bool, now time.Time) (RunRecord, error) {
	rec := RunRecord{At: now.UTC()}
	before := map[string]string{}
	var ids []string
	for _, h := range check(ctx) {
		if h.Installed {
			ids = append(ids, h.ID)
			before[h.ID] = h.Version
		}
	}
	if len(ids) == 0 {
		return rec, nil
	}
	results, err := up.Update(ctx, ids, dryRun)
	if err != nil {
		return rec, err
	}
	after := map[string]string{}
	if !dryRun {
		for _, h := range check(ctx) {
			after[h.ID] = h.Version
		}
	}
	for _, r := range results {
		e := Entry{HarnessID: r.HarnessID, Before: before[r.HarnessID], After: after[r.HarnessID]}
		switch {
		case r.Status == "failed" || r.Error != "":
			e.Status, e.Error = "failed", r.Error
		case dryRun:
			e.Status = "dry_run"
		case e.Before != e.After:
			e.Status = "updated"
		default:
			e.Status = "unchanged"
		}
		rec.Entries = append(rec.Entries, e)
	}
	if !dryRun {
		st, _ := LoadState(home)
		st.History = append(st.History, rec)
		if err := saveState(home, st); err != nil {
			return rec, err
		}
	}
	return rec, nil
}

func (r RunRecord) Failed() int {
	n := 0
	for _, e := range r.Entries {
		if e.Status == "failed" {
			n++
		}
	}
	return n
}

// Scheduler installs or removes the OS-level recurring job.
type Scheduler struct {
	GOOS string
	Run  func(ctx context.Context, stdin string, name string, args ...string) (string, error)
}

func NewScheduler() Scheduler {
	return Scheduler{GOOS: runtime.GOOS, Run: func(ctx context.Context, stdin, name string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}}
}

func (s Scheduler) Enable(ctx context.Context, exe string, hours int) error {
	if hours < 1 {
		hours = DefaultHours
	}
	if s.GOOS == "windows" {
		_, err := s.Run(ctx, "", "schtasks", "/Create", "/F", "/TN", taskName,
			"/SC", "HOURLY", "/MO", fmt.Sprint(hours), "/TR", fmt.Sprintf(`"%s" autoupdate run`, exe))
		return err
	}
	cur, _ := s.Run(ctx, "", "crontab", "-l")
	lines := stripMarker(cur)
	line := fmt.Sprintf("0 */%d * * * %q autoupdate run >/dev/null 2>&1 %s", hours, exe, cronMarker)
	if hours >= 24 {
		line = fmt.Sprintf("0 4 * * * %q autoupdate run >/dev/null 2>&1 %s", exe, cronMarker)
	}
	_, err := s.Run(ctx, strings.Join(append(lines, line), "\n")+"\n", "crontab", "-")
	return err
}

func (s Scheduler) Disable(ctx context.Context) error {
	if s.GOOS == "windows" {
		_, err := s.Run(ctx, "", "schtasks", "/Delete", "/F", "/TN", taskName)
		return err
	}
	cur, _ := s.Run(ctx, "", "crontab", "-l")
	lines := stripMarker(cur)
	if len(lines) == 0 {
		_, err := s.Run(ctx, "", "crontab", "-r")
		_ = err
		return nil
	}
	_, err := s.Run(ctx, strings.Join(lines, "\n")+"\n", "crontab", "-")
	return err
}

func (s Scheduler) Enabled(ctx context.Context) bool {
	if s.GOOS == "windows" {
		_, err := s.Run(ctx, "", "schtasks", "/Query", "/TN", taskName)
		return err == nil
	}
	cur, _ := s.Run(ctx, "", "crontab", "-l")
	return strings.Contains(cur, cronMarker)
}

func stripMarker(crontab string) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimRight(crontab, "\n"), "\n") {
		if l == "" || strings.Contains(l, cronMarker) || strings.HasPrefix(l, "no crontab for") {
			continue
		}
		out = append(out, l)
	}
	return out
}
