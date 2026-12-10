package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configaudit"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
	"github.com/sopwith-camel/sopwith-camel/internal/scanner"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
	"github.com/sopwith-camel/sopwith-camel/ui"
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
	mux.HandleFunc("/api/update", s.handleUpdate)
	mux.HandleFunc("/api/unregister", s.handleUnregister)
	mux.HandleFunc("/api/uninstall", s.handleUninstall)
	mux.HandleFunc("/api/audit", s.handleAudit)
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

	wantsStream := strings.Contains(r.Header.Get("Accept"), "text/event-stream")
	var flusher http.Flusher
	if wantsStream {
		if f, ok := w.(http.Flusher); ok {
			flusher = f
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
		} else {
			wantsStream = false
		}
	}

	emitSSE := func(event string, payload any) {
		if !wantsStream || flusher == nil {
			return
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return
		}
		_, _ = w.Write([]byte("event: " + event + "\ndata: " + string(b) + "\n\n"))
		flusher.Flush()
	}

	results, err := s.installer.Install(r.Context(), installer.Request{
		HarnessIDs:     req.Harnesses,
		Mode:           req.Mode,
		DryRun:         req.DryRun,
		ForceReinstall: req.ForceReinstall,
	}, func(ev installer.Event) {
		emitSSE("progress", ev)
	})
	if err != nil {
		if wantsStream {
			emitSSE("error", map[string]string{"error": err.Error()})
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var syncResults []syncer.SyncItem
	if (len(req.Packs) > 0 || len(req.Addons) > 0 || len(req.Skills) > 0) && s.syncer != nil {
		emitSSE("phase", map[string]string{"stage": "sync", "message": "Syncing MCP plugins and workflow skills..."})
		syncResults, err = s.syncer.Sync(syncer.Request{
			HarnessIDs: req.Harnesses,
			PackIDs:    req.Packs,
			AddonIDs:   req.Addons,
			SkillIDs:   req.Skills,
			DryRun:     req.DryRun,
		})
		if err != nil {
			if wantsStream {
				emitSSE("error", map[string]string{"error": err.Error()})
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	emitSSE("phase", map[string]string{"stage": "audit", "message": "Auditing configs for duplicates or broken links..."})
	auditRep := configaudit.NewEngine(s.homeDir, s.addons, s.backups).Run(configaudit.Options{
		Fix:    !req.DryRun,
		DryRun: req.DryRun,
	})

	var pathResult *configpatch.PathResult
	if req.Mode != configpatch.ModeSafe && s.usesWrapperShim(req.Harnesses) {
		emitSSE("phase", map[string]string{"stage": "path", "message": "Checking shell PATH for wrapper shims..."})
		pr, err := configpatch.NewEngine(s.homeDir, s.backups).EnsureShimPath("", req.DryRun)
		if err != nil {
			if wantsStream {
				emitSSE("error", map[string]string{"error": "configure PATH: " + err.Error()})
				return
			}
			writeError(w, http.StatusInternalServerError, "configure PATH: "+err.Error())
			return
		}
		pathResult = &pr
	}

	finalPayload := map[string]any{
		"results":     results,
		"syncResults": syncResults,
		"audit":       auditRep,
		"pathResult":  pathResult,
	}
	if wantsStream {
		emitSSE("complete", finalPayload)
		return
	}
	writeJSON(w, http.StatusOK, finalPayload)
}

func (s *Server) usesWrapperShim(ids []string) bool {
	for _, id := range ids {
		if h, ok := s.catalog.Get(id); ok && h.Yolo.Strategy == registry.StrategyWrapperShim {
			return true
		}
	}
	return false
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Harnesses []string `json:"harnesses"`
		DryRun    bool     `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}
	results, err := s.installer.Update(r.Context(), req.Harnesses, req.DryRun)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleUnregister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Harnesses []string `json:"harnesses"`
		DryRun    bool     `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}
	results, err := s.installer.Unregister(r.Context(), req.Harnesses, req.DryRun)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleUninstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Harnesses []string `json:"harnesses"`
		DryRun    bool     `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}
	results, err := s.installer.Uninstall(r.Context(), req.Harnesses, req.DryRun)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Fix    bool `json:"fix"`
		DryRun bool `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request JSON: "+err.Error())
		return
	}
	rep := configaudit.NewEngine(s.homeDir, s.addons, s.backups).Run(configaudit.Options{
		Fix:    req.Fix,
		DryRun: req.DryRun,
	})
	writeJSON(w, http.StatusOK, map[string]any{"audit": rep})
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
	auditRep := configaudit.NewEngine(s.homeDir, s.addons, s.backups).Run(configaudit.Options{
		Fix:    !req.DryRun,
		DryRun: req.DryRun,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"syncResults": items,
		"audit":       auditRep,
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
