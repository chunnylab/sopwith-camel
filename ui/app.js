const state = {
  step: 1,
  data: null,
  selected: new Set(["claude", "agy"]),
  busy: false,
  lastResults: [],
  lastDryRun: false,
};

const els = {
  stepPills: Array.from(document.querySelectorAll(".step-pill")),
  stepViews: {
    1: document.getElementById("step-1"),
    2: document.getElementById("step-2"),
    3: document.getElementById("step-3"),
  },
  tileGrid: document.getElementById("tile-grid"),
  smartStrip: document.getElementById("smart-strip"),
  smartStripTitle: document.getElementById("smart-strip-title"),
  smartChips: document.getElementById("smart-chips"),
  selectedSummary: document.getElementById("selected-summary"),
  noticeRoot: document.getElementById("notice-root"),
  noticePath: document.getElementById("notice-path"),
  step3Title: document.getElementById("step3-title"),
  step3Subtitle: document.getElementById("step3-subtitle"),
  installQueue: document.getElementById("install-queue"),
  nextSteps: document.getElementById("next-steps"),
  launchList: document.getElementById("launch-list"),
  footerCount: document.getElementById("footer-count"),
  footerActions: document.getElementById("footer-actions"),
  btnDrawer: document.getElementById("btn-drawer"),
  btnCloseDrawer: document.getElementById("btn-close-drawer"),
  drawerBackdrop: document.getElementById("drawer-backdrop"),
  drawerMeta: document.getElementById("drawer-meta"),
  backupList: document.getElementById("backup-list"),
};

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

function goToStep(step) {
  if (state.busy) return;
  if (step === 2 && state.selected.size === 0) return;
  state.step = step;
  renderAll();
}

async function fetchState() {
  try {
    const res = await fetch("/api/state");
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    state.data = await res.json();
    renderAll();
  } catch (err) {
    els.tileGrid.innerHTML = `<div class="loading-box">Could not connect to Crewfitter: ${esc(err.message)}</div>`;
  }
}

function renderAll() {
  if (!state.data) return;

  // Stepper & view visibility
  els.stepPills.forEach((pill) => {
    const n = Number(pill.dataset.step);
    pill.classList.toggle("is-active", n === state.step);
    pill.classList.toggle("is-done", n < state.step);
  });
  [1, 2, 3].forEach((n) => {
    els.stepViews[n].classList.toggle("hidden", n !== state.step);
  });

  renderStep1();
  renderStep2();
  renderFooter();
  renderDrawer();
}

function renderStep1() {
  const { harnesses, doctor, scan } = state.data;
  const statusMap = new Map(doctor.harnesses.map((h) => [h.id, h]));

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

  // Smart recommendations strip (only when meaningful recommendations exist)
  const recs = (scan.recommendations || []).slice(0, 4);
  if (recs.length > 0) {
    els.smartStrip.classList.remove("hidden");
    els.smartStripTitle.textContent = "Detected tools on your machine. Recommended add-ons for Phase 2:";
    els.smartChips.innerHTML = recs
      .map((r) => `<span class="smart-chip" title="${esc(r.reason)}">${esc(r.title)}</span>`)
      .join("");
  } else {
    els.smartStrip.classList.add("hidden");
  }
}

function renderStep2() {
  const { harnesses, doctor } = state.data;
  const chosen = harnesses.filter((h) => state.selected.has(h.id));

  els.selectedSummary.innerHTML =
    `<span class="summary-label">Selected (${chosen.length}):</span>` +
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

  const hasClaude = chosen.some((h) => h.id === "claude");
  const hasShim = chosen.some((h) => h.yolo && h.yolo.strategy === "wrapper_shim");
  els.noticeRoot.classList.toggle("hidden", !(doctor.isRoot && hasClaude));
  els.noticePath.classList.toggle("hidden", !(!doctor.localBinInPath && hasShim));
}

