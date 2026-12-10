package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/backup"
	"github.com/sopwith-camel/sopwith-camel/internal/configaudit"
	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/diaglog"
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
	logs         *diaglog.Store
	homeDir      string
	workspaceDir string
	version      string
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
		logs:         diaglog.NewStore(filepath.Join(homeDir, ".sopwith-camel", "logs")),
		homeDir:      homeDir,
		workspaceDir: workspaceDir,
		version:      "0.1.0",
	}
}

func (s *Server) SetVersion(v string) {
	if strings.TrimSpace(v) != "" {
		s.version = strings.TrimSpace(v)
	}
}

func (s *Server) appVersion() string {
	if s.version == "" {
		return "0.1.0"
	}
	return s.version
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
	mux.HandleFunc("/api/logs", s.handleLogs)
	mux.HandleFunc("/api/logs/download", s.handleLogsDownload)

	staticFS, err := fs.Sub(ui.Assets, ".")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))
	return s.recoverMiddleware(mux)
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logs.Record(diaglog.Entry{
					Level:  "panic",
					Action: r.Method + " " + r.URL.Path,
					Error:  fmt.Sprintf("%v", rec),
					Stack:  string(debug.Stack()),
				})
				writeError(w, http.StatusInternalServerError, "internal server error (logged to diagnostic logs)")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logItemResults(action string, results []installer.ItemResult, dur time.Duration) {
	ms := dur.Milliseconds()
	for _, r := range results {
		lvl := "info"
		if r.Status == "failed" || r.Error != "" {
			lvl = "error"
		} else if r.Status == "partial" {
			lvl = "warn"
		}
		s.logs.Record(diaglog.Entry{
			Level:      lvl,
			Action:     action,
			HarnessID:  r.HarnessID,
			Command:    r.InstallCommand,
			Status:     r.Status,
			DurationMs: ms,
			Output:     r.Output,
			Error:      r.Error,
		})
	}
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
		"version":   s.appVersion(),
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

	start := time.Now()
	results, err := s.installer.Install(r.Context(), installer.Request{
		HarnessIDs:     req.Harnesses,
		Mode:           req.Mode,
		DryRun:         req.DryRun,
		ForceReinstall: req.ForceReinstall,
	}, func(ev installer.Event) {
		emitSSE("progress", ev)
	})
	if err != nil {
		s.logs.Record(diaglog.Entry{Level: "error", Action: "install", DurationMs: time.Since(start).Milliseconds(), Error: err.Error()})
		if wantsStream {
			emitSSE("error", map[string]string{"error": err.Error()})
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !req.DryRun {
		s.logItemResults("install", results, time.Since(start))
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
	start := time.Now()
	results, err := s.installer.Update(r.Context(), req.Harnesses, req.DryRun)
	if err != nil {
		s.logs.Record(diaglog.Entry{Level: "error", Action: "update", DurationMs: time.Since(start).Milliseconds(), Error: err.Error()})
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !req.DryRun {
		s.logItemResults("update", results, time.Since(start))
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
	start := time.Now()
	results, err := s.installer.Unregister(r.Context(), req.Harnesses, req.DryRun)
	if err != nil {
		s.logs.Record(diaglog.Entry{Level: "error", Action: "unregister", DurationMs: time.Since(start).Milliseconds(), Error: err.Error()})
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !req.DryRun {
		s.logItemResults("unregister", results, time.Since(start))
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
	start := time.Now()
	results, err := s.installer.Uninstall(r.Context(), req.Harnesses, req.DryRun)
	if err != nil {
		s.logs.Record(diaglog.Entry{Level: "error", Action: "uninstall", DurationMs: time.Since(start).Milliseconds(), Error: err.Error()})
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !req.DryRun {
		s.logItemResults("uninstall", results, time.Since(start))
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
		s.logs.Record(diaglog.Entry{Level: "error", Action: "rollback", Output: req.SnapshotID, Error: err.Error()})
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.logs.Record(diaglog.Entry{Level: "info", Action: "rollback", Status: "restored", Output: req.SnapshotID})

	writeJSON(w, http.StatusOK, map[string]any{
		"restored": req.SnapshotID,
	})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	entries, err := s.logs.Recent(50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logDir":  s.logs.Dir(),
		"entries": entries,
	})
}

func (s *Server) handleLogsDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	raw, err := s.logs.ExportBundle()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="sopwith-camel-logs.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
