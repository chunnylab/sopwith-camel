package server

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/crewfitter/crewfitter/internal/backup"
	"github.com/crewfitter/crewfitter/internal/doctor"
	"github.com/crewfitter/crewfitter/internal/installer"
	"github.com/crewfitter/crewfitter/internal/registry"
	"github.com/crewfitter/crewfitter/internal/scanner"
	"github.com/crewfitter/crewfitter/ui"
)

type Server struct {
	catalog      *registry.Catalog
	doctor       *doctor.Checker
	installer    *installer.Service
	backups      *backup.Store
	homeDir      string
	workspaceDir string
}

func New(cat *registry.Catalog, doc *doctor.Checker, inst *installer.Service, backups *backup.Store, homeDir, workspaceDir string) *Server {
	return &Server{
		catalog:      cat,
		doctor:       doc,
		installer:    inst,
		backups:      backups,
		homeDir:      homeDir,
		workspaceDir: workspaceDir,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/install", s.handleInstall)
	mux.HandleFunc("/api/rollback", s.handleRollback)

	staticFS, err := fs.Sub(ui.Assets, ".")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))
	return mux
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	docReport := s.doctor.CheckAll(r.Context(), s.catalog)
	scanReport := scanner.Scan(r.Context(), s.workspaceDir, s.homeDir)
	snaps, err := s.backups.List()
	if err != nil {
		snaps = []backup.Snapshot{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"harnesses": s.catalog.List(),
		"doctor":    docReport,
		"scan":      scanReport,
		"backups":   snaps,
	})
}

func (s *Server) handleInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req installer.Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}

	results, err := s.installer.Install(r.Context(), req, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"results": results,
	})
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		SnapshotID string `json:"snapshotId"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}

	if err := s.backups.Restore(req.SnapshotID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"restored": req.SnapshotID,
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
