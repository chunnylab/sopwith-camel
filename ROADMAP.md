# Sopwith Camel Roadmap

Sopwith Camel is built in stages as an open-source (MIT) project: start with a reliable Web GUI installer, add a keyboard-driven terminal TUI, ship standalone compiled desktop binaries for PC, and offer an optional Plus supporter tier for hosted Setup Sync.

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

## Optional Plus Supporter Tier ($5/year or $3/3 months)

All local features (installer, Autopilot configuration, local backups, Manage Hub, and local Auto-Update) remain free and open source. Optional Plus (7-day trial, cancel anytime) funds sync hosting and ongoing development:

- **Setup Sync (hosted setup backup)**: Sync installed agents, MCP servers, workflow skills, and Autopilot settings across PC, laptop, WSL2, and remote Linux boxes using client-side encrypted JSON snapshots (zero-knowledge storage; no project Git repository required)
- **Customer Portal**: Manage keys, rotate sync keys, and cancel or update billing without losing access before the current period ends
