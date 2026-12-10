# Sopwith Camel Roadmap

Sopwith Camel is built in stages: start with a reliable Web GUI installer, add a keyboard-driven terminal TUI, ship standalone compiled desktop binaries for PC, and introduce an optional Plus plan for Auto-Update scheduling and Setup Sync.

## v0.1.x - Web GUI Edition (Current)

- Embedded single-binary Go server and Web UI (`v0.1.0 · Web`)
- Autopilot-first Setup Wizard and Manage Hub for `claude`, `agy`, `codex`, `opencode`, `cursor`, and `copilot`
- Headless CLI commands (`list`, `scan`, `doctor`, `install`, `update`, `unregister`, `uninstall`, `sync`, `audit`, `rollback`, `version`)
- Automatic config snapshots in `~/.sopwith-camel/backups/` and diagnostic logs in `~/.sopwith-camel/logs/events.jsonl`
- Verified on Linux (Ubuntu, Fedora, Debian with Go 1.22+), WSL2, and native Windows
- **Shipped (CLI)**: `autoupdate` (on-demand and scheduled) and `setup` (Setup Sync client and self-hostable server with encrypted snapshots and license keys)
- **Still needed before selling**: hosted server with HTTPS, payment webhook that issues license keys, Web GUI screens for both features, vendor security advisory feed for patch alerts

## v0.2.x - Interactive CLI / TUI Installer

- Full-screen terminal wizard (`sopwith-camel tui`) built for SSH, containers, and keyboard-only workflows
- Arrow-key navigation, `Space` multi-select checkboxes for agents and packs, and `Enter` Next/Back steps
- Live step-by-step progress output and doctor summary directly in the terminal

## v0.3.x - Compiled Native Desktop App (PC First)

- Prebuilt binary releases on GitHub Releases for Windows (`.exe`), macOS, and Linux (no Go toolchain required to install)
- Standalone desktop wrapper (native window and system tray hub) so PC users can double-click and manage agents without opening a browser tab

## v1.0+ - Plus Plan ($0.42/mo billed $5/year, or $3/quarter)

The core installer, Autopilot configuration, local backups, Manage Hub, and Customer Portal remain free. The optional Plus plan (7-day free trial, cancel anytime) focuses on **Auto-Update + Setup Sync** for multi-machine users:

- **Auto-Update and security patch alerts**: Background checks for new CLI versions and urgent security fixes with one-click or scheduled upgrades
- **Setup Sync (cloud setup backup)**: Sync installed agents, MCP servers, workflow skills, and Autopilot settings across PC, laptop, WSL2, and remote Linux boxes using client-side encrypted JSON snapshots (zero-knowledge storage; no project Git repository required)
- **AI-assisted config doctor**: Automated diagnostics for broken PATH entries, conflicting shell aliases, and vendor config migrations
- **Priority registry updates**: Fast-tracked installer and flag updates when agent vendors change upstream install scripts or CLI options
