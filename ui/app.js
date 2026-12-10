// Update this URL when your Google Form is ready.
const FEEDBACK_FORM_URL = "https://docs.google.com/forms/";

const TOTAL_STEPS = 7;

const STEP_LABELS = {
  1: "Welcome",
  2: "Your work",
  3: "Quick checks",
  4: "Code quality",
  5: "Your crew",
  6: "Mode & extras",
  7: "Finish",
};

const ROLES = [
  {
    id: "frontend-pack",
    name: "Frontend & UI",
    desc: "Web apps, components, styling, and browser testing.",
    harnesses: ["claude", "agy"],
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="14" rx="2"/><path d="M8 20h8M12 18v2"/></svg>`,
  },
  {
    id: "backend-pack",
    name: "Backend & APIs",
    desc: "Services, databases, CLIs, and server-side software.",
    harnesses: ["claude", "codex"],
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><circle cx="7" cy="7" r="1"/><circle cx="7" cy="17" r="1"/></svg>`,
  },
  {
    id: "cloud-devops-pack",
    name: "Cloud & DevOps",
    desc: "AWS, Terraform, Kubernetes, and cloud infrastructure.",
    harnesses: ["claude", "agy"],
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>`,
  },
  {
    id: "fullstack-pack",
    name: "Fullstack Software",
    desc: "Shipping features end-to-end across UI, API, and tests.",
    harnesses: ["claude", "agy", "codex"],
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>`,
  },
  {
    id: "custom",
    name: "Custom (Choose your own)",
    desc: "Skip role presets and pick your own agents, MCP plugins, and skills manually.",
    harnesses: [],
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>`,
  },
];

const FOLLOWUP_QUESTIONS = [
  {
    id: "shared_memory",
    title: "Share local memory across your AI agents?",
    desc: "Installs the official @modelcontextprotocol/server-memory MCP pointing all agents to ~/.agents/memory.jsonl (on-demand, zero token overhead on normal turns).",
    info: "Stores project facts and decisions in a single local JSONL file so Claude, Codex, and Antigravity can recall context across tools. Great if you switch between agents. You can unregister or remove it anytime later from the Manage Hub.",
    addons: ["memory-mcp"],
    skills: [],
  },
  {
    id: "builds_web",
    title: "Do you also build websites or UI?",
    desc: "Adds UX/UI design craft skills and Playwright browser testing MCP.",
    info: "Equips your agents with Playwright browser automation and frontend layout/accessibility guidelines. Best for web, React, or UI work. Safe to skip or unregister later anytime.",
    addons: ["playwright-mcp"],
    skills: ["frontend-craft"],
  },
  {
    id: "uses_cloud",
    title: "Do you work with AWS or cloud infrastructure?",
    desc: "Adds AWS Core MCP, AWS Docs, Terraform MCP, and cloud safety guardrails.",
    info: "Provides live AWS/Terraform documentation lookup and infra-safety guardrails before running destructive cloud commands. Ideal for DevOps or cloud engineers. Can be toggled off or removed later.",
    addons: ["aws-mcp", "aws-docs", "terraform-mcp"],
    skills: ["cloud-infra-safety"],
  },
  {
    id: "uses_github",
    title: "Do you work with GitHub pull requests and issues?",
    desc: "Adds GitHub MCP so agents can inspect issues, PRs, and branches directly.",
    info: "Lets coding agents read GitHub issues, PR reviews, and repo metadata without manual copy-paste. Useful for team workflows. Can be removed or unregistered later.",
    addons: ["github-mcp"],
    skills: [],
  },
  {
    id: "wants_live_docs",
    title: "Do you want up-to-date framework and library docs?",
    desc: "Adds Context7 Live Docs MCP so agents read current docs instead of guessing.",
    info: "Fetches current API docs for libraries (Next.js, Go, Tailwind, etc.) on demand to reduce hallucinated APIs. Helpful for fast-moving frameworks. Optional and removable anytime.",
    addons: ["context7-mcp"],
    skills: [],
  },
];

const RIGOR_LEVELS = [
  {
    id: "fast",
    name: "Move Fast",
    desc: "Keep it light. Install your agents and MCP tools with minimal workflow rules.",
    skills: [],
    tags: ["Lightweight"],
  },
  {
    id: "balanced",
    name: "Balanced Pro",
    desc: "Solid code with verification checks and clean, direct writing.",
    skills: ["testing-discipline", "clean-writing-style"],
    tags: ["Verification", "Chunny Style"],
  },
  {
    id: "strict",
    name: "Full Engineering Rigor",
    desc: "Plan and brainstorm before coding, strict TDD, root-cause debugging, and clean prose.",
    skills: ["brainstorming-workflow", "superpowers-tdd", "clean-writing-style"],
    tags: ["Brainstorm", "Superpowers TDD", "Chunny Style"],
  },
];

const state = {
  step: 1,
  data: null,
  roleId: "fullstack-pack",
  followups: {
    shared_memory: true,
    builds_web: true,
    uses_cloud: false,
    uses_github: true,
    wants_live_docs: true,
  },
  followupsSeeded: false,
  rigorId: "balanced",
  profileApplied: false,
  selected: new Set(["claude", "agy"]),
  selectedPacks: new Set(),
  selectedAddons: new Set(["memory-mcp"]),
  selectedSkills: new Set(),
  extrasQuery: "",
  consentChecked: false,
  harnessesOnly: false,
  extrasExpanded: false,
  closed: false,
  busy: false,
  hubInitialized: false,
  bootLoading: true,
  bootError: "",
  openInfoTips: new Set(),
  lastFocusedEl: null,
  fromHub: false,
  hubLog: "",
  hubActiveAction: null,
  hubPendingAction: null,
  pendingRestoreId: null,
};

const els = {
  windowHeader: document.getElementById("window-header"),
  progressWrap: document.getElementById("progress-wrap"),
  stepIndicator: document.getElementById("step-indicator"),
  progressTrack: document.getElementById("progress-track"),
  progressFill: document.getElementById("progress-fill"),
  stepBoot: document.getElementById("step-boot"),
  bootLoading: document.getElementById("boot-loading"),
  bootError: document.getElementById("boot-error"),
  bootErrorMsg: document.getElementById("boot-error-msg"),
  btnBootRetry: document.getElementById("btn-boot-retry"),
  stepViews: {
    1: document.getElementById("step-1"),
    2: document.getElementById("step-2"),
    3: document.getElementById("step-3"),
    4: document.getElementById("step-4"),
    5: document.getElementById("step-5"),
    6: document.getElementById("step-6"),
    7: document.getElementById("step-7"),
  },
  stepClosed: document.getElementById("step-closed"),
  stepHub: document.getElementById("step-hub"),
  hubStats: document.getElementById("hub-stats"),
  hubInstalledList: document.getElementById("hub-installed-list"),
  hubAvailableSection: document.getElementById("hub-available-section"),
  hubAvailableList: document.getElementById("hub-available-list"),
  hubLog: document.getElementById("hub-log"),
  hubBtnAudit: document.getElementById("hub-btn-audit"),
  hubBtnExtras: document.getElementById("hub-btn-extras"),
  hubBtnUpdateAll: document.getElementById("hub-btn-update-all"),
  roleGrid: document.getElementById("role-grid"),
  followupList: document.getElementById("followup-list"),
  rigorGrid: document.getElementById("rigor-grid"),
  step5Subtitle: document.getElementById("step5-subtitle"),
  tileGrid: document.getElementById("tile-grid"),
  smartStrip: document.getElementById("smart-strip"),
  smartStripTitle: document.getElementById("smart-strip-title"),
  smartChips: document.getElementById("smart-chips"),
  selectedSummary: document.getElementById("selected-summary"),
  harnessesOnlyCheck: document.getElementById("harnesses-only-check"),
  addonsSection: document.getElementById("addons-section"),
  btnToggleExtras: document.getElementById("btn-toggle-extras"),
  extrasSummaryLine: document.getElementById("extras-summary-line"),
  extrasCatalogBody: document.getElementById("extras-catalog-body"),
  extrasSearch: document.getElementById("extras-search"),
  extrasList: document.getElementById("extras-list"),
  consentCheck: document.getElementById("consent-check"),
  consentText: document.getElementById("consent-text"),
  noticeRoot: document.getElementById("notice-root"),
  noticePath: document.getElementById("notice-path"),
  step7Title: document.getElementById("step7-title"),
  step7Subtitle: document.getElementById("step7-subtitle"),
  installQueue: document.getElementById("install-queue"),
  syncSummary: document.getElementById("sync-summary"),
  syncList: document.getElementById("sync-list"),
  auditSummary: document.getElementById("audit-summary"),
  auditList: document.getElementById("audit-list"),
  nextSteps: document.getElementById("next-steps"),
  launchList: document.getElementById("launch-list"),
  feedbackCard: document.getElementById("feedback-card"),
  feedbackLink: document.getElementById("feedback-link"),
  footerCount: document.getElementById("footer-count"),
  footerActions: document.getElementById("footer-actions"),
  btnDrawer: document.getElementById("btn-drawer"),
  btnCloseDrawer: document.getElementById("btn-close-drawer"),
  drawerBackdrop: document.getElementById("drawer-backdrop"),
  drawerMeta: document.getElementById("drawer-meta"),
  backupList: document.getElementById("backup-list"),
  logsDirHint: document.getElementById("logs-dir-hint"),
  diagLogList: document.getElementById("diag-log-list"),
};

els.feedbackLink.href = FEEDBACK_FORM_URL;

function esc(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function getMode() {
  const checked = document.querySelector('input[name="mode"]:checked');
  return checked ? checked.value : "yolo";
}

function logoPath(id) {
  return `/icons/${encodeURIComponent(id)}.svg`;
}

function seedFollowupsFromRoleAndScan() {
  const recIDs = new Set(((state.data && state.data.scan && state.data.scan.recommendations) || []).map((r) => r.id));
  state.followups.shared_memory = true;
  state.followups.builds_web =
    state.roleId === "frontend-pack" || state.roleId === "fullstack-pack" || recIDs.has("frontend-pack");
  state.followups.uses_cloud =
    state.roleId === "cloud-devops-pack" || recIDs.has("aws-mcp") || recIDs.has("terraform-mcp");
  state.followups.uses_github = recIDs.has("github-mcp") || state.roleId === "backend-pack" || state.roleId === "fullstack-pack";
  state.followups.wants_live_docs = true;
  state.followupsSeeded = true;
}

function applyProfileSelection() {
  const role = ROLES.find((r) => r.id === state.roleId) || ROLES[0];
  const rigor = RIGOR_LEVELS.find((r) => r.id === state.rigorId) || RIGOR_LEVELS[1];

  if (role.id === "custom") {
    if (state.selected.size === 0) {
      state.selected = new Set(["claude"]);
    }
    state.selectedPacks = new Set();
  } else {
    state.selected = new Set(role.harnesses);
    state.selectedPacks = new Set([role.id]);
  }
  state.selectedAddons = new Set();
  state.selectedSkills = new Set(rigor.skills);

  FOLLOWUP_QUESTIONS.forEach((q) => {
    if (state.followups[q.id]) {
      q.addons.forEach((a) => state.selectedAddons.add(a));
      q.skills.forEach((s) => state.selectedSkills.add(s));
    }
  });

  state.profileApplied = true;
}

function goToStep(step) {
  if (state.busy) return;
  if (step === 3 && !state.followupsSeeded) {
    seedFollowupsFromRoleAndScan();
  }
  if (step === 5 && !state.profileApplied) {
    applyProfileSelection();
  }
  if (step === 6 && state.selected.size === 0) return;
  state.step = step;
  renderAll();
}

function toggleItem(kind, id) {
  const bucket =
    kind === "pack"
      ? state.selectedPacks
      : kind === "skill"
      ? state.selectedSkills
      : state.selectedAddons;
  if (bucket.has(id)) bucket.delete(id);
  else bucket.add(id);
  renderAll();
}

async function fetchState() {
  state.bootLoading = !state.data;
  state.bootError = "";
  if (!state.data) renderAll();
  try {
    const res = await fetch("/api/state");
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    state.data = await res.json();
    const versionEl = document.getElementById("brand-version");
    if (versionEl && state.data.version) {
      versionEl.textContent = `v${state.data.version} · Web`;
    }
    state.bootLoading = false;
    state.bootError = "";

    if (!state.hubInitialized && state.data.doctor && Array.isArray(state.data.doctor.harnesses)) {
      state.hubInitialized = true;
      const installedIDs = state.data.doctor.harnesses.filter((h) => h.installed).map((h) => h.id);
      if (installedIDs.length > 0) {
        state.selected = new Set(installedIDs);
        state.profileApplied = true;
        state.step = "hub";
      }
    }

    if (!state.profileApplied && state.data.scan && state.data.scan.recommendations) {
      const recPacks = state.data.scan.recommendations.filter((r) => r.kind === "pack");
      if (recPacks.length > 0 && ROLES.some((r) => r.id === recPacks[0].id)) {
        state.roleId = recPacks[0].id;
      }
    }
    renderAll();
    fetchProState();
  } catch (err) {
    state.bootLoading = false;
    state.bootError = err.message || "Connection failed";
    renderAll();
  }
}

function renderAll() {
  const isBoot = !state.data;
  const isHub = !isBoot && !state.closed && state.step === "hub";
  const isWelcome = !isBoot && !state.closed && state.step === 1;
  els.windowHeader.classList.toggle("hidden", isBoot || isWelcome);
  els.progressWrap.classList.toggle("hidden", isBoot || isWelcome || isHub || state.closed);
  els.progressFill.style.width = state.closed || isHub ? "100%" : `${(state.step / TOTAL_STEPS) * 100}%`;
  if (!isBoot && !isHub && !state.closed) {
    const label = STEP_LABELS[state.step] || "";
    els.stepIndicator.textContent = `Step ${state.step} of ${TOTAL_STEPS}${label ? ` · ${label}` : ""}`;
    els.progressTrack.setAttribute("aria-valuenow", String(state.step));
  }

  els.stepBoot.classList.toggle("hidden", !isBoot);
  if (isBoot) {
    els.bootLoading.classList.toggle("hidden", Boolean(state.bootError));
    els.bootError.classList.toggle("hidden", !state.bootError);
    if (state.bootError) {
      els.bootErrorMsg.textContent = `Could not connect to Sopwith Camel: ${state.bootError}`;
    }
  }

  for (let n = 1; n <= TOTAL_STEPS; n++) {
    els.stepViews[n].classList.toggle("hidden", isBoot || state.closed || isHub || n !== state.step);
  }
  els.stepHub.classList.toggle("hidden", !isHub);
  els.stepClosed.classList.toggle("hidden", isBoot || !state.closed);

  if (state.closed) {
    els.footerCount.textContent = "All set";
    els.footerActions.innerHTML = "";
    return;
  }

  if (isBoot) {
    els.footerCount.textContent = state.bootError ? "Connection error" : "Connecting...";
    els.footerActions.innerHTML = "";
    return;
  }

  if (isHub) {
    renderHub();
    renderFooter();
    renderDrawer();
    return;
  }

  renderStep2Role();
  renderStep3Followups();
  renderStep4Rigor();
  renderStep5Crew();
  renderStep6Mode();
  renderFooter();
  renderDrawer();
}

function hubBtnContent(active, label, busyLabel) {
  if (!active) return esc(label);
  return `<span class="btn-spinner" aria-hidden="true"></span><span>${esc(busyLabel)}</span>`;
}

function isHubActionBusy(id, action) {
  return Boolean(state.hubActiveAction && state.hubActiveAction.id === id && state.hubActiveAction.action === action);
}

function renderHub() {
  const { harnesses = [], doctor = {}, installed = {} } = state.data;
  const docByID = new Map((doctor.harnesses || []).map((d) => [d.id, d]));
  const installedHarnesses = harnesses.filter((h) => (docByID.get(h.id) || {}).installed);
  const availableHarnesses = harnesses.filter((h) => !(docByID.get(h.id) || {}).installed);

  const addonCount = Object.keys((installed && installed.addons) || {}).length;
  const skillCount = Object.keys((installed && installed.skills) || {}).length;

  els.hubStats.innerHTML = `
    <div class="hub-stat">Installed agents<strong>${installedHarnesses.length} / ${harnesses.length}</strong></div>
    <div class="hub-stat">Synced MCP servers<strong>${addonCount}</strong></div>
    <div class="hub-stat">Synced skills<strong>${skillCount}</strong></div>
    <div class="hub-stat">Shim PATH<strong>${doctor.localBinInPath ? "Active" : "Shell profile"}</strong></div>
  `;

  const updateAllBusy = isHubActionBusy("all", "update-all");
  const auditBusy = isHubActionBusy("all", "audit");
  els.hubBtnUpdateAll.disabled = state.busy || installedHarnesses.length === 0;
  els.hubBtnUpdateAll.classList.toggle("is-loading", updateAllBusy);
  els.hubBtnUpdateAll.setAttribute("aria-busy", updateAllBusy ? "true" : "false");
  els.hubBtnUpdateAll.innerHTML = hubBtnContent(updateAllBusy, "Update all", "Updating...");

  els.hubBtnAudit.disabled = state.busy;
  els.hubBtnAudit.classList.toggle("is-loading", auditBusy);
  els.hubBtnAudit.setAttribute("aria-busy", auditBusy ? "true" : "false");
  els.hubBtnAudit.innerHTML = hubBtnContent(auditBusy, "Run Config Audit", "Auditing...");

  els.hubBtnExtras.disabled = state.busy || installedHarnesses.length === 0;

  if (installedHarnesses.length === 0) {
    els.hubInstalledList.innerHTML = `<div class="loading-box">No agents installed yet. Click "Run fresh setup wizard" below to get started.</div>`;
  } else {
    els.hubInstalledList.innerHTML = installedHarnesses
      .map((h) => {
        const d = docByID.get(h.id) || {};
        const nextMode = d.yoloActive ? "safe" : "yolo";
        const modeLabel = d.yoloActive ? "Autopilot" : "Default settings";
        const switchLabel = d.yoloActive ? "Return to default settings" : "Enable Autopilot";
        const hasUpdate = Array.isArray(h.update) && h.update.length > 0;
        const hasUninstall = Array.isArray(h.uninstall) && h.uninstall.length > 0;
        const pending = state.hubPendingAction && state.hubPendingAction.id === h.id ? state.hubPendingAction : null;
        const updateBusy = isHubActionBusy(h.id, "update");
        const modeBusy = isHubActionBusy(h.id, "mode");
        const unregBusy = isHubActionBusy(h.id, "unregister");
        const uninstBusy = isHubActionBusy(h.id, "uninstall");

        let actionsHtml = "";
        if (pending && pending.type === "yolo") {
          actionsHtml = `
            <span class="hub-confirm-label">Enable Autopilot?</span>
            <button type="button" class="btn btn-primary btn-sm" data-hub-confirm="yolo" data-id="${esc(h.id)}" ${state.busy ? "disabled" : ""}>Confirm Autopilot</button>
            <button type="button" class="btn btn-secondary btn-sm" data-hub-cancel ${state.busy ? "disabled" : ""}>Cancel</button>
          `;
        } else if (pending && pending.type === "unregister") {
          actionsHtml = `
            <span class="hub-confirm-label">Remove Sopwith Camel shims?</span>
            <button type="button" class="btn btn-primary btn-sm" data-hub-confirm="unregister" data-id="${esc(h.id)}" ${state.busy ? "disabled" : ""}>Confirm Unregister</button>
            <button type="button" class="btn btn-secondary btn-sm" data-hub-cancel ${state.busy ? "disabled" : ""}>Cancel</button>
          `;
        } else if (pending && pending.type === "uninstall") {
          actionsHtml = `
            <span class="hub-confirm-label">Uninstall CLI binary?</span>
            <button type="button" class="btn btn-secondary btn-sm btn-danger-ghost" data-hub-confirm="uninstall" data-id="${esc(h.id)}" ${state.busy ? "disabled" : ""}>Confirm Uninstall</button>
            <button type="button" class="btn btn-secondary btn-sm" data-hub-cancel ${state.busy ? "disabled" : ""}>Cancel</button>
          `;
        } else {
          actionsHtml = `
            <button type="button" class="btn btn-secondary btn-sm ${updateBusy ? "is-loading" : ""}" data-hub-update="${esc(h.id)}" ${state.busy || !hasUpdate ? "disabled" : ""} ${updateBusy ? 'aria-busy="true"' : ""}>${hubBtnContent(updateBusy, "Update", "Updating...")}</button>
            <button type="button" class="btn btn-secondary btn-sm ${modeBusy ? "is-loading" : ""}" data-hub-mode="${esc(h.id)}" data-next-mode="${esc(nextMode)}" ${state.busy ? "disabled" : ""} ${modeBusy ? 'aria-busy="true"' : ""}>${hubBtnContent(modeBusy, switchLabel, "Applying...")}</button>
            <button type="button" class="btn btn-secondary btn-sm ${unregBusy ? "is-loading" : ""}" data-hub-unregister="${esc(h.id)}" ${state.busy ? "disabled" : ""} ${unregBusy ? 'aria-busy="true"' : ""} title="Remove Sopwith Camel shim/config only (keeps CLI installed)">${hubBtnContent(unregBusy, "Unregister", "Removing...")}</button>
            <button type="button" class="btn btn-secondary btn-sm btn-danger-ghost ${uninstBusy ? "is-loading" : ""}" data-hub-uninstall="${esc(h.id)}" ${state.busy || !hasUninstall ? "disabled" : ""} ${uninstBusy ? 'aria-busy="true"' : ""} title="Revert Sopwith Camel config and uninstall CLI binary">${hubBtnContent(uninstBusy, "Uninstall CLI", "Uninstalling...")}</button>
          `;
        }

        return `
          <div class="hub-row">
            <div class="hub-row-left">
              <div class="queue-logo logo-${esc(h.id)}"><img src="${logoPath(h.id)}" alt="" /></div>
              <div class="hub-row-meta">
                <div class="hub-row-title">
                  <span>${esc(h.name)}</span>
                  <span class="hub-badge ${d.yoloActive ? "is-yolo" : ""}">${esc(modeLabel)}</span>
                </div>
                <div class="hub-row-sub">${esc(d.version || h.binary)} · ${esc(d.yoloDetail || "")}</div>
              </div>
            </div>
            <div class="hub-row-actions">${actionsHtml}</div>
          </div>
        `;
      })
      .join("");
  }

  if (availableHarnesses.length > 0) {
    els.hubAvailableSection.classList.remove("hidden");
    els.hubAvailableList.innerHTML = availableHarnesses
      .map((h) => {
        const isInstalling = isHubActionBusy(h.id, "install");
        const pendingInstall = state.hubPendingAction && state.hubPendingAction.id === h.id && state.hubPendingAction.type === "install";
        let actionsHtml = "";
        if (pendingInstall && !isInstalling) {
          actionsHtml = `
            <span class="hub-confirm-label">Mode:</span>
            <button type="button" class="btn btn-primary btn-sm" data-hub-install-mode="yolo" data-id="${esc(h.id)}" ${state.busy ? "disabled" : ""}>Autopilot (Default)</button>
            <button type="button" class="btn btn-secondary btn-sm" data-hub-install-mode="safe" data-id="${esc(h.id)}" ${state.busy ? "disabled" : ""}>Ask First (Safe)</button>
            <button type="button" class="btn btn-secondary btn-sm" data-hub-cancel ${state.busy ? "disabled" : ""}>Cancel</button>
          `;
        } else {
          actionsHtml = `<button type="button" class="btn btn-primary btn-sm ${isInstalling ? "is-loading" : ""}" data-hub-install="${esc(h.id)}" ${state.busy ? "disabled" : ""} ${isInstalling ? 'aria-busy="true"' : ""}>${hubBtnContent(isInstalling, "Install", "Installing...")}</button>`;
        }
        return `
        <div class="hub-row">
          <div class="hub-row-left">
            <div class="queue-logo logo-${esc(h.id)}"><img src="${logoPath(h.id)}" alt="" /></div>
            <div class="hub-row-meta">
              <div class="hub-row-title"><span>${esc(h.name)}</span></div>
              <div class="hub-row-sub">${esc(h.description)}</div>
            </div>
          </div>
          <div class="hub-row-actions">${actionsHtml}</div>
        </div>
      `;
      })
      .join("");
  } else {
    els.hubAvailableSection.classList.add("hidden");
  }

  if (state.hubLog) {
    els.hubLog.classList.remove("hidden");
    els.hubLog.textContent = state.hubLog;
  } else {
    els.hubLog.classList.add("hidden");
  }

  els.hubInstalledList.querySelectorAll("[data-hub-update]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.hubPendingAction = null;
      runHubEndpoint("/api/update", { harnesses: [btn.dataset.hubUpdate] }, `Updating ${btn.dataset.hubUpdate}...`, { id: btn.dataset.hubUpdate, action: "update" });
    });
  });
  els.hubInstalledList.querySelectorAll("[data-hub-mode]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.hubMode;
      const next = btn.dataset.nextMode;
      if (next === "yolo") {
        state.hubPendingAction = { type: "yolo", id };
        renderHub();
        return;
      }
      state.hubPendingAction = null;
      runHubEndpoint(
        "/api/install",
        { harnesses: [id], mode: next, dryRun: false },
        `Switching ${id} to ${next}...`,
        { id, action: "mode" }
      );
    });
  });
  els.hubInstalledList.querySelectorAll("[data-hub-unregister]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.hubPendingAction = { type: "unregister", id: btn.dataset.hubUnregister };
      renderHub();
    });
  });
  els.hubInstalledList.querySelectorAll("[data-hub-uninstall]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.hubPendingAction = { type: "uninstall", id: btn.dataset.hubUninstall };
      renderHub();
    });
  });
  els.hubAvailableList.querySelectorAll("[data-hub-install]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.hubPendingAction = { type: "install", id: btn.dataset.hubInstall };
      renderHub();
    });
  });

  document.querySelectorAll("[data-hub-cancel]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.hubPendingAction = null;
      renderHub();
    });
  });
  els.hubInstalledList.querySelectorAll("[data-hub-confirm]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.id;
      const kind = btn.dataset.hubConfirm;
      state.hubPendingAction = null;
      if (kind === "yolo") {
        runHubEndpoint("/api/install", { harnesses: [id], mode: "yolo", dryRun: false }, `Enabling Autopilot for ${id}...`, { id, action: "mode" });
      } else if (kind === "unregister") {
        runHubEndpoint("/api/unregister", { harnesses: [id], dryRun: false }, `Unregistering ${id} from Sopwith Camel...`, { id, action: "unregister" });
      } else if (kind === "uninstall") {
        runHubEndpoint("/api/uninstall", { harnesses: [id], dryRun: false }, `Uninstalling ${id} CLI...`, { id, action: "uninstall" });
      }
    });
  });
  els.hubAvailableList.querySelectorAll("[data-hub-install-mode]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.id;
      const mode = btn.dataset.hubInstallMode;
      state.hubPendingAction = null;
      runHubEndpoint("/api/install", { harnesses: [id], mode, dryRun: false }, `Installing ${id} (${mode})...`, { id, action: "install" });
    });
  });
}

async function runHubEndpoint(url, body, pendingMsg, opts = {}) {
  state.busy = true;
  state.hubActiveAction = opts.id && opts.action ? { id: opts.id, action: opts.action } : null;
  state.hubLog = pendingMsg;
  renderAll();
  try {
    const res = await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    const payload = await res.json();
    if (!res.ok) throw new Error(payload.error || `HTTP ${res.status}`);

    const lines = [];
    for (const r of payload.results || []) {
      const statusText = r.status === "up_to_date" ? "already up to date" : r.status;
      const detail =
        r.error ||
        (r.output ? r.output.replace(/\s+/g, " ").trim() : "") ||
        (r.configResult && r.configResult.summary) ||
        r.installCommand ||
        statusText;
      lines.push(`[${r.harnessId}] ${statusText}: ${detail}`);
    }
    if (payload.pathResult && payload.pathResult.summary) {
      lines.push(`[path] ${payload.pathResult.summary}`);
    }
    if (payload.audit) {
      lines.push(`[audit] Checked ${payload.audit.checkedFiles} target(s): ${(payload.audit.findings || []).length} finding(s), ${payload.audit.fixedCount || 0} fixed.`);
    }
    state.hubLog = lines.join("\n") || "Done.";
  } catch (err) {
    state.hubLog = `Error: ${err.message}`;
  } finally {
    state.busy = false;
    state.hubActiveAction = null;
    await fetchState();
  }
}

function wireRadioGroup(container, selector, onSelect) {
  const items = Array.from(container.querySelectorAll(selector));
  items.forEach((btn, idx) => {
    btn.addEventListener("keydown", (e) => {
      let nextIdx = -1;
      if (e.key === "ArrowDown" || e.key === "ArrowRight") nextIdx = (idx + 1) % items.length;
      else if (e.key === "ArrowUp" || e.key === "ArrowLeft") nextIdx = (idx - 1 + items.length) % items.length;
      if (nextIdx >= 0) {
        e.preventDefault();
        const target = items[nextIdx];
        onSelect(target);
        const refreshed = container.querySelectorAll(selector)[nextIdx];
        if (refreshed) refreshed.focus();
      }
    });
  });
}

function renderStep2Role() {
  const recIDs = new Set((state.data.scan.recommendations || []).map((r) => r.id));

  els.roleGrid.innerHTML = ROLES.map((r) => {
    const picked = state.roleId === r.id;
    const matchBadge = recIDs.has(r.id) ? `<span class="match-tag">Matches your machine</span>` : "";
    return `
      <button type="button" role="radio" tabindex="${picked ? "0" : "-1"}" class="role-card ${picked ? "is-selected" : ""}" data-role="${esc(r.id)}" aria-checked="${picked}">
        <div class="role-icon" aria-hidden="true">${r.icon}</div>
        <div>
          <div class="role-top">
            <span class="role-name">${esc(r.name)}</span>
            ${matchBadge}
          </div>
          <p class="role-desc">${esc(r.desc)}</p>
        </div>
      </button>
    `;
  }).join("");

  const selectRole = (btn) => {
    state.roleId = btn.dataset.role;
    state.followupsSeeded = false;
    state.profileApplied = false;
    renderAll();
  };
  els.roleGrid.querySelectorAll("[data-role]").forEach((btn) => {
    btn.addEventListener("click", () => selectRole(btn));
  });
  wireRadioGroup(els.roleGrid, "[data-role]", selectRole);
}

function renderStep3Followups() {
  const installed = (state.data && state.data.installed) || {};
  const installedAddons = installed.addons || {};
  const installedSkills = installed.skills || {};

  els.followupList.innerHTML = FOLLOWUP_QUESTIONS.map((q) => {
    const isYes = Boolean(state.followups[q.id]);
    const isTipOpen = state.openInfoTips.has(q.id);
    const installedCount =
      q.addons.filter((id) => (installedAddons[id] || []).length > 0).length +
      q.skills.filter((id) => (installedSkills[id] || []).length > 0).length;
    const totalItems = q.addons.length + q.skills.length;
    const badge =
      installedCount > 0
        ? `<span class="installed-tag">${installedCount === totalItems ? "Already installed" : "Partially installed"}</span>`
        : "";
    return `
      <div class="followup-card ${isYes ? "is-yes" : ""}">
        <div>
          <div class="followup-title">
            <span>${esc(q.title)}</span>
            <button type="button" class="info-tip ${isTipOpen ? "is-open" : ""}" data-info-id="${esc(q.id)}" aria-label="More details about ${esc(q.title)}" aria-expanded="${isTipOpen}" aria-controls="info-note-${esc(q.id)}">?</button>
            ${badge}
          </div>
          <p class="followup-desc">${esc(q.desc)}</p>
          <p class="info-note ${isTipOpen ? "" : "hidden"}" id="info-note-${esc(q.id)}">${esc(q.info || q.desc)}</p>
        </div>
        <div class="yn-group" role="group" aria-label="${esc(q.title)}">
          <button type="button" class="yn-btn ${isYes ? "is-active" : ""}" data-q="${esc(q.id)}" data-val="yes">Yes</button>
          <button type="button" class="yn-btn ${!isYes ? "is-active" : ""}" data-q="${esc(q.id)}" data-val="no">No</button>
        </div>
      </div>
    `;
  }).join("");

  els.followupList.querySelectorAll("[data-info-id]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.infoId;
      if (state.openInfoTips.has(id)) state.openInfoTips.delete(id);
      else state.openInfoTips.add(id);
      renderStep3Followups();
    });
  });

  els.followupList.querySelectorAll(".yn-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.followups[btn.dataset.q] = btn.dataset.val === "yes";
      state.profileApplied = false;
      renderAll();
    });
  });
}

function renderStep4Rigor() {
  els.rigorGrid.innerHTML = RIGOR_LEVELS.map((lv) => {
    const picked = state.rigorId === lv.id;
    return `
      <button type="button" role="radio" tabindex="${picked ? "0" : "-1"}" class="rigor-card ${picked ? "is-selected" : ""}" data-rigor="${esc(lv.id)}" aria-checked="${picked}">
        <div class="rigor-title">${esc(lv.name)}</div>
        <p class="rigor-desc">${esc(lv.desc)}</p>
        <div class="rigor-tags">
          ${lv.tags.map((t) => `<span class="rigor-tag">${esc(t)}</span>`).join("")}
        </div>
      </button>
    `;
  }).join("");

  const selectRigor = (btn) => {
    state.rigorId = btn.dataset.rigor;
    state.profileApplied = false;
    renderAll();
  };
  els.rigorGrid.querySelectorAll("[data-rigor]").forEach((btn) => {
    btn.addEventListener("click", () => selectRigor(btn));
  });
  wireRadioGroup(els.rigorGrid, "[data-rigor]", selectRigor);
}

function renderStep5Crew() {
  const { harnesses, doctor, scan, packs, addons } = state.data;
  const statusMap = new Map(doctor.harnesses.map((h) => [h.id, h]));
  const role = ROLES.find((r) => r.id === state.roleId);
  const rigor = RIGOR_LEVELS.find((r) => r.id === state.rigorId);
  if (role && rigor) {
    els.step5Subtitle.textContent = `Recommended for ${role.name} · ${rigor.name}. Toggle any agent below to customize your crew.`;
  }

  els.tileGrid.innerHTML = harnesses
    .map((h) => {
      const st = statusMap.get(h.id) || {};
      const selected = state.selected.has(h.id);
      const hasNativeMethod = doctor.os !== "windows" || (h.install || []).some((m) => m.kind !== "shell");
      const statusText = st.installed
        ? st.yoloActive
          ? "Already installed · Autopilot"
          : "Already installed"
        : hasNativeMethod
          ? "Ready to install"
          : "WSL2 / Unix only";
      return `
        <button type="button" class="agent-tile ${selected ? "is-selected" : ""}" data-id="${esc(h.id)}" aria-pressed="${selected}">
          <div class="tile-top">
            <div class="logo-box logo-${esc(h.id)}">
              <img src="${logoPath(h.id)}" alt="${esc(h.name)} logo" />
            </div>
            <span class="check-circle" aria-hidden="true">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">
                <polyline points="20 6 9 17 4 12" />
              </svg>
            </span>
          </div>
          <div class="tile-name">${esc(h.name)}</div>
          <div class="tile-vendor">by ${esc(h.vendor)}</div>
          <div class="tile-status ${st.installed ? "is-installed" : ""}">
            <span class="status-dot ${st.installed ? "is-ok" : ""}"></span>
            <span>${esc(statusText)}</span>
          </div>
        </button>
      `;
    })
    .join("");

  els.tileGrid.querySelectorAll(".agent-tile").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.id;
      if (state.selected.has(id)) state.selected.delete(id);
      else state.selected.add(id);
      renderAll();
    });
  });

  const validPacks = new Set((packs || []).map((p) => p.id));
  const validAddons = new Set((addons || []).map((a) => a.id));
  const recs = (scan.recommendations || [])
    .filter((r) => (r.kind === "pack" ? validPacks.has(r.id) : validAddons.has(r.id)))
    .slice(0, 5);

  if (recs.length > 0) {
    els.smartStrip.classList.remove("hidden");
    els.smartStripTitle.textContent = "Detected tools on your machine. Click any MCP add-on to include it:";
    els.smartChips.innerHTML = recs
      .map((r) => {
        const picked = r.kind === "pack" ? state.selectedPacks.has(r.id) : state.selectedAddons.has(r.id);
        const installedAddons = (state.data.installed && state.data.installed.addons) || {};
        const alreadyInstalled = r.kind === "addon" && (installedAddons[r.id] || []).length > 0;
        const suffix = alreadyInstalled ? " · Already installed" : "";
        return `<button type="button" class="smart-chip ${picked ? "is-picked" : ""}" data-kind="${esc(r.kind)}" data-id="${esc(r.id)}" title="${esc(r.reason)}">${picked ? "✓ " : "+ "}${esc(r.title)}${suffix}</button>`;
      })
      .join("");
    els.smartChips.querySelectorAll(".smart-chip").forEach((btn) => {
      btn.addEventListener("click", () => toggleItem(btn.dataset.kind, btn.dataset.id));
    });
  } else {
    els.smartStrip.classList.add("hidden");
  }
}

function renderStep6Mode() {
  const { harnesses, doctor, packs, addons, skills, scan } = state.data;
  const statusMap = new Map(doctor.harnesses.map((h) => [h.id, h]));
  const chosen = harnesses.filter((h) => state.selected.has(h.id));
  const recIDs = new Set((scan.recommendations || []).map((r) => r.id));

  if (state.fromHub) {
    const installedHarnesses = harnesses.filter((h) => (statusMap.get(h.id) || {}).installed);
    els.selectedSummary.innerHTML =
      `<span class="summary-label">Target agents (${chosen.length}):</span>` +
      installedHarnesses
        .map((h) => {
          const active = state.selected.has(h.id);
          return `
        <button type="button" class="summary-chip summary-chip-toggle ${active ? "is-active" : ""}" data-hub-target="${esc(h.id)}" aria-pressed="${active}">
          <img src="${logoPath(h.id)}" alt="" />
          <span>${esc(h.name)}</span>
          <span class="chip-status ${active ? "is-ok" : ""}">${active ? "Included" : "Skipped"}</span>
        </button>
      `;
        })
        .join("");
    els.selectedSummary.querySelectorAll("[data-hub-target]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const id = btn.dataset.hubTarget;
        if (state.selected.has(id)) state.selected.delete(id);
        else state.selected.add(id);
        renderAll();
      });
    });
  } else {
    els.selectedSummary.innerHTML =
      `<span class="summary-label">Crew (${chosen.length}):</span>` +
      chosen
        .map((h) => {
          const st = statusMap.get(h.id) || {};
          const badge = st.installed
            ? `<span class="chip-status is-ok">Already installed</span>`
            : `<span class="chip-status">New install</span>`;
          return `
        <span class="summary-chip">
          <img src="${logoPath(h.id)}" alt="" />
          <span>${esc(h.name)}</span>
          ${badge}
        </span>
      `;
        })
        .join("");
  }

  els.harnessesOnlyCheck.checked = state.harnessesOnly;
  els.addonsSection.classList.toggle("hidden", state.harnessesOnly);
  if (!state.harnessesOnly) {
    const totalCount = (packs || []).length + (addons || []).length + (skills || []).length;
    const expanded = state.extrasExpanded || state.fromHub;
    els.extrasCatalogBody.classList.toggle("hidden", !expanded);
    els.btnToggleExtras.setAttribute("aria-expanded", expanded ? "true" : "false");
    els.btnToggleExtras.textContent = expanded ? "Hide catalog" : `Customize (${totalCount} items)`;
    els.extrasSummaryLine.textContent = `${state.selectedPacks.size} pack(s), ${state.selectedAddons.size} MCP(s), ${state.selectedSkills.size} skill(s) selected across your crew.`;
    if (expanded) {
      renderExtrasList(packs || [], addons || [], skills || [], recIDs);
    }
  }

  const mode = getMode();
  els.consentText.textContent =
    mode === "yolo"
      ? "I understand Autopilot mode lets agents run commands and edit files without prompting. Existing configs are backed up automatically."
      : "I understand Sopwith Camel will install the selected agents and back up any modified config files automatically.";
  els.consentCheck.checked = state.consentChecked;

  const hasClaude = chosen.some((h) => h.id === "claude");
  const hasShim = chosen.some((h) => h.yolo && h.yolo.strategy === "wrapper_shim");
  els.noticeRoot.classList.toggle("hidden", !(doctor.isRoot && hasClaude));
  els.noticePath.classList.toggle("hidden", !(!doctor.localBinInPath && hasShim));
}

function renderExtrasList(packs, addons, skills, recIDs) {
  const installed = (state.data && state.data.installed) || {};
  const installedAddons = installed.addons || {};
  const installedSkills = installed.skills || {};

  const q = state.extrasQuery.trim().toLowerCase();
  const matchesQuery = (item) => {
    if (!q) return true;
    return (
      item.name.toLowerCase().includes(q) ||
      item.id.toLowerCase().includes(q) ||
      (item.description || "").toLowerCase().includes(q)
    );
  };

  const groups = [
    { title: "Role Packs", kind: "pack", items: packs.filter(matchesQuery), pickedSet: state.selectedPacks },
    { title: "MCP Plugins", kind: "addon", items: addons.filter(matchesQuery), pickedSet: state.selectedAddons },
    { title: "Workflow Skills", kind: "skill", items: skills.filter(matchesQuery), pickedSet: state.selectedSkills },
  ].filter((g) => g.items.length > 0);

  if (groups.length === 0) {
    els.extrasList.innerHTML = `<div class="extra-empty">No packs, MCP plugins, or skills match "${esc(state.extrasQuery)}".</div>`;
    return;
  }

  els.extrasList.innerHTML = groups
    .map(
      (g) => `
    <div class="extra-group">
      <div class="extra-group-title">${esc(g.title)} (${g.items.length})</div>
      ${g.items
        .map((item) => {
          const checked = g.pickedSet.has(item.id) ? "checked" : "";
          const installedOn =
            g.kind === "addon"
              ? installedAddons[item.id] || []
              : g.kind === "skill"
              ? installedSkills[item.id] || []
              : [];
          const packAllInstalled =
            g.kind === "pack" &&
            ((item.addons || []).length > 0 || (item.skills || []).length > 0) &&
            (item.addons || []).every((id) => (installedAddons[id] || []).length > 0) &&
            (item.skills || []).every((id) => (installedSkills[id] || []).length > 0);
          const installedBadge =
            installedOn.length > 0
              ? `<span class="installed-tag">Already installed (${esc(installedOn.join(", "))})</span>`
              : packAllInstalled
              ? `<span class="installed-tag">Already installed</span>`
              : "";
          const matchBadge = recIDs.has(item.id)
            ? `<span class="match-tag">Matched</span>`
            : item.id === "memory-mcp"
            ? `<span class="match-tag">Official MCP</span>`
            : "";
          return `
            <label class="extra-row">
              <input type="checkbox" data-kind="${esc(g.kind)}" data-id="${esc(item.id)}" ${checked} />
              <div class="extra-body">
                <div class="extra-top">
                  <span class="extra-name">${esc(item.name)}</span>
                  ${installedBadge}
                  ${matchBadge}
                </div>
                <p class="extra-desc">${esc(item.description)}</p>
              </div>
            </label>
          `;
        })
        .join("")}
    </div>
  `
    )
    .join("");

  els.extrasList.querySelectorAll('input[type="checkbox"]').forEach((box) => {
    box.addEventListener("change", () => toggleItem(box.dataset.kind, box.dataset.id));
  });
}

function renderFooter() {
  const count = state.selected.size;
  const extras = state.selectedPacks.size + state.selectedAddons.size + state.selectedSkills.size;

  if (state.step === "hub") {
    els.footerCount.textContent = "Modify mode";
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-secondary" id="act-hub-wizard" ${state.busy ? "disabled" : ""}>Run fresh setup wizard</button>
    `;
    document.getElementById("act-hub-wizard").addEventListener("click", () => {
      state.fromHub = false;
      goToStep(1);
    });
    return;
  }

  if (state.step === 1) {
    els.footerCount.textContent = "";
    els.footerActions.innerHTML = `<button type="button" class="btn btn-primary" id="act-start">Get started</button>`;
    document.getElementById("act-start").addEventListener("click", () => goToStep(2));
    return;
  }

  if (state.step === 2) {
    const role = ROLES.find((r) => r.id === state.roleId);
    els.footerCount.textContent = role ? role.name : "";
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-secondary" id="act-back-2">Back</button>
      <button type="button" class="btn btn-primary" id="act-next-2">Next</button>
    `;
    document.getElementById("act-back-2").addEventListener("click", () => goToStep(1));
    document.getElementById("act-next-2").addEventListener("click", () => goToStep(3));
    return;
  }

  if (state.step === 3) {
    const yesCount = Object.values(state.followups).filter(Boolean).length;
    els.footerCount.textContent = `${yesCount} enabled`;
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-secondary" id="act-back-3">Back</button>
      <button type="button" class="btn btn-primary" id="act-next-3">Next</button>
    `;
    document.getElementById("act-back-3").addEventListener("click", () => goToStep(2));
    document.getElementById("act-next-3").addEventListener("click", () => goToStep(4));
    return;
  }

  if (state.step === 4) {
    const rigor = RIGOR_LEVELS.find((r) => r.id === state.rigorId);
    els.footerCount.textContent = rigor ? rigor.name : "";
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-secondary" id="act-back-4">Back</button>
      <button type="button" class="btn btn-primary" id="act-next-4">Next</button>
    `;
    document.getElementById("act-back-4").addEventListener("click", () => goToStep(3));
    document.getElementById("act-next-4").addEventListener("click", () => {
      applyProfileSelection();
      goToStep(5);
    });
    return;
  }

  if (state.step === 5) {
    els.footerCount.textContent = extras > 0 ? `${count} agents · ${extras} extras` : `${count} selected`;
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-secondary" id="act-back-5">Back</button>
      <button type="button" class="btn btn-primary" id="act-next-5" ${count === 0 ? "disabled" : ""}>Next</button>
    `;
    document.getElementById("act-back-5").addEventListener("click", () => goToStep(4));
    document.getElementById("act-next-5").addEventListener("click", () => goToStep(6));
    return;
  }

  if (state.step === 6) {
    const statusMap = new Map(((state.data && state.data.doctor && state.data.doctor.harnesses) || []).map((h) => [h.id, h]));
    const alreadyCount = Array.from(state.selected).filter((id) => (statusMap.get(id) || {}).installed).length;
    const newCount = count - alreadyCount;
    const agentSummary =
      alreadyCount > 0 && newCount > 0
        ? `${alreadyCount} already installed · ${newCount} new`
        : alreadyCount === count && count > 0
        ? `${alreadyCount} already installed`
        : `${count} new`;
    els.footerCount.textContent = state.harnessesOnly
      ? `${agentSummary} · harnesses only`
      : `${agentSummary} · ${extras} synced extras`;
    const label = state.fromHub
      ? "Save changes"
      : count === 1
      ? "Install 1 Agent"
      : `Install ${count} Agents`;
    const backLabel = state.fromHub ? "Back to Hub" : "Back";
    const installDisabled = count === 0 || !state.consentChecked;
    const hintHtml =
      count > 0 && !state.consentChecked
        ? `<span class="install-hint">Check consent above to install</span>`
        : "";
    els.footerActions.innerHTML = `
      ${hintHtml}
      <button type="button" class="btn btn-secondary" id="act-back-6">${backLabel}</button>
      <button type="button" class="btn btn-secondary" id="act-preview" ${count === 0 ? "disabled" : ""}>Preview plan</button>
      <button type="button" class="btn btn-primary" id="act-install" ${installDisabled ? "disabled" : ""}>${esc(label)}</button>
    `;
    document.getElementById("act-back-6").addEventListener("click", () => {
      if (state.fromHub) {
        state.fromHub = false;
        goToStep("hub");
      } else {
        goToStep(5);
      }
    });
    document.getElementById("act-preview").addEventListener("click", () => runInstall(true));
    document.getElementById("act-install").addEventListener("click", () => runInstall(false));
    return;
  }

  els.footerCount.textContent = "";
  const doneLabel = state.fromHub ? "Back to Hub" : "Finish";
  els.footerActions.innerHTML = `
    <button type="button" class="btn btn-secondary" id="act-more" ${state.busy ? "disabled" : ""}>Back to review</button>
    <button type="button" class="btn btn-primary" id="act-done" ${state.busy ? "disabled" : ""}>${doneLabel}</button>
  `;
  document.getElementById("act-more").addEventListener("click", () => goToStep(6));
  document.getElementById("act-done").addEventListener("click", () => {
    if (state.fromHub) {
      state.fromHub = false;
      goToStep("hub");
    } else {
      finishWizard();
    }
  });
}

