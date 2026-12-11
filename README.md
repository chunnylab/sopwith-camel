<p align="center">
  <img src="ui/icons/logo.jpg" alt="Sopwith Camel Mascot" width="120" />
</p>

# Sopwith Camel

Sopwith Camel is a unified control hub for AI coding agent CLIs. It installs, updates, configures, and uninstalls agents through their official commands, manages Autopilot and default permission modes with automatic config backups, syncs cross-harness MCP servers and workflow skills, configures your shell `PATH`, and audits configs for bloat or duplicate aliases.

Free and open source under MIT. Optional hosted Setup Sync (`Plus`) is available if you want encrypted cross-machine setup snapshots while supporting ongoing development.

> **Why "Sopwith Camel"?** Named after the 1916 British biplane and inspired by the classic comic-strip idea of a pet house serving as a flying-ace home base: a cozy home where all your coding agents live, stay updated, and launch on Autopilot.

## Core Concepts

![Without Sopwith Camel vs. With Sopwith Camel](docs/core-concepts-comic.jpg)

- **Autopilot by Default**: Configures agents to edit and run smoothly instead of stopping on every `"Allow edit? [y/N]"` prompt (Safe mode remains one click away).
- **Pre-Wired Skills & MCP**: Installs shared MCP servers and essential workflow skills (including `superpowers` and testing workflows) across all selected CLIs.
- **Auto-Update**: Keeps installed agent CLIs up to date on demand or on a schedule.
- **Config Backups & Restore**: Snapshots agent config files and shell profiles (`~/.sopwith-camel/backups/`) before writing, without touching your project code.

## Autopilot-First Direction

Sopwith Camel follows an **Autopilot-first** workflow:

- **Default to Autopilot (`yolo`)**: Both the Setup Wizard and the Manage Hub treat Autopilot as the primary default mode for installing and configuring agents.
- **Explicit opt-out to Safe**: `Ask First (Safe)` remains available as a secondary choice during setup, in the Manage Hub (`Return to default settings`), or per run with `SOPWITH_SAFE=1` on wrapper shims.
- **Reversible by design**: Every config file or shell profile change creates a snapshot in `~/.sopwith-camel/backups/` before writing, and operations are logged to `~/.sopwith-camel/logs/`.

## Supported Tier 1 Harnesses

- `claude` (Claude Code)
- `agy` (Antigravity CLI)
- `codex` (OpenAI Codex CLI)
- `opencode` (OpenCode)
- `cursor` (Cursor CLI / `agent`)
- `copilot` (GitHub Copilot CLI, often bundled by default with VS Code)

## Installation

### Quick Install (CLI & Interactive TUI)

Download the latest release binary with SHA256 verification (no Go required):

```bash
# Linux / macOS / WSL2
curl -fsSL https://raw.githubusercontent.com/chunnylab/sopwith-camel/main/scripts/install.sh | sh
sopwith-camel tui
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/chunnylab/sopwith-camel/main/scripts/install.ps1 | iex
sopwith-camel tui
```

> **Note on Desktop Installers (`.exe` / `.dmg`):** Standalone desktop installers are currently paused while we focus on the CLI/TUI experience and until proper OS code-signing (Apple Developer ID / Windows Authenticode) is in place.

### Build from Source (Prerequisites)

