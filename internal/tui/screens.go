package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/autoupdate"
	"github.com/sopwith-camel/sopwith-camel/internal/configaudit"
	"github.com/sopwith-camel/sopwith-camel/internal/setupsync"
)

func (w *Wizard) goTo(s Screen) {
	w.screen = s
	switch s {
	case ScreenHome:
		w.menu = w.buildHomeMenu()
	case ScreenAgents:
		w.menu = w.buildAgentsMenu()
	case ScreenMode:
		w.menu = w.buildModeMenu()
	case ScreenAddons:
		w.menu = w.buildAddonsMenu()
	case ScreenModifyAct:
		w.menu = w.buildModifyActMenu()
	case ScreenConfirm:
		w.menu = w.buildConfirmMenu()
	case ScreenAudit:
		w.menu = w.buildAuditMenu()
	case ScreenRollback:
		w.menu = w.buildRollbackMenu()
	case ScreenAuto:
		w.menu = w.buildAutoMenu()
	case ScreenSync:
		w.menu = w.buildSyncMenu()
	case ScreenUninstall:
		w.menu = w.buildUninstallMenu()
	}
	w.menu.start()
}

func (w *Wizard) buildHomeMenu() *menu {
	installed, yoloCount := 0, 0
	for _, h := range w.report.Harnesses {
		if h.Installed {
			installed++
			if h.YoloActive {
				yoloCount++
			}
		}
	}
	m := newMenu(
		"Main Menu",
		fmt.Sprintf("  Platform:  %s/%s   Workspace: %s", w.report.OS, w.report.Arch, w.scan.Workspace),
		fmt.Sprintf("  Agents:    %d/%d installed (%d Autopilot)   PATH shim: %v", installed, len(w.report.Harnesses), yoloCount, w.report.LocalBinInPath),
	)
	m.action("install", "Install / Configure Agents", "Install AI coding agents, set Autopilot/Safe, add MCP & skills")
	m.action("clean-install", "Clean Install (Reset & Reinstall)", "Reset shims, force-reinstall agents, and apply fresh config")
	m.action("add", "Add MCP Servers & Skills", "Sync role packs, MCP servers, or skills to installed agents")
	m.action("modify", "Modify Installed Agents", "Update, switch Autopilot/Safe mode, unregister, or uninstall")
	m.action("audit", "Audit & Fix Configs", "Check for duplicate aliases, broken symlinks, or invalid JSON/TOML")
	m.action("rollback", "Rollback Backup", "Restore a previous config snapshot from ~/.sopwith-camel/backups")
	m.action("autoupdate", "Auto-Update", "Update installed agents now or manage scheduled updates")
	m.action("sync", "Setup Sync (Cloud)", "Sign in, push, or pull encrypted setup snapshots")
	m.action("uninstall", "Smart Uninstall (Agents / App)", "Remove agent CLIs, shims, schedules, or sopwith-camel itself")
	m.action("quit", "Quit", "Exit without making changes")
	return m
}

func (w *Wizard) buildAgentsMenu() *menu {
	title := "Choose AI Coding Agents"
	intro := "Press Enter on an agent to toggle [x], then select Done / Next at the bottom."
	if w.flow == flowModify {
		title = "Modify: Choose Agents"
	} else if w.flow == flowAdd {
		title = "Add MCP & Skills: Choose Target Agents"
	} else if w.flow == flowCleanInstall {
		title = "Clean Install: Choose Agents"
	}
	m := newMenu(title, intro)

	selected := toSet(w.agents)
	useDefault := len(selected) == 0
	anyInstalled := len(w.installedID) > 0

	statusByID := make(map[string]string, len(w.report.Harnesses))
	for _, h := range w.report.Harnesses {
		if !h.Installed {
			statusByID[h.ID] = "not installed"
		} else if h.YoloActive {
			statusByID[h.ID] = "installed · Autopilot"
		} else {
			statusByID[h.ID] = "installed · Safe"
		}
	}

	for _, h := range w.deps.Catalog.List() {
		on := selected[h.ID]
		if useDefault {
			if (w.flow == flowInstall || w.flow == flowCleanInstall) && !anyInstalled {
				on = h.ID == "claude" || h.ID == "codex" || h.ID == "opencode"
			} else {
				on = w.installedID[h.ID]
			}
		}
		m.check("agent", h.ID, h.Name, statusByID[h.ID], on)
	}
	m.action("next", "Done / Next ->", "Continue with selected agents")
	m.action("back", "<- Back", "Return to main menu")
	return m
}