function finishWizard() {
  const hasInstalled = Boolean(
    state.data &&
      state.data.doctor &&
      Array.isArray(state.data.doctor.harnesses) &&
      state.data.doctor.harnesses.some((h) => h.installed)
  );
  if (hasInstalled) {
    state.fromHub = false;
    state.closed = false;
    state.step = "hub";
    renderAll();
    return;
  }
  state.closed = true;
  renderAll();
}

async function runInstall(dryRun) {
  const ids = Array.from(state.selected);
  if (ids.length === 0) return;

  state.busy = true;
  state.step = 7;
  renderAll();

  const harnessByID = new Map(state.data.harnesses.map((h) => [h.id, h]));
  els.step7Title.textContent = dryRun ? "Generating install preview..." : "Installing your crew...";
  els.step7Subtitle.textContent = dryRun
    ? "Checking what will be installed and synced without changing any files."
    : "Downloading missing binaries, saving backups, and syncing your add-ons and skills.";
  els.nextSteps.classList.add("hidden");
  els.syncSummary.classList.add("hidden");
  els.auditSummary.classList.add("hidden");
  els.feedbackCard.classList.add("hidden");

  els.installQueue.innerHTML = ids
    .map((id, idx) => {
      const h = harnessByID.get(id);
      const isFirst = idx === 0;
      return `
        <div class="queue-row" data-queue-id="${esc(id)}">
          <div class="queue-logo logo-${esc(id)}">
            <img src="${logoPath(id)}" alt="" />
          </div>
          <div class="queue-info">
            <div class="queue-name">${esc(h ? h.name : id)}</div>
            <div class="queue-detail">${isFirst ? (dryRun ? "Checking plan..." : "Starting...") : "Waiting in queue..."}</div>
          </div>
          <div class="queue-state ${isFirst ? "is-busy" : "is-wait"}">
            ${isFirst ? `<span class="spinner"></span>` : `<span>Queued</span>`}
          </div>
        </div>
      `;
    })
    .join("");

  const updateQueueRow = (ev) => {
    const row = els.installQueue.querySelector(`[data-queue-id="${CSS.escape(ev.harnessId)}"]`);
    if (!row) return;
    const detailEl = row.querySelector(".queue-detail");
    const stateEl = row.querySelector(".queue-state");
    if (detailEl && ev.message) detailEl.textContent = ev.message;
    if (!stateEl) return;
    if (ev.stage === "done") {
      stateEl.className = "queue-state is-ok";
      stateEl.innerHTML = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg><span>done</span>`;
    } else if (ev.stage === "error") {
      row.classList.add("is-error");
      stateEl.className = "queue-state is-err";
      stateEl.innerHTML = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><circle cx="12" cy="12" r="10"/><path d="M12 8v4M12 16h.01"/></svg><span>failed</span>`;
    } else {
      stateEl.className = "queue-state is-busy";
      stateEl.innerHTML = `<span class="spinner"></span>`;
    }
  };

  try {
    const res = await fetch("/api/install", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Accept: "text/event-stream",
      },
      body: JSON.stringify({
        harnesses: ids,
        mode: getMode(),
        dryRun,
        packs: state.harnessesOnly ? [] : Array.from(state.selectedPacks),
        addons: state.harnessesOnly ? [] : Array.from(state.selectedAddons),
        skills: state.harnessesOnly ? [] : Array.from(state.selectedSkills),
      }),
    });

    if (!res.ok) {
      const errJson = await res.json().catch(() => ({}));
      throw new Error(errJson.error || `HTTP ${res.status}`);
    }

    const ctype = res.headers.get("Content-Type") || "";
    let payload = null;
    if (ctype.includes("text/event-stream") && res.body) {
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buf = "";
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buf += decoder.decode(value, { stream: true });
        let sep;
        while ((sep = buf.indexOf("\n\n")) !== -1) {
          const rawEvent = buf.slice(0, sep);
          buf = buf.slice(sep + 2);
          let evName = "message";
          let evData = "";
          for (const line of rawEvent.split("\n")) {
            if (line.startsWith("event: ")) evName = line.slice(7).trim();
            else if (line.startsWith("data: ")) evData += line.slice(6);
          }
          if (!evData) continue;
          const parsed = JSON.parse(evData);
          if (evName === "progress") updateQueueRow(parsed);
          else if (evName === "phase" && parsed.message) els.step7Subtitle.textContent = parsed.message;
          else if (evName === "error") throw new Error(parsed.error || "Install failed");
          else if (evName === "complete") payload = parsed;
        }
      }
      if (!payload) throw new Error("Install stream ended unexpectedly");
    } else {
      payload = await res.json();
    }

    renderStep7Results(payload.results || [], payload.syncResults || [], payload.audit || null, payload.pathResult || null, dryRun, harnessByID);
    await fetchState();
  } catch (err) {
    els.step7Title.textContent = "Something went wrong";
    els.step7Subtitle.textContent = err.message;
  } finally {
    state.busy = false;
    renderFooter();
  }
}

