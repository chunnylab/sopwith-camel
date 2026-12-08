package registry

import "testing"

func TestLoadDefaultCatalog(t *testing.T) {
	cat, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault() error = %v", err)
	}

	got := cat.List()
	if len(got) != 6 {
		t.Fatalf("len(List()) = %d, want 6", len(got))
	}

	wantIDs := []string{"claude", "agy", "codex", "opencode", "cursor", "copilot"}
	for _, id := range wantIDs {
		h, ok := cat.Get(id)
		if !ok {
			t.Errorf("Get(%q) = false, want true", id)
			continue
		}
		if h.Binary == "" {
			t.Errorf("harness %q missing binary", id)
		}
		if len(h.Install) == 0 {
			t.Errorf("harness %q missing install methods", id)
		}
		if h.Yolo.Strategy == "" {
			t.Errorf("harness %q missing yolo strategy", id)
		}
	}
}

func TestLoadJSONRejectsDuplicateIDs(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": 1,
		"harnesses": [
			{"id": "claude", "name": "A", "binary": "claude", "install": [{"kind": "shell", "command": "echo a"}], "yolo": {"strategy": "json_merge", "configPath": "~/.claude/settings.json"}},
			{"id": "claude", "name": "B", "binary": "claude", "install": [{"kind": "shell", "command": "echo b"}], "yolo": {"strategy": "json_merge", "configPath": "~/.claude/settings.json"}}
		]
	}`)
	if _, err := LoadJSON(raw); err == nil {
		t.Fatal("LoadJSON() expected error on duplicate id, got nil")
	}
}

func TestLoadJSONRejectsInvalidStrategy(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": 1,
		"harnesses": [
			{"id": "bad", "name": "Bad", "binary": "bad", "install": [{"kind": "shell", "command": "echo a"}], "yolo": {"strategy": "magic"}}
		]
	}`)
	if _, err := LoadJSON(raw); err == nil {
		t.Fatal("LoadJSON() expected error on unknown yolo strategy, got nil")
	}
}
