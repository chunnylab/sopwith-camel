package autoupdate

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
)

type fakeUpdater struct{ calls [][]string }

func (f *fakeUpdater) Update(_ context.Context, ids []string, _ bool) ([]installer.ItemResult, error) {
	f.calls = append(f.calls, ids)
	return []installer.ItemResult{
		{HarnessID: "claude", Status: "updated"},
		{HarnessID: "codex", Status: "failed", Error: "boom"},
		{HarnessID: "opencode", Status: "updated"},
	}, nil
}

func TestRunRecordsVersionsAndIsolatesFailures(t *testing.T) {
	home := t.TempDir()
	calls := 0
	check := func(context.Context) []doctor.HarnessStatus {
		calls++
		v := "1.0"
		if calls > 1 {
			v = "1.1"
		}
		return []doctor.HarnessStatus{
			{ID: "claude", Installed: true, Version: v},
			{ID: "codex", Installed: true, Version: "2.0"},
			{ID: "opencode", Installed: true, Version: "3.0"},
			{ID: "agy", Installed: false},
		}
	}
	up := &fakeUpdater{}
	rec, err := Run(context.Background(), home, check, up, false, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(up.calls[0]) != 3 {
		t.Fatalf("must update only installed agents: %v", up.calls)
	}
	byID := map[string]Entry{}
	for _, e := range rec.Entries {
		byID[e.HarnessID] = e
	}
	if byID["claude"].Status != "updated" || byID["claude"].After != "1.1" {
		t.Fatalf("claude: %+v", byID["claude"])
	}
	if byID["codex"].Status != "failed" || byID["opencode"].Status != "unchanged" {
		t.Fatalf("codex/opencode: %+v %+v", byID["codex"], byID["opencode"])
	}
	if rec.Failed() != 1 {
		t.Fatalf("Failed() = %d", rec.Failed())
	}
	st, _ := LoadState(home)
	if len(st.History) != 1 {
		t.Fatalf("history not persisted: %+v", st)
	}
}

func TestDryRunDoesNotPersist(t *testing.T) {
	home := t.TempDir()
	check := func(context.Context) []doctor.HarnessStatus {
		return []doctor.HarnessStatus{{ID: "claude", Installed: true, Version: "1"}}
	}
	if _, err := Run(context.Background(), home, check, &fakeUpdater{}, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if st, _ := LoadState(home); len(st.History) != 0 {
		t.Fatal("dry run must not write history")
	}
}

func TestCronEnableDisableKeepsOtherEntries(t *testing.T) {
	crontab := "30 1 * * * /usr/bin/backup\n"
	s := Scheduler{GOOS: "linux", Run: func(_ context.Context, stdin, name string, args ...string) (string, error) {
		if name == "crontab" && len(args) == 1 && args[0] == "-l" {
			return crontab, nil
		}
		if name == "crontab" && args[0] == "-" {
			crontab = stdin
		}
		return "", nil
	}}
	if err := s.Enable(context.Background(), "/bin/sc", 24); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(crontab, "/usr/bin/backup") || !strings.Contains(crontab, "autoupdate run") {
		t.Fatalf("crontab after enable: %q", crontab)
	}
	if err := s.Enable(context.Background(), "/bin/sc", 24); err != nil {
		t.Fatal(err)
	}
	if strings.Count(crontab, cronMarker) != 1 {
		t.Fatalf("enable must be idempotent: %q", crontab)
	}
	if !s.Enabled(context.Background()) {
		t.Fatal("Enabled() = false")
	}
	if err := s.Disable(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(crontab, "autoupdate") || !strings.Contains(crontab, "/usr/bin/backup") {
		t.Fatalf("crontab after disable: %q", crontab)
	}
}