- **Git** (`git`)
- **Go 1.22+** (`go`)
- **Runtime tools for target CLIs** (`curl`, `bash` on Linux/macOS/WSL2, and `nodejs` / `npm` where required by an agent's official installer)

### Linux and WSL2

Install prerequisites by distribution:

```bash
# Ubuntu 24.04+ / WSL2 Ubuntu
sudo apt-get update && sudo apt-get install -y curl git golang-go

# Fedora
sudo dnf install -y curl git golang
```

Debian 12 and older distros package Go < 1.22 in `apt`; install Go 1.22+ from [go.dev/dl](https://go.dev/dl/) after installing `curl` and `git`.

Clone and build:

```bash
git clone https://github.com/chunnylab/sopwith-camel.git
cd sopwith-camel
go build -o sopwith-camel ./cmd/sopwith-camel
```

Optional: install the binary into `~/.local/bin` so `sopwith-camel` runs from any directory:

```bash
mkdir -p ~/.local/bin
cp sopwith-camel ~/.local/bin/sopwith-camel
```

### Windows (Native PowerShell)

Install [Git for Windows](https://git-scm.com/downloads/win), [Go 1.22+](https://go.dev/dl/), and [Node.js](https://nodejs.org/) (required for `npm`-based agents such as Codex CLI; ensure `%APPDATA%\npm` is in `PATH`).

Clone and build in PowerShell:

```powershell
git clone https://github.com/chunnylab/sopwith-camel.git
cd sopwith-camel
go build -o sopwith-camel.exe ./cmd/sopwith-camel
.\sopwith-camel.exe
```

On native Windows, `sopwith-camel.exe` executes installers with `cmd.exe /C` and skips Unix-only `curl | bash` methods. Use WSL2 if you need Linux shell installers.

## Quick Start

### Interactive Terminal Wizard (TUI)

Run the keyboard-driven wizard directly in your terminal (works over SSH, containers, WSL2, macOS, and Windows):

```bash
sopwith-camel tui
# Preview without modifying files:
sopwith-camel tui --dry-run
```

Controls: `Up`/`Down` (or `j`/`k`) to move, `Enter` to toggle checkboxes/radios or activate actions (select `Done / Next ->` at the bottom to advance), `b` or `Esc` to go back, `q` to quit.

### Web GUI

Launch the embedded Web GUI (automatically opens your browser and shows the Manage Hub if agents are already installed):

```bash
# Local workstation (auto-opens browser)
sopwith-camel

# Remote / VPN / container access (bind all interfaces without opening a local browser)
sopwith-camel --bind 0.0.0.0 --port 4242 --no-open
```

Open `http://127.0.0.1:4242` locally, or `http://<your-vpn-or-host-ip>:4242` when accessing remotely.

### Headless CLI

```bash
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

## Uninstall

### Smart TUI Uninstall (Recommended)

Run the interactive uninstaller to choose exactly what to remove (agent CLIs, shims/patches, Auto-Update schedule, `~/.sopwith-camel` data, or the `sopwith-camel` binary itself):

```bash
sopwith-camel tui --uninstall
# Preview without deleting anything:
sopwith-camel tui --uninstall --dry-run
```

### 1. Remove managed agents or shims (headless CLI)

Before removing `sopwith-camel`, you can unregister Sopwith Camel shims/configs (keeps the agent binaries) or uninstall the agents completely via `sopwith-camel tui` (**Modify Installed Agents**) or headless CLI:

```bash
# Remove Sopwith Camel shims/configs only
sopwith-camel unregister claude agy codex

# Or uninstall agent CLIs completely
sopwith-camel uninstall claude agy codex

# Disable scheduled Auto-Update if enabled
sopwith-camel autoupdate disable
```

### 2. Uninstall Sopwith Camel

```bash
# Linux / macOS / WSL2
rm -f ~/.local/bin/sopwith-camel
# Optional: remove local backups, logs, wrapper shims, and Setup Sync config
rm -rf ~/.sopwith-camel
```

```powershell
# Windows (PowerShell)
Remove-Item -Recurse -Force "$env:LOCALAPPDATA\sopwith-camel"
# Optional: remove local backups, logs, wrapper shims, and Setup Sync config
Remove-Item -Recurse -Force "$env:USERPROFILE\.sopwith-camel"
```

If you added `~/.local/bin` or `%LOCALAPPDATA%\sopwith-camel\bin` to your shell `PATH` manually, you can remove that line from your shell profile or Windows User PATH.

## Backups and Diagnostic Logs

- **Config snapshots**: Saved automatically in `~/.sopwith-camel/backups/` before any config or shell profile edit. Restore any snapshot from `Backups & health` in the Web GUI or with `./sopwith-camel rollback`.
- **Diagnostic and crash logs**: Recorded in `~/.sopwith-camel/logs/events.jsonl` (including command durations, errors, and recovered HTTP panics). View recent entries or download `sopwith-camel-logs.json` from the `Backups & health` drawer.

## Architecture

Core logic lives under `internal/` (`registry`, `backup`, `configpatch`, `configaudit`, `diaglog`, `installer`, `syncer`, `doctor`, `scanner`, `server`) with zero third-party Go dependencies. The static frontend in `ui/` is embedded into the single binary via `go:embed`.

## Session and Isolation Model

Sopwith Camel manages installation, permission configuration, MCP/skill syncing, and config hygiene without interfering with agent runtime sessions:

- **Native session ownership:** Each harness (`claude`, `agy`, `codex`, `opencode`, `cursor`, `copilot`) stores and manages its own conversation history, auth state, and runtime sessions in its native user directory. Sopwith Camel never reads, migrates, or deletes session transcripts.
- **Zero runtime proxying:** For `claude`, `codex`, and `opencode`, Sopwith Camel patches only the static permission keys in the harness config file (`settings.json`, `config.toml`, `opencode.json`). For `agy`, `cursor`, and `copilot`, the wrapper shim in `~/.sopwith-camel/bin/` performs a direct `exec` to the real binary (passing the Autopilot flag unless `SOPWITH_SAFE=1`) without intercepting I/O or session state.
- **Separate shared memory (opt-in):** Enabling `memory-mcp` configures the official `@modelcontextprotocol/server-memory` server to share facts across harnesses via `~/.agents/memory.jsonl` on demand, leaving native session histories isolated per tool.
- **Reversible config-only backups:** Snapshots in `~/.sopwith-camel/backups/` cover only edited config files and shell profiles, never runtime session data.

## Auto-Update and Setup Sync

Both features are CLI-first and ship in the same binary.

### Auto-Update

Updates every installed agent through its official update command, then records before and after versions in `~/.sopwith-camel/autoupdate.json`. One failing agent never blocks the others.

```bash
./sopwith-camel autoupdate run --dry-run   # preview
./sopwith-camel autoupdate run             # update now
./sopwith-camel autoupdate enable          # daily at 04:00 (cron on Linux/macOS, Task Scheduler on Windows)
./sopwith-camel autoupdate enable --hours 6
./sopwith-camel autoupdate status
./sopwith-camel autoupdate disable
```

### Setup Sync

Setup Sync carries your agent list, permission modes, MCP add-ons, and skills to a new machine. It never uploads project files, chat history, or credentials, and it does not need Git.

```bash
# Machine A
./sopwith-camel setup login <license-key>
./sopwith-camel setup push

# Machine B (fresh PC, WSL2, or server)
./sopwith-camel setup login <license-key>
./sopwith-camel setup pull --dry-run
./sopwith-camel setup pull
```

- **Zero-knowledge**: the snapshot is encrypted on your machine with AES-256-GCM, using a key derived from your passphrase with PBKDF2-SHA256 (600,000 iterations). The server stores ciphertext only. If you lose the passphrase, the snapshot cannot be recovered.
- **No silent overwrites**: if another machine pushed since your last sync, `setup push` stops and asks you to `setup pull` first (or use `--force`).
- **Passphrase input**: set `SOPWITH_PASSPHRASE` for scripts, otherwise you are prompted.

### Hosted service and self-hosting

By default `setup login` talks to `https://sopwith.chunnylab.com/sync` (see [sync-worker](sync-worker/README.md) for the Cloudflare Worker that powers it, including the Stripe setup). You can also run the same API from the Go binary:

```bash
./sopwith-camel setup license --data ./setup-sync-data --days 365 --note "customer@example.com"
./sopwith-camel setup serve --data ./setup-sync-data --port 4343
./sopwith-camel setup login --server http://<server>:4343 <license-key>
```

Put the server behind HTTPS (for example Caddy or a Cloudflare Tunnel) before exposing it to the internet.

## Roadmap

See [ROADMAP.md](ROADMAP.md) for the release plan covering the Web GUI (`v0.1.0`), the Interactive CLI/TUI installer (`v0.2.x`), the compiled PC desktop app (`v0.3.x`), and the optional $3/year Supporter plan.
