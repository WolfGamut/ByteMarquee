const state = {
  settings: null,
  articles: [],
  expandedSourceIds: {},
  expandedStoryKeys: {},
  inspectionTabs: {},
  sourceInspections: {},
  sourceInspectionLoads: {},
  addSourceModalOpen: false,
  filterLoading: false,
  filterSaving: false,
  previewRequest: 0,
  previewTimer: 0,
  previewWaiting: false,
  filterEditor: null,
  filterDraft: null,
  filterActiveSection: "",
  filterAddInputs: {},
  filterDirty: false,
  testedSignature: "",
  lastTestResult: null,
  pollTimer: 0,
  noticeTimer: 0
};

const els = {};
const sourceSnapshots = new WeakMap();
const inspectionSnapshots = new WeakMap();

window.addEventListener("DOMContentLoaded", () => {
  els.notice = document.getElementById("notice");
  els.localDisplay = document.getElementById("local-display-url");
  els.lanDisplay = document.getElementById("lan-display-url");
  els.articleCount = document.getElementById("article-count");
  els.lastRefresh = document.getElementById("last-refresh");
  els.refreshState = document.getElementById("refresh-state");
  els.feedWarning = document.getElementById("feed-warning");
  els.configPath = document.getElementById("config-path");
  els.cachePath = document.getElementById("cache-path");
  els.logPath = document.getElementById("log-path");
  els.refreshButton = document.getElementById("refresh-button");
  els.quitButton = document.getElementById("quit-button");
  els.builtInSources = document.getElementById("built-in-sources");
  els.customSources = document.getElementById("custom-sources");
  els.contentModePill = document.getElementById("content-mode-pill");
  els.storyPool = document.getElementById("story-pool");
  els.hiddenStoryList = document.getElementById("hidden-story-list");
  els.openAddSource = document.getElementById("open-add-source");
  els.modal = document.getElementById("add-source-modal");
  els.closeAddSource = document.getElementById("close-add-source");
  els.addSourceUrl = document.getElementById("add-source-url");
  els.addSourceName = document.getElementById("add-source-name");
  els.addSourceType = document.getElementById("add-source-type");
  els.testSourceButton = document.getElementById("test-source-button");
  els.saveSourceButton = document.getElementById("save-source-button");
  els.testSourceStatus = document.getElementById("test-source-status");
  els.testSourcePreview = document.getElementById("test-source-preview");
  els.filterEditorContent = document.getElementById("filter-editor-content");

  els.refreshButton.addEventListener("click", handleRefreshNow);
  els.quitButton.addEventListener("click", handleQuit);
  els.openAddSource.addEventListener("click", openAddSourceModal);
  els.closeAddSource.addEventListener("click", closeAddSourceModal);
  els.modal.addEventListener("close", () => {
    state.addSourceModalOpen = false;
  });
  els.modal.addEventListener("click", (event) => {
    if (event.target !== els.modal) return;
    const bounds = els.modal.getBoundingClientRect();
    if (event.clientX < bounds.left || event.clientX > bounds.right ||
        event.clientY < bounds.top || event.clientY > bounds.bottom) closeAddSourceModal();
  });
  els.testSourceButton.addEventListener("click", handleTestSource);
  els.saveSourceButton.addEventListener("click", handleSaveSource);
  els.addSourceUrl.addEventListener("input", updateTestedFeed);
  els.addSourceType.addEventListener("change", updateTestedFeed);
  els.filterEditorContent.addEventListener("click", handleFilterEditorClick);
  els.filterEditorContent.addEventListener("change", handleFilterEditorChange);
  els.filterEditorContent.addEventListener("input", handleFilterEditorInput);
  els.filterEditorContent.addEventListener("keydown", handleFilterEditorKeydown);

  window.addEventListener("hashchange", selectView);
  document.getElementById("copy-address").addEventListener("click", copyDisplayAddress);
  document.querySelectorAll(".story-switch button").forEach((button) => {
    button.addEventListener("click", () => {
      document.querySelectorAll(".story-switch button").forEach((choice) => {
        const selected = button === choice;
        choice.setAttribute("aria-pressed", String(selected));
        document.getElementById(choice.dataset.list).hidden = !selected;
      });
    });
  });
  selectView();
  void loadAll();
  state.pollTimer = window.setInterval(() => {
    if (!shouldPausePolling()) {
      void loadAll(false);
    }
  }, 15000);
});

function selectView() {
  const views = Array.from(document.querySelectorAll("main > .view"));
  const viewID = location.hash === "#sources/attention" ? "sources" : location.hash.slice(1);
  const current = views.find((view) => view.id === viewID) || views[0];
  views.forEach((view) => { view.hidden = view !== current; });
  document.querySelectorAll(".nav a").forEach((link) => {
    if (link.hash === "#" + current.id) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  });
  if (current.id === "filters" && !state.filterLoading && !state.filterSaving) {
    if (state.filterDirty || Object.values(state.filterAddInputs).some(Boolean)) scheduleFilterPreview();
    else void openFilterEditor();
  }
  if (current.id === "sources") updateSourceView(true);
  document.title = current.querySelector("h1").textContent + " · Tech News Display";
  window.scrollTo(0, 0);
}

async function copyDisplayAddress() {
  const address = state.settings && state.settings.lanDisplayUrl;
  if (!address) return;
  try {
    await navigator.clipboard.writeText(address);
    showNotice("Display address copied.", "success");
  } catch (_) {
    const range = document.createRange();
    range.selectNodeContents(els.lanDisplay);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    showNotice("Address selected. Use your browser’s Copy command.", "info");
  }
}

async function loadAll(showSuccess) {
  try {
    const [settings, articlesPayload] = await Promise.all([
      apiRequest("/api/settings"),
      apiRequest("/api/articles")
    ]);

    const stories = Array.isArray(articlesPayload.articles) ? articlesPayload.articles : [];
    const storiesChanged = !state.settings || JSON.stringify(stories) !== JSON.stringify(state.articles);
    const hidden = settings.hiddenArticleURLs || [];
    const hiddenChanged = !state.settings || JSON.stringify(hidden) !== JSON.stringify(state.settings.hiddenArticleURLs || []);
    const fetchChanged = state.settings && settings.lastRefreshAttempt !== state.settings.lastRefreshAttempt;
    const fetchCompleted = state.settings && state.settings.refreshInProgress && !settings.refreshInProgress;
    state.settings = settings;
    state.articles = stories;
    pruneSourceInspectionState();

    renderSettings();
    if (storiesChanged) renderArticles();
    if (hiddenChanged) renderHiddenStories(hidden);
    if ((fetchChanged || fetchCompleted || state.previewWaiting) && location.hash === "#filters" && state.filterDraft && !state.filterLoading) {
      scheduleFilterPreview(true);
    }
    await refreshOpenSourceInspections();

    if (showSuccess) {
      showNotice("Settings refreshed.", "success");
    }
  } catch (error) {
    showNotice(error.message || "Could not load settings.", "error");
  }
}

