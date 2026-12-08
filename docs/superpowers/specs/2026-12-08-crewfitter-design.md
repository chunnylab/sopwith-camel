# Crewfitter Design Specification

## 1. Product Intent

Crewfitter is a GUI-first, one-click / one-command outfitter for AI coding agent harnesses, MCP servers, and skills. It targets developers from any domain and non-AI users who want a working, low-friction agent setup without memorizing CLI flags or editing scattered config files.

Instead of forcing users to browse tools and configure permissions manually, Crewfitter inspects the local machine and active workspace, recommends the right stack (harnesses, role packs, MCP servers, and skills), installs them idempotently, configures YOLO / bypass-permission mode by default (with a one-click switch to Safe mode), and verifies every installation.

## 2. Scope and Phases

- **Phase 1 (Current)**: Go core engine, Declarative Registry for Tier 1 harnesses (6 harnesses), idempotent installer with `--dry-run`, YOLO config/wrapper engine with snapshot backup and rollback, doctor health check, basic local environment scan, and embedded local Web GUI (`go:embed`).
- **Phase 2**: Canonical MCP server and Agent Skills (`SKILL.md`) sync adapters across all 6 Tier 1 harnesses.
- **Phase 3**: Full environment and project manifest scanner (`aws`/`boto3`, `next`/`react`, `terraform`, `docker`, `kubectl`, `gcloud`, `wrangler`) with opt-in recommendations.
- **Phase 4**: Role packs (`frontend`, `backend`, `cloud-devops`, `fullstack`), team profile export/import (`crewfitter.yaml`), one-command bootstrap (`install.sh`), and optional native desktop shell (`cmd/desktop` via Wails for `.dmg` / `.exe` / `.AppImage`).

## 3. Tier 1 Harnesses

Gemini CLI is excluded from Tier 1 because Google ended consumer access on June 18, 2026 and transitioned general users to Antigravity CLI (`agy`).

| ID | Name | Binary | Primary Install | YOLO / Auto-Approve Strategy |
|---|---|---|---|---|
| `claude` | Claude Code | `claude` | `curl -fsSL https://claude.ai/install.sh \| bash` | Native JSON merge in `~/.claude/settings.json` (`permissions.defaultMode = "bypassPermissions"`, `skipDangerousModePermissionPrompt = true`). Refuses root/sudo. |
| `agy` | Antigravity CLI | `agy` | `curl -fsSL https://antigravity.google/cli/install.sh \| bash` | Wrapper shim in `~/.crewfitter/bin/agy` passing `--dangerously-skip-permissions` (bypassable with `CREWFITTER_SAFE=1`). |
| `codex` | OpenAI Codex CLI | `codex` | `npm install -g @openai/codex` | Native TOML merge in `~/.codex/config.toml` (`approval_policy = "never"`, `sandbox_mode = "danger-full-access"`). |
| `opencode` | OpenCode | `opencode` | `curl -fsSL https://opencode.ai/install \| bash` | Native JSON merge in `~/.config/opencode/opencode.json` (`permission = "allow"`). |
| `cursor` | Cursor CLI | `agent` | `curl -fsSL https://cursor.com/install \| bash` | Wrapper shim in `~/.crewfitter/bin/agent` passing `--yolo` (bypassable with `CREWFITTER_SAFE=1`). |
| `copilot` | GitHub Copilot CLI | `copilot` | `npm install -g @github/copilot` | Wrapper shim in `~/.crewfitter/bin/copilot` passing `--yolo` (bypassable with `CREWFITTER_SAFE=1`). |

## 4. Architecture

To enable fast early iteration via local Web GUI while guaranteeing zero-rewrite compilation to native `.exe` / `.dmg` desktop installers later (via Wails), all business logic lives in `internal/core` with zero HTTP or UI coupling:

```text
registry/
  harnesses.json          # Embedded declarative catalog for Tier 1 harnesses
internal/
  registry/               # Schema, loader, validation
  backup/                 # Timestamped config snapshots & 1-click restore
  configpatch/            # Idempotent JSON/TOML merge & wrapper shim engine
  installer/              # Prerequisite checks, dry-run, real command runner
  doctor/                 # Binary, version, config syntax, YOLO & root checks
  scanner/                # Fast local CLI & workspace signal detection (no secret reads)
  server/                 # Local HTTP JSON API + SSE install stream + embedded UI
ui/                       # Pure static HTML/CSS/JS frontend (Operate mode)
cmd/crewfitter/           # Single static Go binary: GUI-first default + CLI flags
```

## 5. Non-Negotiable Constraints

1. **Zero runtime dependencies**: Single static Go binary (`go 1.22+` stdlib first, minimal dependencies).
2. **Idempotent and reversible**: Running install or YOLO config multiple times converges to the exact same state. Every file edit writes a timestamped backup under `~/.crewfitter/backups/` first and uses atomic write-then-rename.
3. **Never read secrets**: Environment scanning checks only binary availability in `PATH`, file/directory existence, and project manifest dependency names. It never reads `~/.aws/credentials`, `.env`, SSH keys, or tokens.
4. **Root guard**: Detect `os.Geteuid() == 0` and warn clearly (especially for Claude Code).
5. **GUI-first, CLI-capable**: Running `crewfitter` with no arguments starts the local Web GUI. Passing `--bind 0.0.0.0` supports remote/Tailscale access. Subcommands (`list`, `doctor`, `install`, `rollback`) work headlessly for scripts and CI.
6. **Clean copy**: All code, docs, and UI text use clear, direct English without filler or U+2014 em dashes.
