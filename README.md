# Crewfitter

Crewfitter is a GUI-first, one-click / one-command outfitter for AI coding agent harnesses. It installs Tier 1 coding agents, configures YOLO (auto-approve) or Safe mode idempotently with automatic config snapshots, scans your machine and workspace for relevant packs and MCP servers, and verifies every installation.

## Tier 1 Harnesses

- `claude` (Claude Code)
- `agy` (Antigravity CLI)
- `codex` (OpenAI Codex CLI)
- `opencode` (OpenCode)
- `cursor` (Cursor CLI / `agent`)
- `copilot` (GitHub Copilot CLI)

## Quick Start

```bash
go build -o crewfitter ./cmd/crewfitter

# Launch the embedded Web GUI (default)
./crewfitter

# Launch bound to all interfaces (for remote / Tailscale access)
./crewfitter --bind 0.0.0.0 --port 4242

# Headless CLI commands
./crewfitter list
./crewfitter scan
./crewfitter doctor
./crewfitter install --dry-run claude agy codex
./crewfitter rollback
```

## Architecture

All core logic lives under `internal/` (`registry`, `backup`, `configpatch`, `installer`, `doctor`, `scanner`, `server`) with zero third-party Go dependencies in Phase 1. The static frontend in `ui/` is embedded into the single binary via `go:embed` and structured so a future Wails desktop entrypoint (`cmd/desktop`) can wrap the same core and UI into native `.dmg`, `.exe`, and `.AppImage` installers without rewriting business logic.
