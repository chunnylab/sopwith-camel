# Crewfitter Phase 1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build Phase 1 of Crewfitter: a single static Go binary with a declarative Tier 1 harness registry, idempotent installer (`--dry-run` and live execution), YOLO/Safe config and wrapper engine with snapshot backup/rollback, doctor verification, fast environment scanner, and an embedded GUI-first Web UI.

**Architecture:** All domain logic lives in focused Go packages under `internal/` (`registry`, `backup`, `configpatch`, `installer`, `doctor`, `scanner`, `server`) using Go stdlib first and embedded JSON/UI assets via `go:embed`. `cmd/crewfitter` launches the Web GUI by default and exposes headless CLI commands (`list`, `doctor`, `install`, `rollback`, `scan`) using the same core services.

**Tech Stack:** Go 1.27 (stdlib `net/http`, `embed`, `os/exec`, `encoding/json`, `testing`), zero external Go dependencies in Phase 1 (minimal, deterministic TOML section/key updater with full unit tests), vanilla HTML/CSS/JS embedded UI.

**Spec:** `docs/superpowers/specs/2026-12-08-crewfitter-design.md`

## Global Constraints

- Go module path: `github.com/crewfitter/crewfitter`
- Zero third-party Go dependencies for Phase 1 (stdlib only, `go vet ./...` and `go test -race ./...` must pass with 0 failures)
- Every config modification creates a timestamped backup under `<stateDir>/backups/` and writes atomically (temp file + rename)
- Scanner never reads secret files (`.env`, `~/.aws/credentials`, keys, tokens)
- All code, docs, and UI copy follow Chunny Writing Style (no U+2014 em dashes, concise, concrete English)
- Server binds `127.0.0.1:4242` by default and accepts `--bind` (e.g. `0.0.0.0`) and `--port` flags

## Review Focus

- Existing user JSON/TOML config files with unrelated keys must be preserved intact after YOLO merge and restored byte-for-byte on rollback.
- Malformed existing JSON config must fail cleanly with a clear error rather than overwriting or truncating the file.
- Running YOLO enable twice (idempotency) must not duplicate TOML keys, wrapper scripts, or backup loops.
- Wrapper shims must resolve the real binary without infinite self-recursion even when `~/.local/bin` is first in `PATH`, and must honor `CREWFITTER_SAFE=1`.
- HTTP API must reject unknown harness IDs, path traversal in backup restore IDs, and non-POST mutating requests.

---

### Task 1: Go Module & Declarative Tier 1 Registry

**Files:**
- Create: `go.mod`
- Create: `registry/harnesses.json`
- Create: `internal/registry/registry.go`
- Test: `internal/registry/registry_test.go`

**Interfaces:**
- Produces: `type Harness`, `type InstallMethod`, `type YoloSpec`, `func LoadDefault() (*Catalog, error)`, `func LoadJSON(data []byte) (*Catalog, error)`, `func (c *Catalog) List() []Harness`, `func (c *Catalog) Get(id string) (Harness, bool)`

- [ ] **Step 1: Initialize `go.mod` and create `registry/harnesses.json`** with all 6 Tier 1 harnesses (`claude`, `agy`, `codex`, `opencode`, `cursor`, `copilot`).
- [ ] **Step 2: Write failing tests in `internal/registry/registry_test.go`** verifying all 6 Tier 1 harnesses load, required fields are non-empty, invalid JSON/duplicate IDs return errors, and `Get("claude")` returns expected metadata.
- [ ] **Step 3: Implement `internal/registry/registry.go`** with embedded default catalog and strict validation.
- [ ] **Step 4: Run `go test -race ./internal/registry/...`** and confirm PASS.

### Task 2: Snapshot Backup & Atomic File Restore

**Files:**
- Create: `internal/backup/backup.go`
- Test: `internal/backup/backup_test.go`

**Interfaces:**
- Produces: `type Store`, `type Snapshot`, `func NewStore(rootDir string) *Store`, `func (s *Store) Save(targetPath string) (*Snapshot, error)`, `func (s *Store) List() ([]Snapshot, error)`, `func (s *Store) Restore(id string) error`, `func WriteFileAtomic(path string, data []byte, perm os.FileMode) error`

- [ ] **Step 1: Write failing tests in `internal/backup/backup_test.go`** covering saving an existing file, saving a non-existent file (records `Existed: false` so restore removes it), byte-for-byte restore, path traversal rejection on `Restore("../etc/passwd")`, and atomic write.
- [ ] **Step 2: Implement `internal/backup/backup.go`** with safe snapshot IDs (`^[a-zA-Z0-9_-]+$`), metadata JSON, and atomic temp-file-then-rename writes.
- [ ] **Step 3: Run `go test -race ./internal/backup/...`** and confirm PASS.