function renderStep7Results(results, syncResults, audit, pathResult, dryRun, harnessByID) {
  const failedCount = results.filter((r) => r.status === "failed" || r.error).length;
  if (failedCount > 0) {
    els.step7Title.textContent = "Finished with attention needed";
    els.step7Subtitle.textContent = `${results.length - failedCount} of ${results.length} succeeded. Review the error below.`;
  } else if (dryRun) {
    els.step7Title.textContent = "Preview ready (no files changed)";
    els.step7Subtitle.textContent = "Everything looks good. Click Back to review, then Install when ready.";
  } else {
    els.step7Title.textContent = "Installation complete";
    els.step7Subtitle.textContent = "Your agents, MCP plugins, and shared memory skills are ready to use.";
  }

  const queueRows = results
    .map((r) => {
      const isErr = r.status === "failed" || Boolean(r.error);
      const detail = isErr
        ? r.error
        : [
            r.installCommand ? `Install: ${r.installCommand}` : "Binary already on machine",
            r.configResult ? r.configResult.summary : "",
          ]
            .filter(Boolean)
            .join(" · ");
      const icon = isErr
        ? `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><circle cx="12" cy="12" r="10"/><path d="M12 8v4M12 16h.01"/></svg>`
        : `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>`;

      return `
        <div class="queue-row ${isErr ? "is-error" : ""}">
          <div class="queue-logo logo-${esc(r.harnessId)}">
            <img src="${logoPath(r.harnessId)}" alt="" />
          </div>
          <div class="queue-info">
            <div class="queue-name">${esc(r.name || r.harnessId)}</div>
            <div class="queue-detail">${esc(detail)}</div>
          </div>
          <div class="queue-state ${isErr ? "is-err" : "is-ok"}">
            ${icon}
            <span>${esc(r.status.replaceAll("_", " "))}</span>
          </div>
        </div>
      `;
    });

  if (pathResult && pathResult.summary) {
    const pathBadge = dryRun ? "dry-run" : pathResult.changed ? "updated" : "configured";
    queueRows.push(`
      <div class="queue-row">
        <div class="queue-logo">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg>
        </div>
        <div class="queue-info">
          <div class="queue-name">Shell PATH (${esc(pathResult.shell || "shell")})</div>
          <div class="queue-detail">${esc(pathResult.summary)}</div>
        </div>
        <div class="queue-state is-ok">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>
          <span>${esc(pathBadge)}</span>
        </div>
      </div>
    `);
  }

  els.installQueue.innerHTML = queueRows.join("");

  if (syncResults.length > 0) {
    els.syncSummary.classList.remove("hidden");
    els.syncList.innerHTML = syncResults
      .map((s) => {
        const badge = s.error ? "error" : s.dryRun ? "dry-run" : s.changed ? "added / updated" : "up to date";
        return `
          <div class="sync-row">
            <span><strong>${esc(s.id)}</strong> <span class="opt-label">(${esc(s.kind)} -> ${esc(s.harnessId)})</span></span>
            <span class="opt-label">${esc(s.error || badge)}</span>
          </div>
        `;
      })
      .join("");
  } else {
    els.syncSummary.classList.add("hidden");
  }

  if (audit && audit.checkedFiles > 0) {
    els.auditSummary.classList.remove("hidden");
    const findings = audit.findings || [];
    if (findings.length === 0) {
      els.auditList.innerHTML = `
        <div class="sync-row">
          <span>Checked ${audit.checkedFiles} config &amp; skill targets</span>
          <span class="opt-label">Clean · no bloat or broken links</span>
        </div>
      `;
    } else {
      els.auditList.innerHTML = findings
        .map((f) => {
          const status = f.fixed ? (f.backupId ? `auto-fixed (backup ${f.backupId})` : "auto-fixed") : f.severity;
          return `
            <div class="sync-row">
              <span><strong>${esc(f.harnessId)}</strong> <span class="opt-label">${esc(f.detail)}</span></span>
              <span class="opt-label">${esc(status)}</span>
            </div>
          `;
        })
        .join("");
    }
  } else {
    els.auditSummary.classList.add("hidden");
  }

  const readyItems = results.filter((r) => !r.error && r.status !== "failed");
  if (!dryRun && readyItems.length > 0) {
    els.nextSteps.classList.remove("hidden");
    els.launchList.innerHTML = readyItems
      .map((r) => {
        const h = harnessByID.get(r.harnessId);
        const bin = h ? h.binary : r.harnessId;
        const hint = h ? h.authHint : "";
        return `
          <div class="launch-item">
            <div class="launch-cmd">
              <code>${esc(bin)}</code>
              <span class="launch-hint">${esc(hint)}</span>
            </div>
            <button type="button" class="btn btn-secondary btn-sm" data-copy="${esc(bin)}">Copy</button>
          </div>
        `;
      })
      .join("");

    els.launchList.querySelectorAll("[data-copy]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(btn.dataset.copy);
          btn.textContent = "Copied";
          setTimeout(() => (btn.textContent = "Copy"), 1500);
        } catch {
          btn.textContent = btn.dataset.copy;
        }
      });
    });
  } else {
    els.nextSteps.classList.add("hidden");
  }

  const hasFeedbackUrl = Boolean(FEEDBACK_FORM_URL && FEEDBACK_FORM_URL !== "https://docs.google.com/forms/");
  els.feedbackCard.classList.toggle("hidden", !hasFeedbackUrl);
}

