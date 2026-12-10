package diaglog

import (
	"encoding/json"
	"testing"
)

func TestStoreRecordRecentAndExport(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	st.Record(Entry{Level: "info", Action: "install", HarnessID: "claude", Status: "installed"})
	st.Record(Entry{Level: "error", Action: "uninstall", HarnessID: "opencode", Status: "failed", Error: "timed out"})

	got, err := st.Recent(10)
	if err != nil {
		t.Fatalf("Recent() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(Recent) = %d, want 2", len(got))
	}
	if got[0].Action != "uninstall" || got[1].Action != "install" {
		t.Fatalf("unexpected order: %+v", got)
	}

	raw, err := st.ExportBundle()
	if err != nil {
		t.Fatalf("ExportBundle() error = %v", err)
	}
	var bundle map[string]any
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatalf("ExportBundle invalid JSON: %v", err)
	}
	if bundle["logDir"] != dir {
		t.Fatalf("bundle logDir = %v, want %s", bundle["logDir"], dir)
	}
}