function renderSettings() {
  const settings = state.settings;
  if (!settings) {
    return;
  }

  els.localDisplay.href = settings.localDisplayUrl || "/";
  const lan = settings.lanDisplayUrl;
  if (lan) els.lanDisplay.href = lan;
  else els.lanDisplay.removeAttribute("href");
  els.lanDisplay.textContent = lan || "LAN address unavailable";
  document.getElementById("copy-address").disabled = !lan;
  document.getElementById("connection-help").textContent = lan
    ? "Open this address on a phone or tablet on your network."
    : "Use Open display on this PC, or check its network connection.";

  const sources = settings.sources || [];
  const enabled = sources.filter((source) => source.enabled);
  const failed = enabled.filter((source) => source.error).length;
  const hasRefreshed = hasDate(settings.lastSuccessfulRefresh);
  const error = settings.lastRefreshError;
  els.articleCount.textContent = String(settings.articleCount || 0);
  document.getElementById("enabled-count").textContent = enabled.length + " of " + sources.length;
  els.lastRefresh.textContent = hasRefreshed ? shortDate(settings.lastSuccessfulRefresh) : "Never";
  els.lastRefresh.title = hasRefreshed ? formatDate(settings.lastSuccessfulRefresh) : "";
  els.refreshState.textContent = settings.refreshInProgress ? "Refreshing" : error ? "Refresh failed" : hasRefreshed ? "Healthy" : "Waiting for refresh";
  els.refreshState.hidden = failed > 0 && !error && !settings.refreshInProgress;
  els.refreshState.dataset.tone = error || failed ? "warn" : hasRefreshed ? "ok" : "";
  els.feedWarning.hidden = failed === 0;
  els.feedWarning.textContent = `${failed} of ${enabled.length} ${enabled.length === 1 ? "feed" : "feeds"} ${failed === 1 ? "needs" : "need"} attention`;
  const errorBox = document.getElementById("refresh-error");
  errorBox.textContent = error || "";
  errorBox.hidden = !error;
  els.configPath.textContent = settings.configPath || "";
  els.cachePath.textContent = settings.cachePath || "";
  els.logPath.textContent = settings.logPath || "";
  els.contentModePill.textContent = filterSelectionLabel(settings.filterPresetName, settings.filterPresetModified, settings.contentMode);
  document.getElementById("source-summary").textContent = enabled.length + (enabled.length === 1 ? " enabled feed" : " enabled feeds");
  renderSources(sources);
}

function renderSources(sources) {
  syncSourceGroup(els.builtInSources, sources.filter((source) => source.builtIn), "No built-in sources found.");
  syncSourceGroup(els.customSources, sources.filter((source) => !source.builtIn), "No custom feeds added yet.");
  updateSourceView(false);
}

function updateSourceView(entering) {
  const onlyIssues = location.hash === "#sources/attention";
  document.getElementById("sources-heading").textContent = onlyIssues ? "Sources needing attention" : "Feed sources";
  document.getElementById("all-sources").hidden = !onlyIssues;
  els.openAddSource.hidden = onlyIssues;
  let anyIssues = false;
  for (const list of [els.builtInSources, els.customSources]) {
    let groupHasIssues = false;
    for (const row of list.querySelectorAll(".source-item")) {
      const affected = row.dataset.needsAttention === "true";
      if (onlyIssues && affected && (entering || row.hidden || !row.hasAttribute("data-issue-shown"))) {
        row.open = true;
        row.setAttribute("data-issue-shown", "");
      }
      if (!onlyIssues || !affected) row.removeAttribute("data-issue-shown");
      row.hidden = onlyIssues && !affected;
      if (affected) groupHasIssues = true;
    }
    list.closest(".source-group").hidden = onlyIssues && !groupHasIssues;
    if (groupHasIssues) anyIssues = true;
  }
  document.getElementById("no-feed-issues").hidden = !onlyIssues || anyIssues || !state.settings;
}

function syncSourceGroup(container, sources, emptyMessage) {
  if (!sources.length) {
    if (!container.querySelector(".empty-state")) container.innerHTML = renderEmptyState(emptyMessage);
    return;
  }
  const empty = container.querySelector(".empty-state");
  if (empty) empty.remove();
  const existing = new Map(Array.from(container.children, (row) => [row.dataset.sourceId, row]));
  sources.forEach((source, index) => {
    let row = existing.get(source.id);
    existing.delete(source.id);
    const snapshot = JSON.stringify(source);
    // An open row owns its form until the user saves or closes it.
    if (!row || (!row.open && sourceSnapshots.get(row) !== snapshot)) {
      const template = document.createElement("template");
      template.innerHTML = renderSourceCard(source).trim();
      const next = template.content.firstElementChild;
      if (row) row.replaceWith(next);
      row = next;
      sourceSnapshots.set(row, snapshot);
      bindSourceButtons(row);
      bindSourceInspectionButtons(row);
    }
    if (container.children[index] !== row) container.insertBefore(row, container.children[index] || null);
    const health = !source.enabled ? ["Off", "neutral"] : source.error ? ["Needs attention", "warn"]
      : hasDate(source.lastSuccess) ? ["Healthy", "ok"] : ["Awaiting refresh", "neutral"];
    const status = row.querySelector(".source-status");
    status.className = "source-status " + health[1];
    status.textContent = health[0];
    row.dataset.needsAttention = String(Boolean(source.enabled && source.error));
    const errorNote = row.querySelector(".source-error");
    errorNote.hidden = !source.enabled || !source.error;
    errorNote.textContent = source.error || "";
    renderInspectionPanel(row, source.id);
  });
  existing.forEach((row) => row.remove());
}

function renderInspectionPanel(row, sourceID) {
  const expanded = Boolean(state.expandedSourceIds[sourceID]);
  const panel = row.querySelector(".source-inspection");
  const toggle = row.querySelector(".js-toggle-source-inspection");
  panel.hidden = !expanded;
  toggle.setAttribute("aria-expanded", String(expanded));
  toggle.textContent = expanded ? "Hide fetched stories" : "Inspect fetched stories";
  if (!expanded) return;
  const content = renderSourceInspection(sourceID, Boolean(state.sourceInspectionLoads[sourceID]));
  if (inspectionSnapshots.get(panel) === content) return;
  inspectionSnapshots.set(panel, content);
  panel.innerHTML = content;
  bindInspectionTabs(panel);
  bindInspectionStoryControls(panel);
}

function renderSourceCard(source) {
  const meta = hasDate(source.lastAttempt)
    ? `${source.acceptedCount || 0} of ${source.fetchedCount || 0} stories accepted · ${formatDate(source.lastAttempt)}`
    : "No fetch recorded yet.";
  return `
    <details class="source-item" data-source-id="${escapeHtml(source.id)}" data-built-in="${source.builtIn}">
      <summary class="source-summary">
        <span class="source-identity"><strong>${escapeHtml(source.name || "Source")}</strong><small>${escapeHtml((source.type || "auto").toUpperCase())}</small></span>
        <span class="source-status"></span>
      </summary>
      <div class="source-controls">
        <p class="source-error" hidden></p>
        <div class="field-grid">
          <label class="field" ${source.builtIn ? "hidden" : ""}>
            <span class="field-label">Name</span>
            <input class="js-source-name" type="text" value="${escapeHtml(source.name || "")}" ${source.builtIn ? "disabled" : ""}>
          </label>

          <label class="field">
            <span class="field-label">Feed URL</span>
            <input class="js-source-url" type="url" value="${escapeHtml(source.url || "")}">
          </label>

          <label class="field">
            <span class="field-label">Type</span>
            <select class="js-source-type">
              ${renderSelectOptions(source.type || "auto", [
                ["auto", "Auto"],
                ["rss", "RSS"],
                ["atom", "Atom"]
              ])}
            </select>
          </label>

          <label class="field">
            <span class="field-label">Filter for this source</span>
            <select class="js-source-mode">
              ${renderSelectOptions(source.contentModeOverride || "default", [
                ["default", "Use global setting"],
                ["strict", "Strict"],
                ["balanced", "Balanced"],
                ["none", "No filter"]
              ])}
            </select>
          </label>
        </div>

        <div class="source-action-row">
          <label class="toggle-field"><input class="js-source-enabled" type="checkbox" ${source.enabled ? "checked" : ""}> Enable feed</label>
          <button class="action-button secondary small js-toggle-source-inspection" aria-expanded="false">Inspect fetched stories</button>
          ${source.builtIn ? "" : '<button class="action-button danger small js-delete-source">Delete source</button>'}
          <button class="action-button primary small js-save-source">Save source</button>
        </div>
        <div class="source-meta">${escapeHtml(meta)}</div>
        ${source.notes ? `<div class="source-note">${escapeHtml(source.notes)}</div>` : ""}
        <div class="source-inspection" hidden></div>
      </div>
    </details>
  `;
}