function renderDrawer() {
  const { doctor, backups } = state.data;
  const installedCount = doctor.harnesses.filter((h) => h.installed).length;
  els.drawerMeta.innerHTML = `
    <div>Platform: <strong>${esc(doctor.os)}/${esc(doctor.arch)}</strong></div>
    <div>Installed Tier 1 agents: <strong>${installedCount} / ${doctor.harnesses.length}</strong></div>
    <div>Shim directory in PATH: <strong>${doctor.localBinInPath ? "Yes" : "Not yet"}</strong></div>
  `;

  if (!backups || backups.length === 0) {
    els.backupList.innerHTML = `<div class="drawer-hint">No snapshots saved yet.</div>`;
    return;
  }

  els.backupList.innerHTML = backups
    .slice(0, 10)
    .map((b) => {
      const isConfirming = state.pendingRestoreId === b.id;
      const actionHtml = isConfirming
        ? `<div class="backup-confirm">
             <button type="button" class="btn btn-primary btn-sm" data-restore-confirm="${esc(b.id)}">Confirm Restore</button>
             <button type="button" class="btn btn-secondary btn-sm" data-restore-cancel>Cancel</button>
           </div>`
        : `<button type="button" class="btn btn-secondary btn-sm" data-restore="${esc(b.id)}">Restore</button>`;
      return `
    <div class="backup-row">
      <div>
        <code>${esc(b.id)}</code>
        <div class="backup-path">${esc(b.targetPath)}</div>
      </div>
      ${actionHtml}
    </div>
  `;
    })
    .join("");

  els.backupList.querySelectorAll("[data-restore]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.pendingRestoreId = btn.dataset.restore;
      renderDrawer();
    });
  });

  els.backupList.querySelectorAll("[data-restore-cancel]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.pendingRestoreId = null;
      renderDrawer();
    });
  });

  els.backupList.querySelectorAll("[data-restore-confirm]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const snapshotId = btn.dataset.restoreConfirm;
      btn.disabled = true;
      btn.classList.add("is-loading");
      btn.innerHTML = `<span class="btn-spinner" aria-hidden="true"></span><span>Restoring...</span>`;
      try {
        const res = await fetch("/api/rollback", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ snapshotId }),
        });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        state.pendingRestoreId = null;
        await fetchState();
      } catch {
        btn.textContent = "Failed";
        btn.classList.remove("is-loading");
        btn.disabled = false;
      }
    });
  });
}