func (w *Wizard) buildModeMenu() *menu {
	m := newMenu(
		"Permission Mode",
		"Press Enter to choose a mode, then select Done / Next at the bottom.",
	)
	m.radio("mode", "yolo", "Autopilot (Recommended)", "Agents edit files and run commands without prompting.", w.autopilot)
	m.radio("mode", "safe", "Ask First (Safe)", "Agents pause and ask permission before edits or commands.", !w.autopilot)
	m.action("next", "Done / Next ->", "Choose MCP servers & workflow skills")
	m.action("back", "<- Back", "Return to agent selection")
	return m
}

func (w *Wizard) buildAddonsMenu() *menu {
	intro := "Press Enter to toggle packs, MCP servers, or individual skills. Leave empty for agents only."
	if w.flow == flowAdd {
		intro = "Press Enter to toggle packs, MCP servers, or individual skills to sync."
	}
	m := newMenu("MCP Servers & Workflow Skills", intro)

	packSet := toSet(w.packs)
	mcpSet := toSet(w.mcps)
	skillSet := toSet(w.skills)

	if w.deps.Addons != nil {
		packs := w.deps.Addons.ListPacks()
		if len(packs) > 0 {
			m.header("Role Packs (bundle MCP + Skills)")
			for _, p := range packs {
				m.check("pack", p.ID, p.Name, p.Description, packSet[p.ID])
			}
		}
		addons := w.deps.Addons.ListAddons()
		if len(addons) > 0 {
			m.header("Individual MCP Servers")
			for _, a := range addons {
				m.check("mcp", a.ID, a.Name, a.Description, mcpSet[a.ID])
			}
		}
		skills := w.deps.Addons.ListSkills()
		if len(skills) > 0 {
			m.header("Individual Workflow Skills")
			for _, s := range skills {
				m.check("skill", s.ID, s.Name, s.Description, skillSet[s.ID])
			}
		}
	}

	m.action("next", "Done / Next ->", "Review summary before applying")
	m.action("back", "<- Back", "Go back")
	return m
}

func (w *Wizard) buildModifyActMenu() *menu {
	m := newMenu(
		"Modify Installed Agents",
		"  Selected: "+strings.Join(w.agents, ", "),
	)
	m.action("mod-update", "Update Agents", "Upgrade selected agents to their latest version")
	m.action("mod-yolo", "Switch to Autopilot (yolo)", "Patch selected agents to run without prompts")
	m.action("mod-safe", "Switch to Ask First (safe)", "Patch selected agents to ask permission first")
	m.action("mod-unregister", "Unregister", "Remove Sopwith Camel shims/configs (keeps agent binary)")
	m.action("mod-uninstall", "Uninstall", "Uninstall agent CLI and remove its Sopwith Camel config")
	m.action("back", "<- Back", "Change selected agents")
	return m
}

