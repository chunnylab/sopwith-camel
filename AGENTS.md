# Sopwith Camel Project Rules

- **Autopilot-first**: Sopwith Camel defaults to Autopilot (`yolo`) mode across CLI installs, the Setup Wizard, and the Manage Hub. Keep `Autopilot` as the primary/default install choice; `Ask First (Safe)` is the secondary opt-out.
- **Reversible config edits**: Always snapshot modified config files in `~/.sopwith-camel/backups/` before writing, and log operations/errors to `~/.sopwith-camel/logs/`.
