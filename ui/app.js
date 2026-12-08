const state = {
  data: null,
  selected: new Set(["claude", "agy"]),
  busy: false,
};

const els = {
  envBadges: document.getElementById("env-badges"),
  rootBanner: document.getElementById("root-banner"),
  pathBanner: document.getElementById("path-banner"),
  harnessList: document.getElementById("harness-list"),
  scanWorkspace: document.getElementById("scan-workspace"),
  scanSignals: document.getElementById("scan-signals"),
  recList: document.getElementById("rec-list"),
  backupList: document.getElementById("backup-list"),
  outputSection: document.getElementById("output-section"),
  outputTitle: document.getElementById("output-title"),
  resultList: document.getElementById("result-list"),
  btnSelectAll: document.getElementById("btn-select-all"),
  btnRefresh: document.getElementById("btn-refresh"),
  btnRescan: document.getElementById("btn-rescan"),
  btnDryRun: document.getElementById("btn-dry-run"),
  btnInstall: document.getElementById("btn-install"),
  btnClearOutput: document.getElementById("btn-clear-output"),
};

function escapeHTML(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function getSelectedMode() {
  const checked = document.querySelector('input[name="mode"]:checked');
  return checked ? checked.value : "yolo";
}

function setBusy(busy) {
  state.busy = busy;
  els.btnInstall.disabled = busy;
  els.btnDryRun.disabled = busy;
  els.btnRefresh.disabled = busy;
  els.btnRescan.disabled = busy;
}

async function fetchState() {
  setBusy(true);
  try {
    const res = await fetch("/api/state");
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    state.data = await res.json();
    render();
  } catch (err) {
    els.harnessList.innerHTML = `<div class="empty-state">Failed to load Crewfitter state: ${escapeHTML(err.message)}</div>`;
  } finally {
    setBusy(false);
  }
}

function render() {
  const { doctor, harnesses, scan, backups } = state.data;

  els.envBadges.innerHTML = [
    `<span class="pill">${escapeHTML(doctor.os)}/${escapeHTML(doctor.arch)}</span>`,
    `<span class="pill">${harnesses.length} Tier 1 harnesses</span>`,
  ].join("");

  els.rootBanner.classList.toggle("hidden", !doctor.isRoot);
  els.pathBanner.classList.toggle("hidden", doctor.localBinInPath);

  const statusByID = new Map(doctor.harnesses.map((h) => [h.id, h]));
  els.harnessList.innerHTML = harnesses
    .map((h) => {
      const st = statusByID.get(h.id) || {};
      const checked = state.selected.has(h.id) ? "checked" : "";
      const installBadge = st.installed
        ? `<span class="pill pill-ok">Installed</span>`
        : `<span class="pill">Not installed</span>`;
      const yoloBadge = st.yoloActive
        ? `<span class="pill pill-accent">YOLO active</span>`
        : `<span class="pill">Safe / default</span>`;
      const verText = st.version ? `<code>${escapeHTML(st.version)}</code>` : `<code>${escapeHTML(h.binary)}</code>`;
      return `
        <label class="harness-row" role="listitem">
          <input type="checkbox" data-id="${escapeHTML(h.id)}" ${checked} />
          <div>
            <div class="harness-title">
              <span class="harness-name">${escapeHTML(h.name)}</span>
              <span class="harness-vendor">${escapeHTML(h.vendor)}</span>
            </div>
            <p class="harness-desc">${escapeHTML(h.description)}</p>
            <div class="harness-meta">
              <span>${verText}</span>
              <span>${escapeHTML(st.yoloDetail || h.yolo.note || "")}</span>
            </div>
          </div>
          <div class="harness-status">
            ${installBadge}
            ${yoloBadge}
          </div>
        </label>
      `;
    })
    .join("");

  els.harnessList.querySelectorAll('input[type="checkbox"]').forEach((box) => {
    box.addEventListener("change", () => {
      const id = box.dataset.id;
      if (box.checked) state.selected.add(id);
      else state.selected.delete(id);
    });
  });

  // Environment scan
  els.scanWorkspace.textContent = scan.workspace || "Current workspace";
  const chips = [
    ...(scan.detectedClis || []).map((c) => `<span class="pill">cli: ${escapeHTML(c)}</span>`),
    ...(scan.detectedDeps || []).map((d) => `<span class="pill pill-accent">dep: ${escapeHTML(d)}</span>`),
    ...(scan.detectedConfigs || []).map((c) => `<span class="pill">cfg: ${escapeHTML(c)}</span>`),
  ];
  els.scanSignals.innerHTML = chips.length
    ? chips.join("")
    : `<span class="empty-state">No cloud or framework signals detected yet.</span>`;

  if (!scan.recommendations || scan.recommendations.length === 0) {
    els.recList.innerHTML = `<div class="empty-state">No extra packs recommended for this folder.</div>`;
  } else {
    els.recList.innerHTML = scan.recommendations
      .map(
        (r) => `
      <div class="rec-item">
        <div class="rec-top">
          <strong>${escapeHTML(r.title)}</strong>
          <span class="pill ${r.priority === "high" ? "pill-accent" : ""}">${escapeHTML(r.kind)}</span>
        </div>
        <p class="rec-reason">${escapeHTML(r.reason)}</p>
      </div>
    `
      )
      .join("");
  }

  // Backups
  if (!backups || backups.length === 0) {
    els.backupList.innerHTML = `<div class="empty-state">No snapshots yet. Backups appear here automatically before config edits.</div>`;
  } else {
    els.backupList.innerHTML = backups
      .slice(0, 8)
      .map(
        (b) => `
      <div class="backup-item">
        <div class="backup-top">
          <code>${escapeHTML(b.id)}</code>
          <button type="button" class="btn btn-ghost btn-sm" data-restore="${escapeHTML(b.id)}">Restore</button>
        </div>
        <p class="backup-path">${escapeHTML(b.targetPath)}</p>
      </div>
    `
      )
      .join("");

    els.backupList.querySelectorAll("[data-restore]").forEach((btn) => {
      btn.addEventListener("click", () => restoreBackup(btn.dataset.restore));
    });
  }
}

async function runInstall(dryRun) {
  const ids = Array.from(state.selected);
  if (ids.length === 0) {
    showResults("Selection required", [
      { name: "No harness selected", status: "failed", error: "Select at least one harness above before running." },
    ]);
    return;
  }

  setBusy(true);
  els.outputSection.classList.remove("hidden");
  els.outputTitle.textContent = dryRun ? "Generating dry-run plan..." : "Installing and configuring...";
  els.resultList.innerHTML = `<div class="empty-state">Working on ${ids.length} harness(es)...</div>`;

  try {
    const res = await fetch("/api/install", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        harnesses: ids,
        mode: getSelectedMode(),
        dryRun,
      }),
    });
    const payload = await res.json();
    if (!res.ok) {
      throw new Error(payload.error || `HTTP ${res.status}`);
    }
    showResults(dryRun ? "Dry-run plan (no changes written)" : "Install complete", payload.results || []);
    await fetchState();
  } catch (err) {
    showResults("Request failed", [{ name: "Crewfitter", status: "failed", error: err.message }]);
  } finally {
    setBusy(false);
  }
}