func (w *Wizard) buildConfirmMenu() *menu {
	m := newMenu("Confirm Changes")

	if w.rollbackID != "" {
		m.info("Action:   Restore config backup")
		m.info("Snapshot: " + w.rollbackID)
		if w.deps.DryRun {
			m.info("Note:     Dry-run mode (no files modified)")
		}
		m.action("exec-rollback", "Restore Snapshot Now", "Overwrite current config with this backup")
		m.action("back", "<- Back", "Choose another snapshot")
		return m
	}

	switch w.flow {
	case flowInstall, flowCleanInstall:
		if w.flow == flowCleanInstall {
			m.info("Action: Clean Install (reset shims + force-reinstall + fresh config)")
		}
		m.info("Agents: " + strings.Join(w.agents, ", "))
		modeLabel := "Autopilot (yolo)"
		if !w.autopilot {
			modeLabel = "Ask First (safe)"
		}
		m.info("Mode:   " + modeLabel)
		m.info("Packs:  " + listOrNone(w.packs))
		m.info("MCPs:   " + listOrNone(w.mcps))
		m.info("Skills: " + listOrNone(w.skills))
		if w.deps.DryRun {
			m.info("Action: Dry-run preview (no files modified)")
		}
		if w.flow == flowCleanInstall {
			m.action("exec-clean-install", "Clean Install & Reconfigure Now", "Reset shims, force reinstall agents, and sync fresh config")
		} else {
			m.action("exec-install", "Install & Configure Now", "Run installer, PATH shim, and MCP/skill sync")
		}
	case flowUninstall:
		m.info("Action:       Smart Uninstall")
		m.info("Reset shims:  " + yesNo(w.uOpts["shims"]))
		m.info("Stop auto-up: " + yesNo(w.uOpts["autoupdate"]))
		m.info("Delete data:  " + yesNo(w.uOpts["data"]) + " (~/.sopwith-camel)")
		m.info("Remove CLI:   " + yesNo(w.uOpts["self"]) + " (sopwith-camel binary)")
		m.info("Agent CLIs:   " + listOrNone(w.uAgents))
		if w.deps.DryRun {
			m.info("Note:         Dry-run preview (nothing deleted)")
		}
		m.action("exec-uninstall", "Confirm & Uninstall Now", "Remove the selected items")
	case flowAdd:
		m.info("Agents: " + strings.Join(w.agents, ", "))
		m.info("Packs:  " + listOrNone(w.packs))
		m.info("MCPs:   " + listOrNone(w.mcps))
		m.info("Skills: " + listOrNone(w.skills))
		if w.deps.DryRun {
			m.info("Action: Dry-run preview (no files modified)")
		}
		m.action("exec-sync", "Sync MCPs & Skills Now", "Write MCP configs and link skills, then audit")
	case flowModify:
		m.info("Action: " + w.destructive)
		m.info("Agents: " + strings.Join(w.agents, ", "))
		if w.deps.DryRun {
			m.info("Note:   Dry-run preview (no files modified)")
		}
		m.action("exec-modify", "Confirm & Run", "Apply this change to the selected agents")
	}

	m.action("back", "<- Back", "Edit selection")
	m.action("quit", "Quit", "Exit without making changes")
	return m
}

func (w *Wizard) buildAuditMenu() *menu {
	m := newMenu("Config Integrity Audit")
	if w.deps.Audit == nil {
		m.info("Audit engine unavailable.")
		m.action("back", "<- Back", "Return to main menu")
		return m
	}
	rep := w.deps.Audit.Run(configaudit.Options{Fix: false})
	m.info(fmt.Sprintf("Checked %d config/skill target(s) · %d finding(s)", rep.CheckedFiles, len(rep.Findings)))
	limit := len(rep.Findings)
	if limit > 8 {
		limit = 8
	}
	for _, f := range rep.Findings[:limit] {
		m.info(fmt.Sprintf("[%s] %s (%s): %s", f.Severity, f.HarnessID, f.Kind, f.Detail))
	}
	if len(rep.Findings) > limit {
		m.info(fmt.Sprintf("... and %d more finding(s)", len(rep.Findings)-limit))
	}
	if len(rep.Findings) > 0 {
		m.action("audit-fix", "Fix All Issues Now", "Repair findings automatically (snapshots saved)")
	}
	m.action("back", "<- Back", "Return to main menu")
	return m
}

func (w *Wizard) buildRollbackMenu() *menu {
	m := newMenu("Rollback Config Backup", "Select a snapshot and press Enter to preview/restore.")
	if w.deps.Backups == nil {
		m.info("Backup store unavailable.")
		m.action("back", "<- Back", "Return to main menu")
		return m
	}
	snaps, err := w.deps.Backups.List()
	if err != nil {
		m.info("Error listing backups: " + err.Error())
		m.action("back", "<- Back", "Return to main menu")
		return m
	}
	if len(snaps) == 0 {
		m.info("No backup snapshots found yet.")
		m.action("back", "<- Back", "Return to main menu")
		return m
	}
	limit := len(snaps)
	if limit > 10 {
		limit = 10
	}
	for _, s := range snaps[:limit] {
		desc := fmt.Sprintf("%s  %s", s.CreatedAt.Local().Format("2006-01-02 15:04"), s.TargetPath)
		m.action("snap:"+s.ID, s.ID, desc)
	}
	m.action("back", "<- Back", "Return to main menu")
	return m
}

