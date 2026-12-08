package registry

import "testing"

func TestLoadDefaultAddonsCatalog(t *testing.T) {
	ac, err := LoadDefaultAddons()
	if err != nil {
		t.Fatalf("LoadDefaultAddons() error = %v", err)
	}
	if len(ac.ListAddons()) < 5 {
		t.Fatalf("expected at least 5 default MCP addons, got %d", len(ac.ListAddons()))
	}
	if len(ac.ListSkills()) < 3 {
		t.Fatalf("expected at least 3 default skills, got %d", len(ac.ListSkills()))
	}
	if len(ac.ListPacks()) != 4 {
		t.Fatalf("expected 4 role packs, got %d", len(ac.ListPacks()))
	}
	if _, ok := ac.GetPack("frontend-pack"); !ok {
		t.Fatal("missing frontend-pack")
	}
	if _, ok := ac.GetAddon("aws-mcp"); !ok {
		t.Fatal("missing aws-mcp")
	}
}

func TestLoadAddonsJSONRejectsUnknownPackRef(t *testing.T) {
	raw := []byte(`{
		"schemaVersion": 1,
		"addons": [],
		"skills": [],
		"packs": [{"id": "bad", "name": "Bad", "addons": ["missing-mcp"], "skills": []}]
	}`)
	if _, err := LoadAddonsJSON(raw); err == nil {
		t.Fatal("expected error for unknown addon reference in pack")
	}
}