function bindSourceButtons(container) {
  const saveButtons = container.querySelectorAll(".js-save-source");
  for (let i = 0; i < saveButtons.length; i += 1) {
    saveButtons[i].addEventListener("click", handleSaveSourceCard);
  }

  const deleteButtons = container.querySelectorAll(".js-delete-source");
  for (let i = 0; i < deleteButtons.length; i += 1) {
    deleteButtons[i].addEventListener("click", handleDeleteSourceCard);
  }
}

function bindSourceInspectionButtons(container) {
  const toggleButtons = container.querySelectorAll(".js-toggle-source-inspection");
  for (let i = 0; i < toggleButtons.length; i += 1) {
    toggleButtons[i].addEventListener("click", handleToggleSourceInspection);
  }
}

function bindInspectionStoryControls(container) {
  const detailToggles = container.querySelectorAll(".js-inspection-detail");
  for (let i = 0; i < detailToggles.length; i += 1) {
    detailToggles[i].addEventListener("toggle", handleInspectionStoryToggle);
  }

  const allowButtons = container.querySelectorAll(".js-allow-story");
  for (let i = 0; i < allowButtons.length; i += 1) {
    allowButtons[i].addEventListener("click", handleAllowStory);
  }
}

function bindInspectionTabs(container) {
  const tabButtons = container.querySelectorAll(".js-inspection-tab");
  for (let i = 0; i < tabButtons.length; i += 1) {
    tabButtons[i].addEventListener("click", handleInspectionTab);
  }
}

function renderSourceInspection(sourceID, isLoading) {
  if (isLoading) {
    return '<div class="inspection-empty">Loading last fetch details...</div>';
  }

  const inspection = state.sourceInspections[sourceID];
  if (!inspection) {
    return '<div class="inspection-empty">No inspection is available yet. Run Refresh Now and open this source again.</div>';
  }

  const activeTab = inspectionTabForSource(sourceID, inspection);
  const activeStories = activeTab === "accepted" ? (inspection.accepted || []) : (inspection.blocked || []);
  const activeBucket = activeTab === "accepted" ? "accepted" : "blocked";
  const activeEmptyMessage = activeTab === "accepted"
    ? "No stories from the last fetch passed the filters."
    : "Nothing from the last fetch was blocked.";

  return `
    <div class="inspection-header-row">
      <div class="inspection-summary">
        <span>Accepted ${Number(inspection.acceptedCount || 0)}</span>
        <span>Blocked ${Number(inspection.blockedCount || 0)}</span>
        <span>${inspection.updatedAt ? `Last fetched ${escapeHtml(formatDate(inspection.updatedAt))}` : "No successful fetch yet"}</span>
      </div>
      <div class="inspection-tabs" role="group" aria-label="Fetched stories">
        ${renderInspectionTab(sourceID, "blocked", "Blocked", Number(inspection.blockedCount || 0), activeTab === "blocked")}
        ${renderInspectionTab(sourceID, "accepted", "Accepted", Number(inspection.acceptedCount || 0), activeTab === "accepted")}
      </div>
    </div>
    <section class="inspection-pane">
      <div class="inspection-title">${activeTab === "blocked" ? "Blocked by rules" : "Allowed into pool"}</div>
      ${renderInspectionStoryList(sourceID, activeStories, activeBucket, activeEmptyMessage)}
    </section>
  `;
}

function renderInspectionTab(sourceID, tab, label, count, active) {
  return `
    <button
      type="button"
      class="inspection-tab ${active ? "is-active" : ""} js-inspection-tab"
      data-source-id="${escapeHtml(sourceID)}"
      data-tab="${escapeHtml(tab)}"
      aria-pressed="${active ? "true" : "false"}"
    >
      <span>${escapeHtml(label)}</span>
      <span class="inspection-tab-count">${escapeHtml(String(count))}</span>
    </button>
  `;
}

function renderInspectionStoryList(sourceID, stories, bucket, emptyMessage) {
  if (!stories.length) {
    return `<div class="inspection-empty">${escapeHtml(emptyMessage)}</div>`;
  }

  return `<div class="inspection-list">${stories.map((story) => renderInspectionStoryItem(sourceID, story, bucket)).join("")}</div>`;
}

function renderInspectionStoryItem(sourceID, story, bucket) {
  const storyKey = storyInspectionKey(sourceID, bucket, story);
  const expanded = Boolean(state.expandedStoryKeys[storyKey]);
  const allowedOverride = isAllowedOverride(story.url);
  const canAllow = bucket === "blocked" && canAllowStory(story);
  const actions = [];

  if (story.url) {
    actions.push(`<a class="inspection-link" href="${escapeHtml(story.url)}" target="_blank" rel="noreferrer">Open article</a>`);
  }

  if (canAllow) {
    actions.push(`
      <button
        class="action-button ${allowedOverride ? "secondary" : "primary"} small js-allow-story"
        data-story-url="${escapeHtml(story.url || "")}"
        data-allowed="${allowedOverride ? "true" : "false"}"
      >
        ${allowedOverride ? "Remove allow" : "Allow story"}
      </button>
    `);
  }

  return `
    <details class="inspection-item inspection-item-detail js-inspection-detail" data-story-key="${escapeHtml(storyKey)}" ${expanded ? "open" : ""}>
      <summary class="inspection-item-head">
        <div class="inspection-item-head-main">
          <div class="inspection-item-title">${escapeHtml(story.title || "Untitled story")}</div>
          <div class="inspection-meta">${escapeHtml(formatDate(story.publishedAt))}</div>
        </div>
        <span class="inspection-disclosure">Details</span>
      </summary>
      <div class="inspection-body">
        ${bucket === "blocked" && story.reason ? `<div class="inspection-reason">${escapeHtml(story.reason)}</div>` : ""}
        ${allowedOverride ? '<div class="inspection-override">Manual allow override is saved for this story URL.</div>' : ""}
        ${story.summary ? `<div class="inspection-summary-text">${escapeHtml(story.summary)}</div>` : ""}
        ${renderInspectionTags(story.tags || [])}
        ${actions.length ? `<div class="inspection-actions">${actions.join("")}</div>` : ""}
      </div>
    </details>
  `;
}

function renderInspectionTags(tags) {
  if (!Array.isArray(tags) || !tags.length) {
    return "";
  }

  return `
    <div class="inspection-tags">
      ${tags.map((tag) => `<span class="inspection-tag">${escapeHtml(tag)}</span>`).join("")}
    </div>
  `;
}