function showResults(title, results) {
  els.outputSection.classList.remove("hidden");
  els.outputTitle.textContent = title;
  els.resultList.innerHTML = results
    .map((r) => {
      const isErr = r.status === "failed" || Boolean(r.error);
      const pillClass = isErr ? "pill-warn" : "pill-ok";
      const cmdLine = r.installCommand ? `<div>Command: <code>${escapeHTML(r.installCommand)}</code></div>` : "";
      const cfgLine = r.configResult ? `<div>Config: ${escapeHTML(r.configResult.summary)}</div>` : "";
      const errLine = r.error ? `<div>Error: ${escapeHTML(r.error)}</div>` : "";
      return `
        <div class="result-item ${isErr ? "is-error" : ""}">
          <div class="result-top">
            <strong>${escapeHTML(r.name || r.harnessId)}</strong>
            <span class="pill ${pillClass}">${escapeHTML(r.status)}</span>
          </div>
          ${cmdLine}
          ${cfgLine}
          ${errLine}
        </div>
      `;
    })
    .join("");
}

async function restoreBackup(id) {
  setBusy(true);
  try {
    const res = await fetch("/api/rollback", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ snapshotId: id }),
    });
    const payload = await res.json();
    if (!res.ok) throw new Error(payload.error || `HTTP ${res.status}`);
    showResults("Snapshot restored", [{ name: id, status: "restored", configResult: { summary: "Configuration restored cleanly." } }]);
    await fetchState();
  } catch (err) {
    showResults("Rollback failed", [{ name: id, status: "failed", error: err.message }]);
  } finally {
    setBusy(false);
  }
}

els.btnSelectAll.addEventListener("click", () => {
  if (!state.data) return;
  const all = state.data.harnesses.map((h) => h.id);
  if (state.selected.size === all.length) {
    state.selected.clear();
  } else {
    all.forEach((id) => state.selected.add(id));
  }
  render();
});

els.btnRefresh.addEventListener("click", fetchState);
els.btnRescan.addEventListener("click", fetchState);
els.btnDryRun.addEventListener("click", () => runInstall(true));
els.btnInstall.addEventListener("click", () => runInstall(false));
els.btnClearOutput.addEventListener("click", () => els.outputSection.classList.add("hidden"));

fetchState();
