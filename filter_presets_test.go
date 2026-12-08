package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFilterPresetCompatibilityAndPersistence(t *testing.T) {
	defaults := defaultFilterConfig()
	allTerms := normalizedStringSet(defaults.RequiredTerms)
	for _, preset := range filterPresets {
		seen := make(map[string]bool)
		for _, term := range preset.RequiredTerms {
			if !containsNormalizedString(allTerms, term) || seen[term] {
				t.Fatalf("%s has an unknown or duplicate default term: %q", preset.ID, term)
			}
			seen[term] = true
		}

		cfg := defaultConfig()
		if err := applyFilterPatch(&cfg, filterEditorPatchRequest{PresetID: &preset.ID}); err != nil {
			t.Fatal(err)
		}
		if cfg.FilterPreset != preset.ID || filterPresetModified(cfg) {
			t.Fatalf("%s baseline was not applied", preset.ID)
		}
	}

	old := defaultConfig()
	old.FilterPreset = ""
	old.ContentMode = contentModeNone
	old.normalize()
	if old.FilterPreset != "" || old.ContentMode != contentModeNone {
		t.Fatal("a legacy No Filter configuration was attributed to a stock preset")
	}
	old.ContentMode = contentModeStrict
	old.Filters.BlockedNames = append(old.Filters.BlockedNames, "Example Person")
	old.Filters.RequiredTerms = []string{"existing subject"}
	old.normalize()
	if old.FilterPreset != "" || !slices.Equal(old.Filters.RequiredTerms, []string{"existing subject"}) {
		t.Fatal("hand-edited legacy rules were lost or labelled as stock")
	}

	id := "pc-home-lab"
	if err := applyFilterPatch(&old, filterEditorPatchRequest{PresetID: &id}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(old.Filters.BlockedNames, "Example Person") || !filterPresetModified(old) {
		t.Fatal("selecting a stock preset should preserve a custom block list and mark it modified")
	}
	// A pre-preset client can continue PATCHing just the mode.
	if err := applyFilterPatch(&old, filterEditorPatchRequest{ContentMode: contentModeBalanced}); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	if err := SaveConfigAtomic(path, old); err != nil {
		t.Fatal(err)
	}
	saved, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	resp := buildFilterEditorResponse(saved)
	if resp.PresetID != id || resp.ContentMode != contentModeBalanced || !resp.Modified || len(resp.Presets) != 4 {
		t.Fatalf("unexpected saved selection %q, mode %q, modified %t", resp.PresetID, resp.ContentMode, resp.Modified)
	}

	old = defaultConfig()
	old.FilterPreset = ""
	old.normalize()
	if old.FilterPreset != "everyday" || filterPresetModified(old) {
		t.Fatal("the stock legacy Strict settings should be recognised as Everyday")
	}
}

func TestDraftPreviewReevaluatesActualStories(t *testing.T) {
	now := time.Now().UTC()
	story := func(url, title string, hours int) SourceStory {
		return SourceStory{URL: "https://example.org/" + url, Title: title, PublishedAt: now.Add(time.Duration(hours) * time.Hour)}
	}
	cfg := defaultConfig()
	cfg.HiddenArticleURLs = []string{"https://example.org/hidden"}
	cfg.AllowedArticleURLs = []string{"https://example.org/allowed"}
	cfg.Sources = []SourceConfig{
		{ID: "limited", Name: "Limited", Enabled: true, AllowTerms: []string{"laptop"}},
		{ID: "regular", Name: "Regular", Enabled: true},
		{ID: "unfiltered", Name: "Unfiltered", Enabled: true, ContentModeOverride: contentModeNone},
		{ID: "off", Name: "Off", Enabled: false},
	}
	id := "pc-home-lab"
	if err := applyFilterPatch(&cfg, filterEditorPatchRequest{PresetID: &id}); err != nil {
		t.Fatal(err)
	}
	inspections := map[string]SourceInspection{
		"limited": {UpdatedAt: now, Accepted: []SourceStory{story("duplicate", "Router setup", 1), story("source-gate", "Another router", 2)}},
		"regular": {UpdatedAt: now, Blocked: []SourceStory{
			story("duplicate?utm_source=feed", "Router setup", 1), story("allowed", "A favourite", 4),
			story("hidden", "Laptop guide", 6), story("blocked", "Government router policy", 7),
			story("unrelated", "Meadow", 8), story("ssd", "SSD guide", 2),
		}},
		"unfiltered": {UpdatedAt: now, Blocked: []SourceStory{story("local-mode", "Meadow photos", 3)}},
		"off":        {UpdatedAt: now, Accepted: []SourceStory{story("ignored", "A laptop", 9)}},
	}
	got := previewInspections(cfg, inspections)
	if !got.Available || got.Total != 8 || got.Matched != 4 || len(got.Examples) != 3 {
		t.Fatalf("unexpected preview %#v", got)
	}
	for i, want := range []string{"A favourite", "Meadow photos", "SSD guide"} {
		if got.Examples[i].Title != want {
			t.Fatalf("example %d = %q, want %q", i, got.Examples[i].Title, want)
		}
	}
	got = previewInspections(cfg, nil)
	if got.Available || got.Total != 0 || got.Examples == nil {
		t.Fatalf("unexpected no-capture result %#v", got)
	}
	got = previewInspections(cfg, map[string]SourceInspection{"regular": {UpdatedAt: now}})
	if !got.Available || got.Total != 0 || got.Examples == nil {
		t.Fatalf("empty fetch result %#v", got)
	}
}

func TestFilterPreviewHTTPDoesNotCommit(t *testing.T) {
	cfg := defaultConfig()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := SaveConfigAtomic(path, cfg); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	app := App{cfg: cfg, configPath: path, refreshQueue: make(chan string, 1)}
	handler := app.routes()
	send := func(method, path, remote, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = remote
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	preview := "/api/settings/filters/preview"
	loopback := "127.0.0.1:1234"
	for _, tc := range []struct {
		m, addr, body string
		code          int
	}{
		{http.MethodPost, "192.168.0.2:1234", `{}`, 403},
		{http.MethodGet, loopback, "", 405},
		{http.MethodPost, loopback, `{"presetId":"other"}`, 400},
		{http.MethodPost, loopback, `{"sections":[{"id":"other"}]}`, 400},
		{http.MethodPost, loopback, `{"presetId":"pc-home-lab"}`, 200},
	} {
		if w := send(tc.m, preview, tc.addr, tc.body); w.Code != tc.code {
			t.Fatalf("%s %s returned %d, want %d: %s", tc.m, tc.body, w.Code, tc.code, w.Body.String())
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || app.cfg.FilterPreset != "everyday" || len(app.refreshQueue) > 0 {
		t.Fatal("preview mutated disk, settings, or refresh queue")
	}
	w := send(http.MethodPatch, "/api/settings/filters", loopback, `{"presetId":"phones-gadgets"}`)
	if w.Code != 200 {
		t.Fatalf("save failed: %s", w.Body.String())
	}
	var editor filterEditorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &editor); err != nil {
		t.Fatal(err)
	}
	if editor.PresetID != "phones-gadgets" || editor.Modified || len(app.refreshQueue) != 1 {
		t.Fatal("save did not commit the exact previewable draft")
	}
	saved, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.FilterPreset != editor.PresetID {
		t.Fatal("saved preset not persisted")
	}
	overview := app.buildSettingsResponseLocked()
	if overview.FilterPresetName != "Phones & gadgets" || overview.FilterPresetModified {
		t.Fatalf("overview reported %q", overview.FilterPresetName)
	}
}

func TestSavingPresetPrunesFallbackAndSupersedesOldRefresh(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			close(started)
			<-release
		case 2:
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, `<rss version="2.0"><channel><title>Test</title><item>
			<title>Meadow flowers</title><link>https://example.org/meadow</link>
			<pubDate>Mon, 07 Dec 2026 18:00:00 +0000</pubDate><enclosure url="https://example.org/p.jpg" type="image/jpeg" />
			</item></channel></rss>`)
	}))
	defer server.Close()

	dir := t.TempDir()
	cfg := defaultConfig()
	cfg.ContentMode = contentModeNone
	cfg.Sources = []SourceConfig{{ID: "test", Name: "Test", Enabled: true, URL: server.URL, Type: "rss"}}
	a, err := NewApp(cfg, filepath.Join(dir, "config.json"), dir, dir, filepath.Join(dir, "cache.json"), "", log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	oldStories := []Article{
		{Source: "Test", Title: "Meadow flowers", URL: "https://example.org/meadow", PublishedAt: time.Now()},
		{Source: "Test", Title: "SSD guide", URL: "https://example.org/ssd", PublishedAt: time.Now()},
	}
	a.articles = oldStories
	if err = a.saveCache(oldStories); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() { a.runRefresh("test"); close(done) }()
	<-started
	r := httptest.NewRequest(http.MethodPatch, "/api/settings/filters", strings.NewReader(`{"presetId":"pc-home-lab"}`))
	r.RemoteAddr = "127.0.0.1:1234"
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	close(release)
	<-done
	if w.Code != 200 {
		t.Fatalf("save failed %d: %s", w.Code, w.Body.String())
	}
	assertSSD := func() {
		t.Helper()
		if len(a.articles) != 1 || a.articles[0].Title != "SSD guide" {
			t.Fatalf("ineligible or missing fallback: %#v", a.articles)
		}
	}
	assertSSD() // The old-config fetch must not put the meadow story back.
	a.runRefresh("network failure")
	assertSSD()
	if a.lastRefreshError == "" {
		t.Fatal("network failure was not reported")
	}

	// Even an old cache copied beside a fresh installation obeys its saved preset.
	if err = a.saveCache(oldStories); err != nil {
		t.Fatal(err)
	}
	if err = a.loadCache(); err != nil {
		t.Fatal(err)
	}
	assertSSD()
	a.runRefresh("successful zero-match fetch")
	if len(a.articles) != 0 || a.lastRefreshError != "" {
		t.Fatalf("empty result treated as a failure or replaced with stale stories")
	}
	if a.sourceStatus["test"].Error != "" {
		t.Fatal("healthy zero-match feed flagged as broken")
	}
	if err = a.loadCache(); err != nil {
		t.Fatal(err)
	}
	if len(a.articles) != 0 {
		t.Fatal("restart restored stories excluded by the saved preset")
	}
}