function storyHeadline(article) {
  const title = escapeHtml(article.title || "Untitled story");
  if (!/^https?:\/\//i.test(article.url || "")) return title;
  return `<a href="${escapeHtml(article.url)}" target="_blank" rel="noreferrer">${title}</a>`;
}

function renderArticles() {
  document.getElementById("rotation-count").textContent = state.articles.length;
  document.getElementById("latest-stories").innerHTML = state.articles.slice(0, 3).map((article) => `
    <article class="latest-story"><small>${escapeHtml(article.source || "Source")} · ${escapeHtml(shortDate(article.publishedAt))}</small>
    ${storyHeadline(article)}</article>
  `).join("") || renderEmptyState("Stories will appear after the first successful refresh.");
  if (!state.articles.length) {
    els.storyPool.innerHTML = renderEmptyState("No stories are currently loaded.");
    return;
  }

  els.storyPool.innerHTML = state.articles.map((article) => `
    <article class="story-item" data-story-url="${escapeHtml(article.url || "")}">
      <div class="story-title">${storyHeadline(article)}</div>
      <div class="story-meta">${escapeHtml((article.source || "Source") + " · " + shortDate(article.publishedAt))}</div>
      <div class="story-actions">
        <button class="hide-story js-hide-story" type="button">Hide</button>
      </div>
    </article>
  `).join("");

  const hideButtons = els.storyPool.querySelectorAll(".js-hide-story");
  for (let i = 0; i < hideButtons.length; i += 1) {
    hideButtons[i].addEventListener("click", handleHideStory);
  }
}

function renderHiddenStories(urls) {
  document.getElementById("hidden-count").textContent = urls.length;
  if (!urls.length) {
    els.hiddenStoryList.innerHTML = renderEmptyState("No stories have been hidden.");
    return;
  }

  els.hiddenStoryList.innerHTML = urls.map((url) => `
    <article class="hidden-story-item" data-hidden-url="${escapeHtml(url)}">
      <div class="story-meta">${escapeHtml(url)}</div>
      <div class="story-actions">
        <button class="action-button secondary small js-unhide-story">Unhide</button>
      </div>
    </article>
  `).join("");

  const unhideButtons = els.hiddenStoryList.querySelectorAll(".js-unhide-story");
  for (let i = 0; i < unhideButtons.length; i += 1) {
    unhideButtons[i].addEventListener("click", handleUnhideStory);
  }
}

async function handleRefreshNow() {
  els.refreshButton.disabled = true;
  try {
    await apiRequest("/api/refresh", { method: "POST" });
    showNotice("Refresh queued.", "success");
    await loadAll();
  } catch (error) {
    showNotice(error.message || "Could not queue a refresh.", "error");
  } finally {
    window.setTimeout(() => {
      els.refreshButton.disabled = false;
    }, 800);
  }
}

async function handleQuit() {
  if (!window.confirm("Stop the display server? Connected devices will stop receiving updates.")) return;
  els.quitButton.disabled = true;
  try {
    await apiRequest("/api/quit", { method: "POST" });
    els.refreshState.textContent = "Shutting down";
    els.refreshState.hidden = false;
    els.feedWarning.hidden = true;
    showNotice("Shutting down the app.", "success");
  } catch (error) {
    showNotice(error.message || "Could not quit the app.", "error");
    els.quitButton.disabled = false;
  }
}

async function handleSaveSourceCard(event) {
  const button = event.currentTarget;
  const card = button.closest(".source-item");
  const sourceID = card.getAttribute("data-source-id");
  const builtIn = card.getAttribute("data-built-in") === "true";
  const payload = {
    url: card.querySelector(".js-source-url").value.trim(),
    type: card.querySelector(".js-source-type").value,
    enabled: card.querySelector(".js-source-enabled").checked,
    contentModeOverride: card.querySelector(".js-source-mode").value
  };
  if (!builtIn) {
    payload.name = card.querySelector(".js-source-name").value.trim();
  }

  button.disabled = true;
  try {
    await apiRequest(`/api/settings/sources/${encodeURIComponent(sourceID)}`, {
      method: "PATCH",
      body: JSON.stringify(payload)
    });
    card.open = false;
    delete state.expandedSourceIds[sourceID];
    showNotice("Source saved.", "success");
    await loadAll();
  } catch (error) {
    showNotice(error.message || "Could not save the source.", "error");
  } finally {
    button.disabled = false;
  }
}

async function handleDeleteSourceCard(event) {
  const button = event.currentTarget;
  const card = button.closest(".source-item");
  const sourceID = card.getAttribute("data-source-id");
  if (!window.confirm("Delete this custom source?")) {
    return;
  }

  button.disabled = true;
  try {
    await apiRequest(`/api/settings/sources/${encodeURIComponent(sourceID)}`, {
      method: "DELETE",
      body: JSON.stringify({})
    });
    showNotice("Custom source deleted.", "success");
    await loadAll();
  } catch (error) {
    showNotice(error.message || "Could not delete the source.", "error");
  } finally {
    button.disabled = false;
  }
}

async function handleToggleSourceInspection(event) {
  const card = event.currentTarget.closest(".source-item");
  const sourceID = card.getAttribute("data-source-id");
  const isExpanded = Boolean(state.expandedSourceIds[sourceID]);

  if (isExpanded) {
    delete state.expandedSourceIds[sourceID];
    renderSources(state.settings ? state.settings.sources || [] : []);
    return;
  }

  state.expandedSourceIds[sourceID] = true;
  renderSources(state.settings ? state.settings.sources || [] : []);
  await loadSourceInspection(sourceID, true);
}

function handleInspectionTab(event) {
  const sourceID = event.currentTarget.getAttribute("data-source-id");
  const tab = event.currentTarget.getAttribute("data-tab");
  if (!sourceID || !tab) {
    return;
  }

  state.inspectionTabs[sourceID] = tab;
  renderSources(state.settings ? state.settings.sources || [] : []);
}

function handleInspectionStoryToggle(event) {
  const key = event.currentTarget.getAttribute("data-story-key");
  if (!key) {
    return;
  }

  if (event.currentTarget.open) {
    state.expandedStoryKeys[key] = true;
    return;
  }

  delete state.expandedStoryKeys[key];
}

async function handleAllowStory(event) {
  const button = event.currentTarget;
  event.preventDefault();

  const url = button.getAttribute("data-story-url");
  const allowed = button.getAttribute("data-allowed") === "true";
  button.disabled = true;

  try {
    await apiRequest("/api/settings/allowed-stories", {
      method: allowed ? "DELETE" : "POST",
      body: JSON.stringify({ url })
    });
    showNotice(allowed ? "Allow override removed. Refresh queued." : "Allow override saved. Refresh queued.", "success");
    await loadAll();
  } catch (error) {
    showNotice(error.message || "Could not update the allow override.", "error");
  } finally {
    button.disabled = false;
  }
}

async function handleHideStory(event) {
  const button = event.currentTarget;
  const card = button.closest(".story-item");
  const url = card.getAttribute("data-story-url");
  button.disabled = true;
  try {
    await apiRequest("/api/settings/hidden-stories", {
      method: "POST",
      body: JSON.stringify({ url })
    });
    showNotice("Story hidden.", "success");
    await loadAll();
  } catch (error) {
    showNotice(error.message || "Could not hide the story.", "error");
  } finally {
    button.disabled = false;
  }
}

async function handleUnhideStory(event) {
  const button = event.currentTarget;
  const card = button.closest(".hidden-story-item");
  const url = card.getAttribute("data-hidden-url");
  button.disabled = true;
  try {
    await apiRequest("/api/settings/hidden-stories", {
      method: "DELETE",
      body: JSON.stringify({ url })
    });
    showNotice("Story unhidden.", "success");
    await loadAll();
  } catch (error) {
    showNotice(error.message || "Could not unhide the story.", "error");
  } finally {
    button.disabled = false;
  }
}

function openAddSourceModal() {
  state.addSourceModalOpen = true;
  state.testedSignature = "";
  state.lastTestResult = null;
  els.modal.showModal();
  els.addSourceUrl.value = "";
  els.addSourceName.value = "";
  els.addSourceType.value = "auto";
  els.testSourceStatus.textContent = "Paste a feed URL and run a test to preview accepted stories.";
  els.testSourcePreview.innerHTML = "";
  els.saveSourceButton.disabled = true;
  els.addSourceUrl.focus();
}

function closeAddSourceModal() {
  state.addSourceModalOpen = false;
  els.modal.close();
}

function updateTestedFeed() {
  els.saveSourceButton.disabled = state.testedSignature !== sourceSignature(currentAddSourcePayload());
  if (state.testedSignature && els.saveSourceButton.disabled) {
    els.testSourceStatus.textContent = "Test the updated feed before saving.";
  }
}

async function handleTestSource() {
  els.testSourceButton.disabled = true;
  els.saveSourceButton.disabled = true;
  els.testSourceStatus.textContent = "Testing feed...";
  els.testSourcePreview.innerHTML = "";

  const payload = currentAddSourcePayload();
  try {
    const result = await apiRequest("/api/settings/sources/test", {
      method: "POST",
      body: JSON.stringify(payload)
    });

    if (!state.addSourceModalOpen || sourceSignature(payload) !== sourceSignature(currentAddSourcePayload())) {
      els.testSourceStatus.textContent = "Test the updated feed before saving.";
      return;
    }
    state.lastTestResult = result;
    els.testSourceStatus.textContent = `Accepted ${result.acceptedCount} of ${result.fetchedCount} stories. Detected type: ${(result.detectedType || payload.type || "auto").toUpperCase()}.`;
    if (!els.addSourceName.value.trim() && result.feedTitle) {
      els.addSourceName.value = result.feedTitle;
    }
    state.testedSignature = sourceSignature(currentAddSourcePayload());
    renderTestPreview(result.preview || []);
    els.saveSourceButton.disabled = false;
  } catch (error) {
    state.lastTestResult = null;
    state.testedSignature = "";
    els.testSourceStatus.textContent = error.message || "The feed test failed.";
    showNotice(error.message || "The feed test failed.", "error");
  } finally {
    els.testSourceButton.disabled = false;
  }
}

async function handleSaveSource() {
  const payload = currentAddSourcePayload();
  if (state.testedSignature !== sourceSignature(payload)) {
    showNotice("Run Test Feed again before saving after changing the feed URL or type.", "error");
    return;
  }

  els.saveSourceButton.disabled = true;
  try {
    await apiRequest("/api/settings/sources", {
      method: "POST",
      body: JSON.stringify(payload)
    });
    closeAddSourceModal();
    showNotice("Custom source saved.", "success");
    await loadAll();
  } catch (error) {
    els.testSourceStatus.textContent = error.message || "Could not save the custom source.";
    els.saveSourceButton.disabled = false;
  }
}

function currentAddSourcePayload() {
  return {
    url: els.addSourceUrl.value.trim(),
    name: els.addSourceName.value.trim(),
    type: els.addSourceType.value
  };
}

function sourceSignature(payload) {
  return [payload.url, payload.type].join("|");
}

function renderTestPreview(preview) {
  if (!preview.length) {
    els.testSourcePreview.innerHTML = renderEmptyState("The feed responded, but no stories passed the current filter.");
    return;
  }

  els.testSourcePreview.innerHTML = preview.map((article) => `
    <article class="preview-item">
      <div class="preview-title">${escapeHtml(article.title || "Untitled story")}</div>
      <div class="preview-meta">${escapeHtml(article.source || "Preview")} | ${escapeHtml(formatDate(article.publishedAt))}</div>
    </article>
  `).join("");
}

async function openFilterEditor() {
  if (state.filterLoading || state.filterSaving) return;
  state.filterLoading = true;
  const loadState = document.getElementById("filter-load-state");
  loadState.hidden = false;
  loadState.innerHTML = '<p role="status">Loading filters…</p>';
  document.getElementById("filter-workspace").hidden = true;
  document.getElementById("saved-filter-summary").hidden = true;
  try {
    const response = await apiRequest("/api/settings/filters");
    state.filterEditor = response;
    state.filterDraft = cloneValue(response);
    state.filterAddInputs = {};
    document.getElementById("preset-choices").innerHTML = response.presets.map(renderTopicPreset).join("");
    loadState.hidden = true;
    document.getElementById("filter-workspace").hidden = false;
    renderFilterEditor();
  } catch (error) {
    loadState.innerHTML = `<p role="alert">${escapeHtml(error.message || "Could not load filters.")}</p><button class="action-button secondary small" id="retry-filter-editor">Try again</button>`;
  } finally {
    state.filterLoading = false;
  }
}

function renderTopicPreset(preset) {
  const id = escapeHtml(preset.id);
  return `<label class="preset-choice">
    <input type="radio" class="js-topic-preset" name="topic-preset" value="${id}" aria-labelledby="preset-name-${id}" aria-describedby="preset-hint-${id}">
    <span class="preset-choice-body">
      <strong id="preset-name-${id}">${escapeHtml(preset.name)}</strong>
      <span class="preset-hint" id="preset-hint-${id}">${escapeHtml(preset.description)}</span>
    </span>
  </label>`;
}

function filterSelectionLabel(name, modified, mode) {
  if (!name) return mode === "none" ? "No Filter" : "Custom rules · " + formatContentModeLabel(mode);
  const parts = [name];
  if (mode !== "strict") parts.unshift(formatContentModeLabel(mode));
  if (modified) parts.push("Modified");
  return parts.join(" · ");
}

function selectTopicPreset(id) {
  const preset = state.filterEditor.presets.find((option) => option.id === id);
  if (!preset) return;
  const required = findFilterSection("requiredTerms");
  const terms = new Set(preset.requiredTerms.map(normalizeTermValue));
  required.items = required.items.filter((item) => item.origin === "default");
  required.items.forEach((item) => { item.enabled = terms.has(normalizeTermValue(item.value)); });
  state.filterAddInputs.requiredTerms = "";
  state.filterDraft.presetId = id;
  state.filterDraft.contentMode = "strict";
  renderFilterEditor();
}

function filterPresetModified(draft, preset) {
  if (!preset) return false;
  if (draft.contentMode !== "strict") return true;
  const topics = new Set(preset.requiredTerms.map(normalizeTermValue));
  return draft.sections.some((section) => section.items.some((item) => {
    if (item.origin === "custom") return true;
    const shouldBeEnabled = section.id !== "requiredTerms" || topics.has(normalizeTermValue(item.value));
    return item.enabled !== shouldBeEnabled;
  }));
}

function discardFilterEdits() {
  state.filterDraft = cloneValue(state.filterEditor);
  state.filterAddInputs = {};
  renderFilterEditor();
  showNotice("Saved filters restored.", "success");
}

function renderFilterEditor() {
  const draft = state.filterDraft;
  if (!draft) return;
  const preset = state.filterEditor.presets.find((option) => option.id === draft.presetId);
  const saved = state.filterEditor;
  const savedPreset = saved.presets.find((option) => option.id === saved.presetId);
  state.filterDirty = JSON.stringify(buildFilterPatchPayload(draft)) !== JSON.stringify(buildFilterPatchPayload(saved));
  const savedSummary = document.getElementById("saved-filter-summary");
  savedSummary.textContent = "On display · " + filterSelectionLabel(savedPreset && savedPreset.name, saved.modified, saved.contentMode);
  savedSummary.hidden = false;
  document.querySelectorAll(".js-topic-preset").forEach((input) => {
    input.checked = input.value === draft.presetId;
    input.closest("label").classList.toggle("is-selected", input.checked);
  });
  document.getElementById("filter-level").value = draft.contentMode;
  document.getElementById("filter-level-note").textContent = filterModeNote(draft.contentMode);
  const changeState = document.getElementById("filter-change-state");
  changeState.textContent = state.filterDirty
    ? "Unsaved · " + filterSelectionLabel(preset && preset.name, filterPresetModified(draft, preset), draft.contentMode)
    : "All changes saved";
  changeState.classList.toggle("is-dirty", state.filterDirty);
  document.getElementById("save-filter-editor").disabled = !state.filterDirty;
  document.getElementById("cancel-filter-editor").disabled = !state.filterDirty;
  renderAdvancedFilters();
  scheduleFilterPreview();
}

function scheduleFilterPreview(keepResult = false) {
  if (!state.filterDraft) return;
  const request = ++state.previewRequest;
  window.clearTimeout(state.previewTimer);
  state.previewWaiting = false;
  const count = document.getElementById("filter-preview-count");
  const note = document.getElementById("filter-preview-note");
  const list = document.getElementById("filter-preview-stories");
  const retry = document.getElementById("retry-filter-preview");
  if (!keepResult) {
    count.textContent = "Checking recent stories…";
    note.textContent = "";
    list.hidden = true;
    list.replaceChildren();
    retry.hidden = true;
  }
  const body = JSON.stringify(buildFilterPatchPayload(state.filterDraft));
  state.previewTimer = window.setTimeout(async () => {
    try {
      const result = await apiRequest("/api/settings/filters/preview", { method: "POST", body });
      if (request !== state.previewRequest) return;
      if (!result.available) {
        state.previewWaiting = true;
        if (count.textContent !== "Waiting for feed results") count.textContent = "Waiting for feed results";
        note.textContent = "After a feed refresh, matching headlines will appear here.";
        list.hidden = true;
        retry.textContent = "Check again";
        retry.hidden = false;
        return;
      }
      const suffix = ` of ${result.total} recent ${result.total === 1 ? "story" : "stories"} matched`;
      if (count.textContent !== result.matched + suffix) {
        count.innerHTML = `<strong>${Number(result.matched)}</strong>${escapeHtml(suffix)}`;
      }
      retry.hidden = true;
      note.textContent = result.matched ? "Newest matches from enabled feeds. The rotation uses your story limit."
        : result.total ? "Try a broader preset or adjust the filtering level." : "The available feeds have no stories to check yet.";
      list.innerHTML = (result.examples || []).slice(0, 3).map((story) => `
        <li><small>${escapeHtml(story.source || "Source")}</small>${storyHeadline(story)}</li>
      `).join("");
      list.hidden = !list.children.length;
    } catch (error) {
      if (request !== state.previewRequest) return;
      count.textContent = "Preview unavailable";
      note.textContent = error.message || "Recent feed results could not be loaded.";
      list.hidden = true;
      retry.textContent = "Retry preview";
      retry.hidden = false;
    }
  }, 175);
}

function renderAdvancedFilters() {
  ensureActiveFilterSection();
  const activeSection = getActiveFilterSection();
  const defaultItems = activeSection.items.filter((item) => item.origin === "default");
  const customItems = activeSection.items.filter((item) => item.origin === "custom");
  const addValue = state.filterAddInputs[activeSection.id] || "";

  const panel = document.getElementById("advanced-filter-content");
  const active = panel.contains(document.activeElement) ? document.activeElement : null;
  const oldList = panel.querySelector(".filter-default-list");
  const scrollTop = oldList && oldList.dataset.sectionId === activeSection.id ? oldList.scrollTop : 0;
  panel.innerHTML = `
      <div class="filter-section-tabs" role="group" aria-label="Filter sections">
        ${state.filterDraft.sections.map(renderFilterSectionTab).join("")}
      </div>

      <section class="filter-section-card">
        <div class="filter-section-copy">
          <h3>${escapeHtml(activeSection.label)}</h3>
          <p class="filter-section-description">${escapeHtml(activeSection.description || "")}</p>
          ${activeSection.balancedNote ? `<div class="filter-note">${escapeHtml(activeSection.balancedNote)}</div>` : ""}
        </div>

        <div class="filter-section-layout">
          <div class="filter-default-panel">
            <div class="filter-subhead-row">
              <strong>Default rules</strong>
              <span>${countEnabledDefaults(activeSection)} active</span>
            </div>
            <div class="filter-default-list" data-section-id="${escapeHtml(activeSection.id)}">
              ${defaultItems.map((item) => renderFilterDefaultItem(activeSection.id, item)).join("")}
            </div>
          </div>

          <div class="filter-custom-panel">
            <div class="filter-subhead-row">
              <strong>Custom rules</strong>
              <span>${customItems.length}</span>
            </div>
            ${customItems.length ? `
              <div class="filter-custom-list">
                ${customItems.map((item) => renderFilterCustomItem(activeSection.id, item)).join("")}
              </div>
            ` : '<div class="inspection-empty">No custom terms added for this section.</div>'}
            <div class="filter-add-row">
              <input
                class="js-filter-add-input" aria-label="New custom rule"
                data-section-id="${escapeHtml(activeSection.id)}"
                type="text"
                value="${escapeHtml(addValue)}"
                placeholder="${escapeHtml(filterAddPlaceholder(activeSection.id))}"
              >
              <button class="action-button secondary small js-filter-add-button" type="button" data-section-id="${escapeHtml(activeSection.id)}">Add</button>
            </div>
          </div>
        </div>
      </section>
      <div class="rule-actions">
        <button id="reset-filter-section" class="action-button secondary small" type="button">Reset section</button>
        <button id="reset-all-filters" class="action-button secondary small" type="button">${state.filterDraft.presetId ? "Restore preset defaults" : "Reset all rules"}</button>
      </div>

  `;
  panel.querySelector(".filter-default-list").scrollTop = scrollTop;
  if (active) {
    const controls = Array.from(panel.querySelectorAll("button, input"));
    const replacement = controls.find((control) => {
      if (active.id) return control.id === active.id;
      const roleClass = Array.from(active.classList).find((name) => name.startsWith("js-"));
      return roleClass && control.classList.contains(roleClass)
        && ["value", "sectionId"].every((key) => control.dataset[key] === active.dataset[key]);
    });
    if (replacement) replacement.focus({ preventScroll: true });
    else panel.querySelector(".js-filter-add-input").focus({ preventScroll: true });
  }
}

function renderFilterSectionTab(section) {
  const active = section.id === state.filterActiveSection;
  return `
    <button
      type="button"
      class="filter-section-tab ${active ? "is-active" : ""} js-filter-section-tab"
      data-section-id="${escapeHtml(section.id)}"
      aria-pressed="${active ? "true" : "false"}"
    >
      <span>${escapeHtml(section.label)}</span>
      <span class="filter-section-tab-count">${countEnabledItems(section)}</span>
    </button>
  `;
}

function renderFilterDefaultItem(sectionID, item) {
  return `
    <label class="filter-toggle-row">
      <span class="filter-toggle-copy">
        <span class="filter-item-value">${escapeHtml(item.value)}</span>
        ${item.softSkippedInBalanced ? '<span class="filter-item-meta">Skipped in Balanced mode</span>' : ""}
      </span>
      <input
        class="js-filter-default-toggle"
        data-section-id="${escapeHtml(sectionID)}"
        data-value="${escapeHtml(item.value)}"
        type="checkbox"
        ${item.enabled ? "checked" : ""}
      >
    </label>
  `;
}

function renderFilterCustomItem(sectionID, item) {
  return `
    <div class="filter-custom-item">
      <div class="filter-custom-copy">
        <div class="filter-item-value">${escapeHtml(item.value)}</div>

      </div>
      <button
        class="action-button secondary small js-filter-remove-custom"
        type="button"
        data-section-id="${escapeHtml(sectionID)}"
        data-value="${escapeHtml(item.value)}"
      >
        Remove
      </button>
    </div>
  `;
}

function handleFilterEditorClick(event) {
  if (event.target.closest("#retry-filter-editor")) {
    void openFilterEditor();
    return;
  }
  if (event.target.closest("#retry-filter-preview")) {
    scheduleFilterPreview();
    return;
  }

  const sectionButton = event.target.closest(".js-filter-section-tab");
  if (sectionButton) {
    state.filterActiveSection = sectionButton.dataset.sectionId;
    renderAdvancedFilters();
    return;
  }

  const addButton = event.target.closest(".js-filter-add-button");
  if (addButton) {
    addCustomFilterTerm(addButton.getAttribute("data-section-id") || "");
    return;
  }

  const removeButton = event.target.closest(".js-filter-remove-custom");
  if (removeButton) {
    removeCustomFilterTerm(
      removeButton.getAttribute("data-section-id") || "",
      removeButton.getAttribute("data-value") || ""
    );
    return;
  }

  if (event.target.closest("#reset-filter-section")) {
    resetActiveFilterSection();
    return;
  }

  if (event.target.closest("#reset-all-filters")) {
    resetAllFilterSections();
    return;
  }

  if (event.target.closest("#cancel-filter-editor")) {
    discardFilterEdits();
    return;
  }

  const saveButton = event.target.closest("#save-filter-editor");
  if (saveButton) {
    void saveFilterEditor();
  }
}

function handleFilterEditorChange(event) {
  if (event.target.matches(".js-topic-preset")) {
    selectTopicPreset(event.target.value);
    return;
  }
  if (event.target.id === "filter-level") {
    updateDraftContentMode(event.target.value);
    return;
  }
  const toggle = event.target.closest(".js-filter-default-toggle");
  if (!toggle) {
    return;
  }

  const sectionID = toggle.getAttribute("data-section-id") || "";
  const value = toggle.getAttribute("data-value") || "";
  const item = findFilterItem(sectionID, value, "default");
  if (!item) {
    return;
  }

  item.enabled = toggle.checked;
  renderFilterEditor();
}

function handleFilterEditorInput(event) {
  const input = event.target.closest(".js-filter-add-input");
  if (!input) {
    return;
  }

  const sectionID = input.getAttribute("data-section-id") || "";
  state.filterAddInputs[sectionID] = input.value;
}

function handleFilterEditorKeydown(event) {
  const input = event.target.closest(".js-filter-add-input");
  if (!input || event.key !== "Enter") {
    return;
  }

  event.preventDefault();
  addCustomFilterTerm(input.getAttribute("data-section-id") || "");
}

function updateDraftContentMode(mode) {
  if (!state.filterDraft || (mode !== "strict" && mode !== "balanced" && mode !== "none")) {
    return;
  }
  if (state.filterDraft.contentMode === mode) {
    return;
  }

  state.filterDraft.contentMode = mode;
  renderFilterEditor();
}

function addCustomFilterTerm(sectionID) {
  const section = findFilterSection(sectionID);
  if (!section) {
    return;
  }

  const input = els.filterEditorContent.querySelector(`.js-filter-add-input[data-section-id="${cssEscape(sectionID)}"]`);
  const rawValue = input ? input.value : (state.filterAddInputs[sectionID] || "");
  const value = collapseWhitespace(rawValue);
  const normalized = normalizeTermValue(value);

  if (!normalized) {
    showNotice("Enter a term before adding it.", "error");
    return;
  }

  if (findFilterItem(sectionID, value, "custom")) {
    showNotice("That custom term is already in this section.", "error");
    return;
  }

  const defaultItem = findFilterItem(sectionID, value, "default");
  if (defaultItem && defaultItem.enabled) {
    showNotice("That term is already enabled as a shipped default.", "error");
    return;
  }

  section.items.push({
    value,
    origin: "custom",
    enabled: true,
    softSkippedInBalanced: false
  });
  state.filterAddInputs[sectionID] = "";
  renderFilterEditor();

  const nextInput = els.filterEditorContent.querySelector(`.js-filter-add-input[data-section-id="${cssEscape(sectionID)}"]`);
  if (nextInput) {
    nextInput.focus();
  }
}

function removeCustomFilterTerm(sectionID, value) {
  const section = findFilterSection(sectionID);
  if (!section) {
    return;
  }

  const target = normalizeTermValue(value);
  section.items = section.items.filter((item) => !(item.origin === "custom" && normalizeTermValue(item.value) === target));
  renderFilterEditor();
}

function restoreSectionRules(section) {
  const preset = state.filterEditor.presets.find((option) => option.id === state.filterDraft.presetId);
  const topics = preset && new Set(preset.requiredTerms.map(normalizeTermValue));
  section.items = section.items.filter((item) => item.origin === "default");
  for (const item of section.items) {
    item.enabled = section.id !== "requiredTerms" || !topics || topics.has(normalizeTermValue(item.value));
  }
  state.filterAddInputs[section.id] = "";
}

function resetActiveFilterSection() {
  restoreSectionRules(getActiveFilterSection());
  renderFilterEditor();
}

function resetAllFilterSections() {
  state.filterDraft.sections.forEach(restoreSectionRules);
  if (state.filterDraft.presetId) state.filterDraft.contentMode = "strict";
  renderFilterEditor();
}

async function saveFilterEditor() {
  if (!state.filterDirty || state.filterSaving) return;
  state.filterSaving = true;
  const workspace = document.getElementById("filter-workspace");
  workspace.disabled = true;
  const changeState = document.getElementById("filter-change-state");
  changeState.textContent = "Saving filters…";
  try {
    const response = await apiRequest("/api/settings/filters", {
      method: "PATCH",
      body: JSON.stringify(buildFilterPatchPayload(state.filterDraft))
    });
    state.filterEditor = response;
    state.filterDraft = cloneValue(response);
    state.filterAddInputs = {};
    renderFilterEditor();
    showNotice("Filters saved. Refresh queued.", "success");
    await loadAll();
  } catch (error) {
    changeState.textContent = "Save failed. Your edits are still here.";
    showNotice(error.message || "Could not save filters.", "error");
  } finally {
    state.filterSaving = false;
    workspace.disabled = false;
  }
}

function buildFilterPatchPayload(draft) {
  return {
    presetId: draft.presetId || undefined,
    contentMode: draft.contentMode || "strict",
    sections: draft.sections.map((section) => ({
      id: section.id,
      customAdds: section.items.filter((item) => item.origin === "custom").map((item) => item.value),
      removedDefaults: section.items
        .filter((item) => item.origin === "default" && !item.enabled)
        .map((item) => item.value)
    }))
  };
}

function ensureActiveFilterSection() {
  if (!state.filterDraft || !Array.isArray(state.filterDraft.sections) || !state.filterDraft.sections.length) {
    state.filterActiveSection = "";
    return;
  }

  const hasActive = state.filterDraft.sections.some((section) => section.id === state.filterActiveSection);
  if (!hasActive) {
    state.filterActiveSection = state.filterDraft.sections[0].id;
  }
}

function getActiveFilterSection() {
  const section = findFilterSection(state.filterActiveSection);
  if (section) {
    return section;
  }
  return state.filterDraft && state.filterDraft.sections && state.filterDraft.sections.length ? state.filterDraft.sections[0] : null;
}

function findFilterSection(sectionID) {
  if (!state.filterDraft || !Array.isArray(state.filterDraft.sections)) {
    return null;
  }
  for (let i = 0; i < state.filterDraft.sections.length; i += 1) {
    if (state.filterDraft.sections[i].id === sectionID) {
      return state.filterDraft.sections[i];
    }
  }
  return null;
}

function findFilterItem(sectionID, value, origin) {
  const section = findFilterSection(sectionID);
  if (!section || !Array.isArray(section.items)) {
    return null;
  }

  const target = normalizeTermValue(value);
  for (let i = 0; i < section.items.length; i += 1) {
    if (section.items[i].origin !== origin) {
      continue;
    }
    if (normalizeTermValue(section.items[i].value) === target) {
      return section.items[i];
    }
  }
  return null;
}

function countEnabledItems(section) {
  if (!section || !Array.isArray(section.items)) {
    return 0;
  }
  let count = 0;
  for (let i = 0; i < section.items.length; i += 1) {
    if (section.items[i].enabled) {
      count += 1;
    }
  }
  return count;
}

function countEnabledDefaults(section) {
  if (!section || !Array.isArray(section.items)) {
    return 0;
  }
  let count = 0;
  for (let i = 0; i < section.items.length; i += 1) {
    if (section.items[i].origin === "default" && section.items[i].enabled) {
      count += 1;
    }
  }
  return count;
}

function filterModeNote(mode) {
  if (mode === "none") {
    return "Shows stories from enabled feeds regardless of topic. Stories you hide stay hidden.";
  }
  if (mode === "balanced") {
    return "Blocks political and regulatory coverage while allowing some entertainment-related tech stories.";
  }
  return "Uses all active rules to keep the display focused on technology.";
}

function filterAddPlaceholder(sectionID) {
  switch (sectionID) {
    case "requiredTerms":
      return "Add a required tech topic";
    case "blockedNames":
      return "Add a blocked name";
    case "blockedUrlTerms":
      return "Add a URL fragment like /policy/";
    case "categoryBlockTerms":
      return "Add a blocked feed category";
    default:
      return "Add a blocked topic";
  }
}

function renderSelectOptions(value, options) {
  return options.map((option) => {
    const selected = option[0] === value ? "selected" : "";
    return `<option value="${escapeHtml(option[0])}" ${selected}>${escapeHtml(option[1])}</option>`;
  }).join("");
}

function renderEmptyState(message) {
  return `<div class="empty-state">${escapeHtml(message)}</div>`;
}

function storyInspectionKey(sourceID, bucket, story) {
  return [sourceID || "", bucket || "", story.id || story.url || story.title || "story"].join("|");
}

function inspectionTabForSource(sourceID, inspection) {
  const saved = state.inspectionTabs[sourceID];
  if (saved === "blocked" || saved === "accepted") {
    return saved;
  }

  if (Number(inspection && inspection.blockedCount) > 0) {
    return "blocked";
  }
  return "accepted";
}

function isAllowedOverride(url) {
  if (!url || !state.settings || !Array.isArray(state.settings.allowedArticleURLs)) {
    return false;
  }
  return state.settings.allowedArticleURLs.indexOf(url) >= 0;
}

function canAllowStory(story) {
  if (!story || !story.url) {
    return false;
  }

  const reason = String(story.reason || "");
  if (!reason) {
    return false;
  }

  return !reason.startsWith("Outside ") && reason !== "Hidden manually" && reason !== "Missing required article fields";
}

function pruneSourceInspectionState() {
  if (!state.settings || !Array.isArray(state.settings.sources)) {
    return;
  }

  const validIDs = {};
  for (let i = 0; i < state.settings.sources.length; i += 1) {
    validIDs[state.settings.sources[i].id] = true;
  }

  Object.keys(state.expandedSourceIds).forEach((sourceID) => {
    if (!validIDs[sourceID]) {
      delete state.expandedSourceIds[sourceID];
    }
  });

  Object.keys(state.sourceInspections).forEach((sourceID) => {
    if (!validIDs[sourceID]) {
      delete state.sourceInspections[sourceID];
    }
  });

  Object.keys(state.sourceInspectionLoads).forEach((sourceID) => {
    if (!validIDs[sourceID]) {
      delete state.sourceInspectionLoads[sourceID];
    }
  });

  Object.keys(state.expandedStoryKeys).forEach((storyKey) => {
    const sourceID = storyKey.split("|", 1)[0];
    if (!validIDs[sourceID]) {
      delete state.expandedStoryKeys[storyKey];
    }
  });

  Object.keys(state.inspectionTabs).forEach((sourceID) => {
    if (!validIDs[sourceID]) {
      delete state.inspectionTabs[sourceID];
    }
  });
}

async function refreshOpenSourceInspections() {
  const openIDs = Object.keys(state.expandedSourceIds).filter((sourceID) => state.expandedSourceIds[sourceID]);
  if (!openIDs.length) {
    return;
  }

  await Promise.all(openIDs.map((sourceID) => loadSourceInspection(sourceID, false)));
}

async function loadSourceInspection(sourceID, showLoadingState) {
  if (showLoadingState) {
    state.sourceInspectionLoads[sourceID] = true;
    renderSources(state.settings ? state.settings.sources || [] : []);
  }

  try {
    const inspection = await apiRequest(`/api/settings/source-inspection/${encodeURIComponent(sourceID)}`);
    state.sourceInspections[sourceID] = inspection;
  } catch (error) {
    showNotice(error.message || "Could not load source details.", "error");
  } finally {
    delete state.sourceInspectionLoads[sourceID];
    renderSources(state.settings ? state.settings.sources || [] : []);
  }
}

function shouldPausePolling() {
  if (state.addSourceModalOpen) {
    return true;
  }
  if (els.filterEditorContent.contains(document.activeElement)) return false;
  return Boolean(document.querySelector("input:focus, select:focus, textarea:focus"));
}

function showNotice(message, kind) {
  window.clearTimeout(state.noticeTimer);
  els.notice.hidden = false;
  els.notice.className = `notice ${kind || ""}`.trim();
  els.notice.textContent = message;
  state.noticeTimer = window.setTimeout(() => {
    els.notice.hidden = true;
  }, 4000);
}

async function apiRequest(url, options) {
  const init = Object.assign({ cache: "no-store" }, options || {});
  init.headers = Object.assign({ "Content-Type": "application/json" }, init.headers || {});
  const response = await fetch(`${url}${url.indexOf("?") >= 0 ? "&" : "?"}ts=${Date.now()}`, init);
  const text = await response.text();
  let payload = {};
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch (_) {
      payload = {};
    }
  }

  if (!response.ok) {
    throw new Error(payload.error || `Request failed with HTTP ${response.status}`);
  }
  return payload;
}

function hasDate(value) {
  return Boolean(value && !String(value).startsWith("0001-") && !Number.isNaN(new Date(value).getTime()));
}

function shortDate(value) {
  if (!hasDate(value)) return "Unknown";
  return new Date(value).toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
}

function formatDate(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "Unknown";
  }
  return date.toLocaleString();
}

function formatContentModeLabel(mode) {
  if (mode === "balanced") {
    return "Balanced";
  }
  if (mode === "none") {
    return "No Filter";
  }
  return "Strict";
}

function collapseWhitespace(value) {
  return String(value || "").trim().replace(/\s+/g, " ");
}

function normalizeTermValue(value) {
  return collapseWhitespace(value).toLowerCase();
}

function cloneValue(value) {
  return JSON.parse(JSON.stringify(value));
}

function cssEscape(value) {
  if (window.CSS && typeof window.CSS.escape === "function") {
    return window.CSS.escape(value);
  }
  return String(value).replace(/["\\]/g, "\\$&");
}

function escapeHtml(value) {
  return String(value)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}