### Task 3: Idempotent YOLO / Safe Config & Wrapper Engine

**Files:**
- Create: `internal/configpatch/patch.go`
- Test: `internal/configpatch/patch_test.go`

**Interfaces:**
- Consumes: `internal/registry.Harness`, `internal/backup.Store`
- Produces: `type Mode string` (`ModeYolo`, `ModeSafe`), `type Result`, `type Engine`, `func NewEngine(homeDir string, backups *backup.Store) *Engine`, `func (e *Engine) Apply(h registry.Harness, mode Mode, dryRun bool) (Result, error)`

- [ ] **Step 1: Write failing tests in `internal/configpatch/patch_test.go`** covering:
  - JSON deep-merge for `claude` preserving unrelated keys, idempotency on repeat apply, and malformed JSON error rejection
  - TOML top-level key upsert for `codex` preserving existing tables/keys without duplication
  - Wrapper shim generation for `agy`/`cursor`/`copilot` with `CREWFITTER_SAFE=1` support and self-recursion guard
  - Safe mode reverting YOLO settings cleanly and `dryRun: true` leaving disk untouched
- [ ] **Step 2: Implement `internal/configpatch/patch.go`**.
- [ ] **Step 3: Run `go test -race ./internal/configpatch/...`** and confirm PASS.

### Task 4: Environment Scanner, Doctor & Installer Engine

**Files:**
- Create: `internal/scanner/scanner.go`
- Test: `internal/scanner/scanner_test.go`
- Create: `internal/doctor/doctor.go`
- Test: `internal/doctor/doctor_test.go`
- Create: `internal/installer/installer.go`
- Test: `internal/installer/installer_test.go`

**Interfaces:**
- Produces:
  - `scanner.Scan(ctx, workspaceDir, homeDir) Report` (detects installed CLIs, config presence, workspace manifests like `package.json`, `pyproject.toml`, `requirements.txt`, `*.tf`, and produces recommended packs/addons without reading secrets)
  - `doctor.CheckAll(ctx, catalog, homeDir) Report` (checks each harness binary in PATH, version, config validity, YOLO active state, root warning)
  - `installer.Runner` with `Run(ctx, req InstallRequest, emit func(Event)) ([]ItemResult, error)` supporting `DryRun`, `Mode`, prerequisite check, install command execution, YOLO apply, and post-install doctor check

- [ ] **Step 1: Write failing tests** for `scanner`, `doctor`, and `installer` (using fake command runner & temp dirs so tests never mutate host state).
- [ ] **Step 2: Implement `scanner`, `doctor`, and `installer`**.
- [ ] **Step 3: Run `go test -race ./internal/...`** and confirm PASS.

### Task 5: HTTP API, Embedded Web GUI & CLI Entrypoint

**Files:**
- Create: `ui/index.html`
- Create: `ui/styles.css`
- Create: `ui/app.js`
- Create: `ui/embed.go`
- Create: `internal/server/server.go`
- Test: `internal/server/server_test.go`
- Create: `cmd/crewfitter/main.go`
- Create: `README.md`

**Interfaces:**
- HTTP endpoints:
  - `GET /` (embedded Web UI)
  - `GET /api/state` (harnesses, doctor report, environment scan, backups, OS/root info)
  - `POST /api/scan` (re-scan workspace)
  - `POST /api/install` (JSON body `{harnesses, mode, dryRun}`, returns structured results and streams progress via SSE or step list)
  - `POST /api/rollback` (JSON body `{snapshotId}`, restores backup)
- CLI commands:
  - `crewfitter` (default: starts Web GUI server)
  - `crewfitter list`, `crewfitter scan`, `crewfitter doctor`, `crewfitter install [--dry-run] [--mode yolo|safe] <ids...>`, `crewfitter rollback <id>`

- [ ] **Step 1: Write failing API tests in `internal/server/server_test.go`** covering `/api/state`, unknown harness rejection (400), method enforcement (405), dry-run install, and invalid rollback ID rejection (400).
- [ ] **Step 2: Implement `internal/server/server.go`, `ui/*` (crafted with `impeccable` Operate-mode standards), and `cmd/crewfitter/main.go`**.
- [ ] **Step 3: Run full verification**: `go test -race ./...`, `go vet ./...`, build binary, test CLI subcommands (`list`, `scan`, `doctor`, `install --dry-run`), and start live Web GUI on `0.0.0.0:4242` for visual verification.
