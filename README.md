<p align="center">
  <img src="ui/icons/logo.jpg" alt="Sopwith Camel Mascot" width="120" />
</p>

# Sopwith Camel

Sopwith Camel is a local-first hub for installing, updating, configuring, and uninstalling AI coding agent CLIs using their official commands. It manages Autopilot and default permission modes with automatic config backups, syncs cross-harness MCP servers and workflow skills, configures your shell `PATH`, and audits configs for bloat or duplicate aliases.

> **Why "Sopwith Camel"?** Named after the 1916 British biplane and inspired by the classic comic-strip idea of a pet house serving as a flying-ace home base: a cozy home where all your coding agents live, stay updated, and launch on Autopilot.

## Supported Tier 1 Harnesses

- `claude` (Claude Code)
- `agy` (Antigravity CLI)
- `codex` (OpenAI Codex CLI)
- `opencode` (OpenCode)
- `cursor` (Cursor CLI / `agent`)
- `copilot` (GitHub Copilot CLI, often bundled by default with VS Code)

## Quick Start

```bash
go build -o sopwith-camel ./cmd/sopwith-camel

# Launch the embedded Web GUI (opens Manage Hub if agents are already installed)
./sopwith-camel

# Launch bound to all interfaces (for remote / Tailscale access)
./sopwith-camel --bind 0.0.0.0 --port 4242

# Headless CLI commands
./sopwith-camel list
./sopwith-camel scan
./sopwith-camel doctor
./sopwith-camel install --dry-run claude agy codex
./sopwith-camel update --dry-run claude agy
./sopwith-camel unregister --dry-run agy
./sopwith-camel uninstall --dry-run agy
./sopwith-camel audit --fix
./sopwith-camel rollback
```

## Architecture

Core logic lives under `internal/` (`registry`, `backup`, `configpatch`, `configaudit`, `installer`, `syncer`, `doctor`, `scanner`, `server`) with zero third-party Go dependencies. The static frontend in `ui/` is embedded into the single binary via `go:embed`.

## Session & Isolation Model

Sopwith Camel manages installation, permission configuration, MCP/skill syncing, and config hygiene without interfering with agent runtime sessions:

- **Native session ownership:** Each harness (`claude`, `agy`, `codex`, `opencode`, `cursor`, `copilot`) stores and manages its own conversation history, auth state, and runtime sessions in its native user directory. Sopwith Camel never reads, migrates, or deletes session transcripts.
- **Zero runtime proxying:** For `claude`, `codex`, and `opencode`, Sopwith Camel patches only the static permission keys in the harness config file (`settings.json`, `config.toml`, `opencode.json`). For `agy`, `cursor`, and `copilot`, the wrapper shim in `~/.sopwith-camel/bin/` performs a direct `exec` to the real binary (passing the Autopilot flag unless `SOPWITH_SAFE=1`) without intercepting I/O or session state.
- **Separate shared memory (opt-in):** Enabling `memory-mcp` configures the official `@modelcontextprotocol/server-memory` server to share facts across harnesses via `~/.agents/memory.jsonl` on demand, leaving native session histories isolated per tool.
- **Reversible config-only backups:** Snapshots in `~/.sopwith-camel/backups/` cover only edited config files and shell profiles, never runtime session data.