document.querySelectorAll('input[name="mode"]').forEach((radio) => {
  radio.addEventListener("change", () => {
    state.consentChecked = false;
    renderStep6Mode();
    renderFooter();
  });
});

els.btnToggleExtras.addEventListener("click", () => {
  state.extrasExpanded = !state.extrasExpanded;
  renderStep6Mode();
});

els.extrasSearch.addEventListener("input", (e) => {
  state.extrasQuery = e.target.value;
  if (state.data) {
    const recIDs = new Set((state.data.scan.recommendations || []).map((r) => r.id));
    renderExtrasList(state.data.packs || [], state.data.addons || [], state.data.skills || [], recIDs);
  }
});

els.consentCheck.addEventListener("change", (e) => {
  state.consentChecked = e.target.checked;
  renderFooter();
});

els.harnessesOnlyCheck.addEventListener("change", (e) => {
  state.harnessesOnly = e.target.checked;
  renderAll();
});

function openDrawer() {
  state.lastFocusedEl = document.activeElement;
  els.drawerBackdrop.classList.remove("hidden");
  els.btnCloseDrawer.focus();
  loadDiagnosticLogs();
}

async function loadDiagnosticLogs() {
  if (!els.diagLogList) return;
  els.diagLogList.innerHTML = `<div class="drawer-hint">Loading logs...</div>`;
  try {
    const res = await fetch("/api/logs");
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = await res.json();
    if (data.logDir && els.logsDirHint) {
      els.logsDirHint.textContent = `Stored at ${data.logDir}`;
    }
    const entries = data.entries || [];
    if (entries.length === 0) {
      els.diagLogList.innerHTML = `<div class="drawer-hint">No diagnostic events recorded yet.</div>`;
      return;
    }
    els.diagLogList.innerHTML = entries
      .slice(0, 15)
      .map((e) => {
        const isErr = e.level === "error" || e.level === "panic";
        const ts = e.timestamp ? e.timestamp.replace("T", " ").replace(/\.\d+Z$/, "Z") : "";
        const target = e.harnessId ? ` · ${e.harnessId}` : "";
        const detail = e.error || e.output || e.command || "";
        return `
          <div class="diag-log-row ${isErr ? "is-error" : ""}">
            <div class="diag-log-top">
              <strong>${esc(e.action)}${esc(target)}</strong>
              <span class="diag-log-status">${esc(e.status || e.level)}</span>
            </div>
            <div class="diag-log-meta">${esc(ts)}${e.durationMs ? ` · ${e.durationMs}ms` : ""}</div>
            ${detail ? `<div class="diag-log-detail">${esc(detail)}</div>` : ""}
          </div>
        `;
      })
      .join("");
  } catch (err) {
    els.diagLogList.innerHTML = `<div class="drawer-hint">Could not load logs: ${esc(err.message)}</div>`;
  }
}

