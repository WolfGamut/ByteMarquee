const state = {
  articles: [],
  index: 0,
  displayMs: 60000,
  pageReloadMs: 60 * 60 * 1000,
  deadline: 0,
  progressFrame: 0,
  pollTimer: 0,
  reloadTimer: 0,
  sessionStartedAt: 0,
  swapTimer: 0
};

const els = {};

window.addEventListener("DOMContentLoaded", () => {
  els.card = document.getElementById("story-card");
  els.imageShell = document.getElementById("image-shell");
  els.image = document.getElementById("story-image");
  els.sourceBadge = document.getElementById("source-badge");
  els.count = document.getElementById("story-count");
  els.title = document.getElementById("story-title");
  els.summary = document.getElementById("story-summary");
  els.empty = document.getElementById("empty-state");
  els.progress = document.getElementById("progress-bar");
  els.prev = document.getElementById("nav-prev");
  els.next = document.getElementById("nav-next");

  els.prev.addEventListener("click", () => move(-1));
  els.next.addEventListener("click", () => move(1));

  state.sessionStartedAt = Date.now();
  schedulePageReload();

  document.addEventListener("keydown", (event) => {
    if (event.key === "ArrowLeft") {
      move(-1);
    } else if (event.key === "ArrowRight") {
      move(1);
    }
  });
  document.addEventListener("visibilitychange", handleVisibilityChange);

  void boot();
});

async function boot() {
  await loadArticles(true);
  state.pollTimer = window.setInterval(() => {
    void loadArticles(false);
  }, 5 * 60 * 1000);
}

async function loadArticles(initial) {
  try {
    const response = await fetch(`/api/articles?ts=${Date.now()}`, { cache: "no-store" });
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`);
    }

    const payload = await response.json();
    const nextArticles = Array.isArray(payload.articles) ? payload.articles : [];
    state.displayMs = Math.max(5000, Number(payload.displaySeconds || 60) * 1000);

    if (!nextArticles.length) {
      state.articles = [];
      renderEmpty();
      return;
    }

    const currentArticle = state.articles[state.index] || null;
    const currentId = currentArticle ? currentArticle.id : "";
    state.articles = nextArticles;
    const preservedIndex = currentId ? nextArticles.findIndex((article) => article.id === currentId) : -1;
    state.index = preservedIndex >= 0 ? preservedIndex : Math.min(state.index, nextArticles.length - 1);

    renderArticle(initial);
    restartRotation();
  } catch (_) {
    if (!state.articles.length) {
      renderEmpty();
    }
  }
}

function renderEmpty() {
  cancelAnimationFrame(state.progressFrame);
  els.card.hidden = true;
  els.empty.hidden = false;
  els.progress.style.transform = "scaleX(0)";
}

function renderArticle(initial) {
  if (!state.articles.length) {
    renderEmpty();
    return;
  }

  const article = state.articles[state.index];
  els.card.hidden = false;
  els.empty.hidden = true;

  clearTimeout(state.swapTimer);
  if (!initial) {
    els.card.classList.add("is-swapping");
  }

  state.swapTimer = window.setTimeout(() => {
    const hasImage = Boolean(article.image);
    els.imageShell.classList.toggle("no-image", !hasImage);
    els.image.hidden = !hasImage;
    if (hasImage) {
      els.image.src = article.image;
      els.image.alt = article.title;
    } else {
      els.image.removeAttribute("src");
      els.image.alt = "";
    }

    els.sourceBadge.textContent = article.source || "Source";
    els.count.textContent = `${state.index + 1} / ${state.articles.length}`;
    els.title.textContent = article.title || "Untitled story";
    els.summary.textContent = article.summary || "";
    els.card.classList.remove("is-loading", "is-swapping");
  }, initial ? 0 : 120);
}

function move(delta) {
  if (!state.articles.length) {
    return;
  }

  state.index = (state.index + delta + state.articles.length) % state.articles.length;
  renderArticle(false);
  restartRotation();
}

function restartRotation() {
  state.deadline = performance.now() + state.displayMs;
  cancelAnimationFrame(state.progressFrame);
  tickProgress();
}

function tickProgress() {
  if (!state.articles.length) {
    els.progress.style.transform = "scaleX(0)";
    return;
  }

  const remaining = Math.max(0, state.deadline - performance.now());
  const progress = 1 - remaining / state.displayMs;
  els.progress.style.transform = `scaleX(${progress.toFixed(4)})`;

  if (remaining <= 0) {
    state.index = (state.index + 1) % state.articles.length;
    renderArticle(false);
    state.deadline = performance.now() + state.displayMs;
  }

  state.progressFrame = requestAnimationFrame(tickProgress);
}

function schedulePageReload() {
  clearTimeout(state.reloadTimer);
  const elapsed = Date.now() - state.sessionStartedAt;
  const remaining = Math.max(1000, state.pageReloadMs - elapsed);
  state.reloadTimer = window.setTimeout(forcePageReload, remaining);
}

function handleVisibilityChange() {
  if (document.visibilityState !== "visible") {
    return;
  }

  if (Date.now() - state.sessionStartedAt >= state.pageReloadMs) {
    forcePageReload();
    return;
  }

  schedulePageReload();
}

function forcePageReload() {
  const nextURL = new URL(window.location.href);
  nextURL.searchParams.set("ts", String(Date.now()));
  window.location.replace(nextURL.toString());
}
