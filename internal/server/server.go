package server

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/crewfitter/crewfitter/internal/backup"
	"github.com/crewfitter/crewfitter/internal/configpatch"
	"github.com/crewfitter/crewfitter/internal/doctor"
	"github.com/crewfitter/crewfitter/internal/installer"
	"github.com/crewfitter/crewfitter/internal/registry"
	"github.com/crewfitter/crewfitter/internal/scanner"
	"github.com/crewfitter/crewfitter/internal/syncer"
	"github.com/crewfitter/crewfitter/ui"
)

type Server struct {
	catalog      *registry.Catalog
	addons       *registry.AddonsCatalog
	doctor       *doctor.Checker
	installer    *installer.Service
	syncer       *syncer.Engine
	backups      *backup.Store
	homeDir      string
	workspaceDir string
}

func New(
	cat *registry.Catalog,
	addons *registry.AddonsCatalog,
	doc *doctor.Checker,
	inst *installer.Service,
	syncEng *syncer.Engine,
	backups *backup.Store,
	homeDir, workspaceDir string,
) *Server {
	return &Server{
		catalog:      cat,
		addons:       addons,
		doctor:       doc,
		installer:    inst,
		syncer:       syncEng,
		backups:      backups,
		homeDir:      homeDir,
		workspaceDir: workspaceDir,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/install", s.handleInstall)
	mux.HandleFunc("/api/sync", s.handleSync)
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

	harnesses := s.catalog.List()
	harnessIDs := make([]string, 0, len(harnesses))
	for _, h := range harnesses {
		harnessIDs = append(harnessIDs, h.ID)
	}
	var installed syncer.InstalledReport
	if s.syncer != nil {
		installed = s.syncer.InspectInstalled(harnessIDs)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"harnesses": harnesses,
		"packs":     s.addons.ListPacks(),
		"addons":    s.addons.ListAddons(),
		"skills":    s.addons.ListSkills(),
		"installed": installed,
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

	var req struct {
		Harnesses      []string         `json:"harnesses"`
		Mode           configpatch.Mode `json:"mode"`
		DryRun         bool             `json:"dryRun"`
		ForceReinstall bool             `json:"forceReinstall,omitempty"`
		Packs          []string         `json:"packs,omitempty"`
		Addons         []string         `json:"addons,omitempty"`
		Skills         []string         `json:"skills,omitempty"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}

	results, err := s.installer.Install(r.Context(), installer.Request{
		HarnessIDs:     req.Harnesses,
		Mode:           req.Mode,
		DryRun:         req.DryRun,
		ForceReinstall: req.ForceReinstall,
	}, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var syncResults []syncer.SyncItem
	if (len(req.Packs) > 0 || len(req.Addons) > 0 || len(req.Skills) > 0) && s.syncer != nil {
		syncResults, err = s.syncer.Sync(syncer.Request{
			HarnessIDs: req.Harnesses,
			PackIDs:    req.Packs,
			AddonIDs:   req.Addons,
			SkillIDs:   req.Skills,
			DryRun:     req.DryRun,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"results":     results,
		"syncResults": syncResults,
	})
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req syncer.Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}

	items, err := s.syncer.Sync(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"syncResults": items})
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