function closeDrawer() {
  els.drawerBackdrop.classList.add("hidden");
  if (state.lastFocusedEl && typeof state.lastFocusedEl.focus === "function" && document.contains(state.lastFocusedEl)) {
    state.lastFocusedEl.focus();
  }
  state.lastFocusedEl = null;
}

els.btnDrawer.addEventListener("click", openDrawer);
els.btnCloseDrawer.addEventListener("click", closeDrawer);
els.drawerBackdrop.addEventListener("click", (e) => {
  if (e.target === els.drawerBackdrop) closeDrawer();
});

document.addEventListener("keydown", (e) => {
  if (els.drawerBackdrop.classList.contains("hidden")) return;
  if (e.key === "Escape") {
    e.preventDefault();
    closeDrawer();
    return;
  }
  if (e.key === "Tab") {
    const focusables = Array.from(
      els.drawerBackdrop.querySelectorAll('button:not([disabled]), [href], input:not([disabled]), [tabindex]:not([tabindex="-1"])')
    );
    if (focusables.length === 0) return;
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault();
      first.focus();
    }
  }
});

document.getElementById("act-reopen").addEventListener("click", () => {
  state.closed = false;
  goToStep(1);
});

els.hubBtnAudit.addEventListener("click", () =>
  runHubEndpoint("/api/audit", { fix: true, dryRun: false }, "Running config audit and auto-fix...", { id: "all", action: "audit" })
);