function renderFooter() {
  const count = state.selected.size;
  els.footerCount.textContent = state.step === 1 ? `${count} selected` : "";

  if (state.step === 1) {
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-primary" id="act-next" ${count === 0 ? "disabled" : ""}>
        Continue
      </button>
    `;
    document.getElementById("act-next").addEventListener("click", () => goToStep(2));
    return;
  }

  if (state.step === 2) {
    const label = count === 1 ? "Install 1 Agent" : `Install ${count} Agents`;
    els.footerActions.innerHTML = `
      <button type="button" class="btn btn-secondary" id="act-back">Back</button>
      <button type="button" class="btn btn-secondary" id="act-preview">Preview plan</button>
      <button type="button" class="btn btn-primary" id="act-install" ${count === 0 ? "disabled" : ""}>${esc(label)}</button>
    `;
    document.getElementById("act-back").addEventListener("click", () => goToStep(1));
    document.getElementById("act-preview").addEventListener("click", () => runInstall(true));
    document.getElementById("act-install").addEventListener("click", () => runInstall(false));
    return;
  }

  // Step 3
  els.footerActions.innerHTML = `
    <button type="button" class="btn btn-secondary" id="act-more" ${state.busy ? "disabled" : ""}>Choose more agents</button>
    <button type="button" class="btn btn-primary" id="act-done" ${state.busy ? "disabled" : ""}>Done</button>
  `;
  document.getElementById("act-more").addEventListener("click", () => goToStep(1));
  document.getElementById("act-done").addEventListener("click", () => goToStep(1));
}

async function runInstall(dryRun) {
  const ids = Array.from(state.selected);
  if (ids.length === 0) return;

  state.busy = true;
  state.lastDryRun = dryRun;
  state.step = 3;
  renderAll();

  const harnessByID = new Map(state.data.harnesses.map((h) => [h.id, h]));
  els.step3Title.textContent = dryRun ? "Generating install preview..." : "Installing your crew...";
  els.step3Subtitle.textContent = dryRun
    ? "Checking what will be installed and configured without changing any files."
    : "Downloading missing binaries, saving backups, and configuring permissions.";
  els.nextSteps.classList.add("hidden");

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
      }),
    });
    const payload = await res.json();
    if (!res.ok) throw new Error(payload.error || `HTTP ${res.status}`);

    state.lastResults = payload.results || [];
    renderStep3Results(state.lastResults, dryRun, harnessByID);
    await fetchState();
  } catch (err) {
    els.step3Title.textContent = "Something went wrong";
    els.step3Subtitle.textContent = err.message;
  } finally {
    state.busy = false;
    renderFooter();
  }
}

function renderStep3Results(results, dryRun, harnessByID) {
  const failedCount = results.filter((r) => r.status === "failed" || r.error).length;
  if (failedCount > 0) {
    els.step3Title.textContent = "Finished with attention needed";
    els.step3Subtitle.textContent = `${results.length - failedCount} of ${results.length} succeeded. Review the error below.`;
  } else if (dryRun) {
    els.step3Title.textContent = "Preview ready (no files changed)";
    els.step3Subtitle.textContent = "Everything looks good. Go back to Step 2 and click Install when ready.";
  } else {
    els.step3Title.textContent = "Your crew is ready";
    els.step3Subtitle.textContent = "All selected agents are installed and configured.";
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

// Stepper & Drawer events
els.stepPills.forEach((pill) => {
  pill.addEventListener("click", () => {
    const target = Number(pill.dataset.step);
    if (target <= state.step || (target === 2 && state.selected.size > 0)) {
      goToStep(target);
    }
  });
});

els.btnDrawer.addEventListener("click", () => els.drawerBackdrop.classList.remove("hidden"));
els.btnCloseDrawer.addEventListener("click", () => els.drawerBackdrop.classList.add("hidden"));
els.drawerBackdrop.addEventListener("click", (e) => {
  if (e.target === els.drawerBackdrop) els.drawerBackdrop.classList.add("hidden");
});

fetchState();
