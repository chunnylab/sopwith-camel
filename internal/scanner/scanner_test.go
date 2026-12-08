package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanDetectsBoto3AndFrontendAndRecommendsAddons(t *testing.T) {
	ws := t.TempDir()
	home := t.TempDir()

	if err := os.WriteFile(filepath.Join(ws, "requirements.txt"), []byte("boto3==1.35.0\nfastapi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "package.json"), []byte(`{"dependencies":{"next":"15.0.0","react":"19.0.0"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	fakeLookup := func(file string) (string, error) {
		if file == "aws" || file == "gh" {
			return "/usr/bin/" + file, nil
		}
		return "", os.ErrNotExist
	}

	rep := ScanWithLookup(context.Background(), ws, home, fakeLookup)

	hasRec := func(id string) bool {
		for _, r := range rep.Recommendations {
			if r.ID == id {
				return true
			}
		}
		return false
	}

	for _, want := range []string{"aws-mcp", "frontend-pack", "playwright-mcp", "github-mcp", "backend-pack"} {
		if !hasRec(want) {
			t.Errorf("expected recommendation %q, got %+v", want, rep.Recommendations)
		}
	}
}