els.hubBtnExtras.addEventListener("click", () => {
  if (!state.data) return;
  const installedHarnesses = ((state.data.doctor && state.data.doctor.harnesses) || [])
    .filter((h) => h.installed)
    .map((h) => h.id);
  if (installedHarnesses.length > 0) {
    state.selected = new Set(installedHarnesses);
  }
  const instAddons = Object.keys((state.data.installed && state.data.installed.addons) || {});
  const instSkills = Object.keys((state.data.installed && state.data.installed.skills) || {});
  if (instAddons.length > 0) state.selectedAddons = new Set(instAddons);
  if (instSkills.length > 0) state.selectedSkills = new Set(instSkills);
  state.fromHub = true;
  goToStep(6);
});

els.hubBtnUpdateAll.addEventListener("click", () => {
  if (!state.data) return;
  const installedIDs = ((state.data.doctor && state.data.doctor.harnesses) || [])
    .filter((h) => h.installed)
    .map((h) => h.id);
  if (installedIDs.length === 0) return;
  runHubEndpoint("/api/update", { harnesses: installedIDs, dryRun: false }, `Updating ${installedIDs.join(", ")}...`, { id: "all", action: "update-all" });
});

els.btnBootRetry.addEventListener("click", () => fetchState());

const proState = {
  autoUpdate: null,
  setupSync: null,
  busy: false,
};

