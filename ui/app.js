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
];

const FOLLOWUP_QUESTIONS = [
  {
    id: "shared_memory",
    title: "Share local memory across your AI agents?",
    desc: "Installs the official @modelcontextprotocol/server-memory MCP pointing all agents to ~/.agents/memory.jsonl (on-demand, zero token overhead on normal turns).",
    addons: ["memory-mcp"],
    skills: [],
  },
  {
    id: "builds_web",
    title: "Do you also build websites or UI?",
    desc: "Adds UX/UI design craft skills and Playwright browser testing MCP.",
    addons: ["playwright-mcp"],
    skills: ["frontend-craft"],
  },
  {
    id: "uses_cloud",
    title: "Do you work with AWS or cloud infrastructure?",
    desc: "Adds AWS Core MCP, AWS Docs, Terraform MCP, and cloud safety guardrails.",
    addons: ["aws-mcp", "aws-docs", "terraform-mcp"],
    skills: ["cloud-infra-safety"],
  },
  {
    id: "uses_github",
    title: "Do you work with GitHub pull requests and issues?",
    desc: "Adds GitHub MCP so agents can inspect issues, PRs, and branches directly.",
    addons: ["github-mcp"],
    skills: [],
  },
  {
    id: "wants_live_docs",
    title: "Do you want up-to-date framework and library docs?",
    desc: "Adds Context7 Live Docs MCP so agents read current docs instead of guessing.",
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
  busy: false,
};

const els = {
  stepIndicator: document.getElementById("step-indicator"),
  progressFill: document.getElementById("progress-fill"),
  stepViews: {
    1: document.getElementById("step-1"),
    2: document.getElementById("step-2"),
    3: document.getElementById("step-3"),
    4: document.getElementById("step-4"),
    5: document.getElementById("step-5"),
    6: document.getElementById("step-6"),
    7: document.getElementById("step-7"),
  },
  roleGrid: document.getElementById("role-grid"),
  followupList: document.getElementById("followup-list"),
  rigorGrid: document.getElementById("rigor-grid"),
  step5Subtitle: document.getElementById("step5-subtitle"),
  tileGrid: document.getElementById("tile-grid"),
  smartStrip: document.getElementById("smart-strip"),
  smartStripTitle: document.getElementById("smart-strip-title"),
  smartChips: document.getElementById("smart-chips"),
  selectedSummary: document.getElementById("selected-summary"),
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

  state.selected = new Set(role.harnesses);
  state.selectedPacks = new Set([role.id]);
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
  try {
    const res = await fetch("/api/state");
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    state.data = await res.json();

    if (!state.profileApplied && state.data.scan && state.data.scan.recommendations) {
      const recPacks = state.data.scan.recommendations.filter((r) => r.kind === "pack");
      if (recPacks.length > 0 && ROLES.some((r) => r.id === recPacks[0].id)) {
        state.roleId = recPacks[0].id;
      }
    }
    renderAll();
  } catch (err) {
    els.roleGrid.innerHTML = `<div class="loading-box">Could not connect to Crewfitter: ${esc(err.message)}</div>`;
  }
}

function renderAll() {
  els.stepIndicator.textContent = `Step ${state.step} of ${TOTAL_STEPS} · ${STEP_LABELS[state.step]}`;
  els.progressFill.style.width = `${(state.step / TOTAL_STEPS) * 100}%`;

  for (let n = 1; n <= TOTAL_STEPS; n++) {
    els.stepViews[n].classList.toggle("hidden", n !== state.step);
  }

  if (!state.data) {
    renderFooter();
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

function renderStep2Role() {
  const recIDs = new Set((state.data.scan.recommendations || []).map((r) => r.id));

  els.roleGrid.innerHTML = ROLES.map((r) => {
    const picked = state.roleId === r.id;
    const matchBadge = recIDs.has(r.id) ? `<span class="match-tag">Matches your machine</span>` : "";
    return `
      <button type="button" class="role-card ${picked ? "is-selected" : ""}" data-role="${esc(r.id)}" aria-checked="${picked}">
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

  els.roleGrid.querySelectorAll("[data-role]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.roleId = btn.dataset.role;
      state.followupsSeeded = false;
      state.profileApplied = false;
      renderAll();
    });
  });
}

function renderStep3Followups() {
  els.followupList.innerHTML = FOLLOWUP_QUESTIONS.map((q) => {
    const isYes = Boolean(state.followups[q.id]);
    return `
      <div class="followup-card ${isYes ? "is-yes" : ""}">
        <div>
          <div class="followup-title">${esc(q.title)}</div>
          <p class="followup-desc">${esc(q.desc)}</p>
        </div>
        <div class="yn-group" role="group" aria-label="${esc(q.title)}">
          <button type="button" class="yn-btn ${isYes ? "is-active" : ""}" data-q="${esc(q.id)}" data-val="yes">Yes</button>
          <button type="button" class="yn-btn ${!isYes ? "is-active" : ""}" data-q="${esc(q.id)}" data-val="no">No</button>
        </div>
      </div>
    `;
  }).join("");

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
      <button type="button" class="rigor-card ${picked ? "is-selected" : ""}" data-rigor="${esc(lv.id)}" aria-checked="${picked}">
        <div class="rigor-title">${esc(lv.name)}</div>
        <p class="rigor-desc">${esc(lv.desc)}</p>
        <div class="rigor-tags">
          ${lv.tags.map((t) => `<span class="rigor-tag">${esc(t)}</span>`).join("")}
        </div>
      </button>
    `;
  }).join("");

  els.rigorGrid.querySelectorAll("[data-rigor]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.rigorId = btn.dataset.rigor;
      state.profileApplied = false;
      renderAll();
    });
  });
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
      const statusText = st.installed
        ? st.yoloActive
          ? "Installed · Autopilot"
          : "Installed"
        : "Ready to install";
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
        return `<button type="button" class="smart-chip ${picked ? "is-picked" : ""}" data-kind="${esc(r.kind)}" data-id="${esc(r.id)}" title="${esc(r.reason)}">${picked ? "✓ " : "+ "}${esc(r.title)}</button>`;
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
  const chosen = harnesses.filter((h) => state.selected.has(h.id));
  const recIDs = new Set((scan.recommendations || []).map((r) => r.id));

  els.selectedSummary.innerHTML =
    `<span class="summary-label">Crew (${chosen.length}):</span>` +
    chosen
      .map(
        (h) => `
      <span class="summary-chip">
        <img src="${logoPath(h.id)}" alt="" />
        <span>${esc(h.name)}</span>
      </span>
    `
      )
      .join("");

  renderExtrasList(packs || [], addons || [], skills || [], recIDs);

  const mode = getMode();
  els.consentText.textContent =
    mode === "yolo"
      ? "I understand Autopilot (YOLO) mode lets agents run commands and edit files without prompting. Existing configs are backed up automatically."
      : "I understand Crewfitter will install the selected agents and back up any modified config files automatically.";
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
          const installedBadge =
            installedOn.length > 0
              ? `<span class="installed-tag">Installed (${esc(installedOn.join(", "))})</span>`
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
    els.footerCount.textContent = `${count} agents · ${extras} synced extras`;
    const label = count === 1 ? "Install 1 Agent" : `Install ${count} Agents`;
    const installDisabled = count === 0 || !state.consentChecked;
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-secondary" id="act-back-6">Back</button>
      <button type="button" class="btn btn-secondary" id="act-preview" ${count === 0 ? "disabled" : ""}>Preview plan</button>
      <button type="button" class="btn btn-primary" id="act-install" ${installDisabled ? "disabled" : ""}>${esc(label)}</button>
    `;
    document.getElementById("act-back-6").addEventListener("click", () => goToStep(5));
    document.getElementById("act-preview").addEventListener("click", () => runInstall(true));
    document.getElementById("act-install").addEventListener("click", () => runInstall(false));
    return;
  }

  els.footerCount.textContent = "";
  els.footerActions.innerHTML = `
    <button type="button" class="btn btn-secondary" id="act-more" ${state.busy ? "disabled" : ""}>Back to review</button>
    <button type="button" class="btn btn-primary" id="act-done" ${state.busy ? "disabled" : ""}>Finish</button>
  `;
  document.getElementById("act-more").addEventListener("click", () => goToStep(6));
  document.getElementById("act-done").addEventListener("click", () => goToStep(1));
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
  els.feedbackCard.classList.add("hidden");

  els.installQueue.innerHTML = ids
    .map((id) => {
      const h = harnessByID.get(id);
      return `
        <div class="queue-row">
          <div class="queue-logo logo-${esc(id)}">
            <img src="${logoPath(id)}" alt="" />
          </div>
          <div class="queue-info">
            <div class="queue-name">${esc(h ? h.name : id)}</div>
            <div class="queue-detail">${dryRun ? "Planning..." : "Installing and configuring..."}</div>
          </div>
          <div class="queue-state is-busy">
            <span class="spinner"></span>
          </div>
        </div>
      `;
    })
    .join("");

  try {
    const res = await fetch("/api/install", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        harnesses: ids,
        mode: getMode(),
        dryRun,
        packs: Array.from(state.selectedPacks),
        addons: Array.from(state.selectedAddons),
        skills: Array.from(state.selectedSkills),
      }),
    });
    const payload = await res.json();
    if (!res.ok) throw new Error(payload.error || `HTTP ${res.status}`);

    renderStep7Results(payload.results || [], payload.syncResults || [], dryRun, harnessByID);
    await fetchState();
  } catch (err) {
    els.step7Title.textContent = "Something went wrong";
    els.step7Subtitle.textContent = err.message;
  } finally {
    state.busy = false;
    renderFooter();
  }
}

function renderStep7Results(results, syncResults, dryRun, harnessByID) {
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

  els.installQueue.innerHTML = results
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
    })
    .join("");

  if (syncResults.length > 0) {
    els.syncSummary.classList.remove("hidden");
    els.syncList.innerHTML = syncResults
      .map((s) => {
        const badge = s.error ? "error" : s.dryRun ? "dry-run" : s.changed ? "synced" : "up to date";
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

  els.feedbackCard.classList.remove("hidden");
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
    .map(
      (b) => `
    <div class="backup-row">
      <div>
        <code>${esc(b.id)}</code>
        <div class="backup-path">${esc(b.targetPath)}</div>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" data-restore="${esc(b.id)}">Restore</button>
    </div>
  `
    )
    .join("");

  els.backupList.querySelectorAll("[data-restore]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      btn.disabled = true;
      btn.textContent = "Restoring...";
      try {
        const res = await fetch("/api/rollback", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ snapshotId: btn.dataset.restore }),
        });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        btn.textContent = "Restored";
        await fetchState();
      } catch {
        btn.textContent = "Failed";
        btn.disabled = false;
      }
    });
  });
}

document.querySelectorAll('input[name="mode"]').forEach((radio) => {
  radio.addEventListener("change", () => renderStep6Mode());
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

els.btnDrawer.addEventListener("click", () => els.drawerBackdrop.classList.remove("hidden"));
els.btnCloseDrawer.addEventListener("click", () => els.drawerBackdrop.classList.add("hidden"));
els.drawerBackdrop.addEventListener("click", (e) => {
  if (e.target === els.drawerBackdrop) els.drawerBackdrop.classList.add("hidden");
});

fetchState();
