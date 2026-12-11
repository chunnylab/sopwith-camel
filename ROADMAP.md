# Sopwith Camel Roadmap

**Ultimate Goal: Easiest Installer & Safe.**
Set up every AI coding agent CLI in one step with Autopilot-first defaults, automatic config backups before every write, and zero friction across Linux, macOS, WSL2, and Windows.

![Sopwith Camel Sketchy Roadmap](docs/roadmap.svg)

## Stage 1: Core Engine & Web Hub (Done)

- Single-binary Go server and embedded Web Hub
- Autopilot-first (`yolo`) configuration and Safe opt-out for `claude`, `agy`, `codex`, `opencode`, `cursor`, and `copilot`
- Automatic config snapshots in `~/.sopwith-camel/backups/` and diagnostic logs in `~/.sopwith-camel/logs/events.jsonl`
- Verified on Linux (Ubuntu, Debian, Fedora), WSL2, and native Windows

## Stage 2: CLI-First & Interactive TUI (In Progress)

- Interactive terminal wizard (`sopwith-camel tui`) with arrow keys, `Space` multi-select, and live Doctor summary
- Headless CLI (`list`, `scan`, `doctor`, `install`, `update`, `uninstall`, `sync`, `audit`, `rollback`, `autoupdate`)
- One-line SHA256-verified installers (`scripts/install.sh` for Linux/macOS/WSL2, `scripts/install.ps1` for Windows)
- **Next**: Smart CLI preflight (auto-detect/guide missing `npm`, `brew`, or WSL2) and Homebrew Tap (`brew install chunnylab/tap/sopwith-camel`)

## Stage 3: Hosted Setup Sync (Done, Paid Plan)

- Zero-knowledge encrypted setup snapshots (`PBKDF2-SHA256` + `AES-256-GCM`) via `sopwith-camel setup push` / `pull`
- Customer Portal and Stripe Live billing at `sopwith.chunnylab.com` (7-day trial, cancel anytime)

## Stage 4: Signed Desktop Installers (Upcoming)

- Native WebView2 (`SopwithCamel-Setup-amd64.exe`) and macOS WKWebView (`.dmg` / `.pkg`) prototypes exist in `v0.3.x`, but public distribution is paused until Windows Authenticode and Apple Developer ID ($99/yr) code signing are set up to avoid OS SmartScreen/Gatekeeper warnings.