async function fetchProState() {
  try {
    const [auRes, ssRes, winRes] = await Promise.all([
      fetch("/api/autoupdate"),
      fetch("/api/setup-sync"),
      fetch("/api/env/windows"),
    ]);
    if (auRes.ok) proState.autoUpdate = await auRes.json();
    if (ssRes.ok) proState.setupSync = await ssRes.json();
    if (winRes.ok) proState.winEnv = await winRes.json();
    renderProSection();
    renderWinEnvSection();
  } catch {
    // Non-fatal; hub remains usable without Pro status.
  }
}

function renderProSection() {
  const auBadge = document.getElementById("au-badge");
  const auMeta = document.getElementById("au-meta");
  const auBtnToggle = document.getElementById("au-btn-toggle");
  const auBtnRun = document.getElementById("au-btn-run");
  if (auBadge && proState.autoUpdate) {
    const on = Boolean(proState.autoUpdate.scheduled);
    auBadge.textContent = on ? "Daily Active" : "Off";
    auBadge.classList.toggle("is-active", on);
    auBtnToggle.textContent = on ? "Disable Schedule" : "Enable Daily";
    const hist = Array.isArray(proState.autoUpdate.history) ? proState.autoUpdate.history : [];
    if (hist.length === 0) {
      auMeta.textContent = "No auto-update runs recorded yet.";
    } else {
      const last = hist[hist.length - 1];
      const when = last.at ? new Date(last.at).toLocaleString() : "recent";
      const count = Array.isArray(last.entries) ? last.entries.length : 0;
      auMeta.textContent = `Last run: ${when} (${count} agent(s)).`;
    }
  }
  if (auBtnRun) auBtnRun.disabled = proState.busy;
  if (auBtnToggle) auBtnToggle.disabled = proState.busy;

  const ssBadge = document.getElementById("ss-badge");
  const ssMeta = document.getElementById("ss-meta");
  const ssLoginForm = document.getElementById("ss-login-form");
  const ssSyncForm = document.getElementById("ss-sync-form");
  if (ssBadge && proState.setupSync) {
    const ss = proState.setupSync;
    if (ss.signedIn && !ss.licenseError) {
      ssBadge.textContent = ss.active ? "Active" : "Signed in";
      ssBadge.classList.toggle("is-active", Boolean(ss.active));
      const exp = ss.expiresAt ? new Date(ss.expiresAt).toLocaleDateString() : "unknown";
      ssMeta.textContent = `Valid until ${exp} · Revision ${ss.lastRevision || 0} (${ss.server})`;
      ssLoginForm.classList.add("hidden");
      ssSyncForm.classList.remove("hidden");
    } else if (ss.signedIn && ss.licenseError) {
      ssBadge.textContent = "Check License";
      ssBadge.classList.remove("is-active");
      ssMeta.textContent = ss.licenseError;
      ssLoginForm.classList.remove("hidden");
      ssSyncForm.classList.add("hidden");
    } else {
      ssBadge.textContent = "Not signed in";
      ssBadge.classList.remove("is-active");
      ssMeta.textContent = `Encrypted snapshot stored at ${ss.server || "sopwith.chunnylab.com/sync"}`;
      ssLoginForm.classList.remove("hidden");
      ssSyncForm.classList.add("hidden");
    }
  }
}

async function postProAction(endpoint, payload, workingMsg) {
  proState.busy = true;
  renderProSection();
  els.hubLog.classList.remove("hidden");
  els.hubLog.textContent = workingMsg;
  try {
    const res = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
    els.hubLog.textContent = JSON.stringify(data, null, 2);
    await fetchProState();
    await fetchState();
  } catch (err) {
    els.hubLog.textContent = `Error: ${err.message || err}`;
  } finally {
    proState.busy = false;
    renderProSection();
  }
}

document.getElementById("au-btn-run")?.addEventListener("click", () => {
  postProAction("/api/autoupdate", { action: "run", dryRun: false }, "Running Auto-Update across installed agents...");
});

document.getElementById("au-btn-toggle")?.addEventListener("click", () => {
  const on = Boolean(proState.autoUpdate && proState.autoUpdate.scheduled);
  postProAction("/api/autoupdate", { action: on ? "disable" : "enable", hours: 24 }, on ? "Disabling Auto-Update schedule..." : "Enabling daily Auto-Update...");
});

document.getElementById("ss-btn-login")?.addEventListener("click", () => {
  const key = (document.getElementById("ss-license-input")?.value || "").trim();
  if (!key) return;
  postProAction("/api/setup-sync", { action: "login", licenseKey: key }, "Signing in to Setup Sync...");
});

document.getElementById("ss-btn-push")?.addEventListener("click", () => {
  const passphrase = document.getElementById("ss-pass-input")?.value || "";
  postProAction("/api/setup-sync", { action: "push", passphrase }, "Encrypting and pushing setup snapshot...");
});

document.getElementById("ss-btn-pull")?.addEventListener("click", () => {
  const passphrase = document.getElementById("ss-pass-input")?.value || "";
  postProAction("/api/setup-sync", { action: "pull", passphrase, dryRun: false }, "Pulling and restoring setup snapshot...");
});

document.getElementById("ss-btn-pull-dry")?.addEventListener("click", () => {
  const passphrase = document.getElementById("ss-pass-input")?.value || "";
  postProAction("/api/setup-sync", { action: "pull", passphrase, dryRun: true }, "Previewing Setup Sync restore (dry-run)...");
});

function renderWinEnvSection() {
  const sec = document.getElementById("hub-win-section");
  const env = proState.winEnv;
  if (!sec || !env || env.os !== "windows") return;
  sec.classList.remove("hidden");

  const npmBadge = document.getElementById("win-npm-badge");
  const npmMeta = document.getElementById("win-npm-meta");
  const btnNode = document.getElementById("win-btn-node");
  if (npmBadge) {
    npmBadge.textContent = env.npmReady ? "Ready" : "Missing";
    npmBadge.classList.toggle("is-active", Boolean(env.npmReady));
  }
  if (npmMeta) {
    npmMeta.textContent = env.npmReady
      ? `Detected at ${env.npmPath || "PATH"}`
      : "Required for Codex, OpenCode (npm), and Copilot CLI.";
  }
  if (btnNode) {
    btnNode.classList.toggle("hidden", Boolean(env.npmReady));
    btnNode.disabled = proState.busy;
  }

  const wslBadge = document.getElementById("win-wsl-badge");
  const wslMeta = document.getElementById("win-wsl-meta");
  const btnWsl = document.getElementById("win-btn-wsl");
  if (wslBadge) {
    wslBadge.textContent = env.wslInstalled ? env.defaultDistro || "Ready" : "Not installed";
    wslBadge.classList.toggle("is-active", Boolean(env.wslInstalled));
  }
  if (wslMeta) {
    wslMeta.textContent = env.wslInstalled
      ? `Distros: ${(env.wslDistros || []).join(", ")}`
      : "Needed only for Unix-only CLIs (Antigravity, Cursor). Restart PC after installing.";
  }
  if (btnWsl) {
    btnWsl.classList.toggle("hidden", Boolean(env.wslInstalled));
    btnWsl.disabled = proState.busy;
  }
}

document.getElementById("win-btn-node")?.addEventListener("click", () => {
  postProAction("/api/env/windows", { action: "install-node" }, "Installing Node.js LTS via winget...");
});

document.getElementById("win-btn-wsl")?.addEventListener("click", () => {
  postProAction("/api/env/windows", { action: "install-wsl" }, "Launching Windows WSL2 installer...");
});

document.getElementById("win-btn-terminal")?.addEventListener("click", () => {
  postProAction("/api/env/windows", { action: "launch-terminal" }, "Opening Windows Terminal...");
});

fetchState();