func (w *Wizard) buildAutoMenu() *menu {
	sched := autoupdate.NewScheduler()
	enabled := sched.Enabled(context.Background())
	lastLine := "Last run: never"
	if st, err := autoupdate.LoadState(w.deps.HomeDir); err == nil && len(st.History) > 0 {
		last := st.History[len(st.History)-1]
		lastLine = fmt.Sprintf("Last run: %s (%d agent(s), %d failed)",
			last.At.Local().Format(time.RFC822), len(last.Entries), last.Failed())
	}
	m := newMenu(
		"Auto-Update (Free & Local)",
		fmt.Sprintf("  Scheduled (24h): %v", enabled),
		"  "+lastLine,
	)
	m.action("auto-run", "Run Update Now", "Check and update all installed agents now")
	if enabled {
		m.action("auto-disable", "Disable Scheduled Auto-Update", "Remove the background update schedule")
	} else {
		m.action("auto-enable", "Enable Scheduled Auto-Update (24h)", "Update installed agents automatically every 24 hours")
	}
	m.action("back", "<- Back", "Return to main menu")
	return m
}

func (w *Wizard) buildSyncMenu() *menu {
	m := newMenu("Setup Sync (Encrypted Cloud Snapshot)")
	cfg, err := setupsync.LoadConfig(w.deps.HomeDir)
	if err != nil {
		m.info("Status: Not signed in")
	} else {
		m.info("Server: " + cfg.Server)
		m.info(fmt.Sprintf("Last synced revision: %d", cfg.LastRevision))
	}
	m.action("sync-login", "Sign In with License Key", "Save your Sopwith Camel Plus key on this machine")
	if err == nil {
		m.action("sync-status", "Check License Status", "Verify key validity and server revision")
		m.action("sync-push", "Push Encrypted Snapshot", "Encrypt and upload your current setup")
		m.action("sync-pull", "Pull & Restore Snapshot", "Download, decrypt, and restore setup on this machine")
	}
	m.action("back", "<- Back", "Return to main menu")
	return m
}

func (w *Wizard) buildUninstallMenu() *menu {
	m := newMenu(
		"Smart Uninstall",
		"Press Enter to select what to remove, then choose Review & Uninstall at the bottom.",
	)
	defaults := w.uOpts == nil
	hasOpt := func(id string, def bool) bool {
		if defaults {
			return def
		}
		return w.uOpts[id]
	}

	m.header("Sopwith Camel Components")
	m.check("uopt", "shims", "Reset shims & permission patches", "Restore Safe configs & clear ~/.sopwith-camel/bin", hasOpt("shims", true))
	m.check("uopt", "autoupdate", "Disable scheduled Auto-Update", "Remove cron / Task Scheduler background job", hasOpt("autoupdate", true))
	m.check("uopt", "data", "Delete ~/.sopwith-camel data", "Remove backups, logs, and Setup Sync config", hasOpt("data", false))
	m.check("uopt", "self", "Remove sopwith-camel binary", "Uninstall sopwith-camel CLI from this machine", hasOpt("self", true))

	selectedAgents := toSet(w.uAgents)
	var installed []string
	for _, h := range w.deps.Catalog.List() {
		if w.installedID[h.ID] {
			installed = append(installed, h.ID)
		}
	}
	if len(installed) > 0 {
		m.header("Installed AI Agent CLIs (optional)")
		for _, h := range w.deps.Catalog.List() {
			if w.installedID[h.ID] {
				m.check("uagent", h.ID, h.Name, "Uninstall "+h.Binary+" CLI", selectedAgents[h.ID])
			}
		}
	} else {
		m.info("No installed AI agent CLIs detected on this machine.")
	}

	m.action("next", "Review & Uninstall ->", "Preview everything before removing")
	m.action("back", "<- Back", "Return to main menu")
	return m
}

func yesNo(v bool) string {
	if v {
		return "Yes"
	}
	return "No"
}

func toSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		out[it] = true
	}
	return out
}

func listOrNone(items []string) string {
	if len(items) == 0 {
		return "None"
	}
	return strings.Join(items, ", ")
}
