package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/crewfitter/crewfitter/internal/backup"
	"github.com/crewfitter/crewfitter/internal/configpatch"
	"github.com/crewfitter/crewfitter/internal/doctor"
	"github.com/crewfitter/crewfitter/internal/installer"
	"github.com/crewfitter/crewfitter/internal/registry"
	"github.com/crewfitter/crewfitter/internal/syncer"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	cat, err := registry.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	addons, err := registry.LoadDefaultAddons()
	if err != nil {
		t.Fatal(err)
	}
	store := backup.NewStore(filepath.Join(home, ".crewfitter", "backups"))
	patcher := configpatch.NewEngine(home, store)
	doc := doctor.NewChecker(home, patcher)
	inst := installer.NewService(cat, patcher)
	syncEng := syncer.NewEngine(home, addons, store)
	return New(cat, addons, doc, inst, syncEng, store, home, ws)
}

func TestStateAndStaticUI(t *testing.T) {
	srv := newTestServer(t)
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("Crewfitter")) {
		t.Fatalf("GET / code=%d, expected embedded UI", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state code=%d", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON from /api/state: %v", err)
	}
	if len(payload["harnesses"].([]any)) != 6 {
		t.Fatalf("expected 6 harnesses in /api/state")
	}
	if len(payload["packs"].([]any)) != 4 {
		t.Fatalf("expected 4 packs in /api/state")
	}
}

func TestInstallSyncAndRollbackValidation(t *testing.T) {
	srv := newTestServer(t)
	h := srv.Handler()

	// Reject GET on /api/install
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/install", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/install code=%d, want 405", rec.Code)
	}

	// Reject unknown harness ID
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/install", bytes.NewBufferString(`{"harnesses":["unknown"],"dryRun":true}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/install unknown code=%d, want 400", rec.Code)
	}

	// Dry-run sync via /api/sync succeeds
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sync", bytes.NewBufferString(`{"harnesses":["claude"],"packs":["frontend-pack"],"dryRun":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/sync dryRun code=%d, want 200", rec.Code)
	}

	// Reject path traversal on rollback
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/rollback", bytes.NewBufferString(`{"snapshotId":"../etc/passwd"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/rollback traversal code=%d, want 400", rec.Code)
	}
}
