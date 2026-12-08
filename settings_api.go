package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	neturl "net/url"
	"sort"
	"strings"
)

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	a.mu.RLock()
	resp := a.buildSettingsResponseLocked()
	a.mu.RUnlock()
	writeJSON(w, resp)
}

func (a *App) handleSettingsSourceTest(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req sourceTestRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	candidate, err := buildCandidateSource(req.Name, req.URL, req.Type)
	if err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	a.mu.RLock()
	worker := a.feedWorkerLocked()
	a.mu.RUnlock()
	articles, status, _, parsed, err := worker.fetchSourcePreview(candidate)
	if err != nil {
		writeJSONWithStatus(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	preview := articles
	if len(preview) > 5 {
		preview = preview[:5]
	}
	displayName := firstNonEmpty(strings.TrimSpace(req.Name), parsed.FeedTitle, candidate.Name)
	for i := range preview {
		preview[i].Source = displayName
	}

	writeJSON(w, sourceTestResponse{
		Name:          displayName,
		URL:           candidate.URL,
		DetectedType:  firstNonEmpty(parsed.DetectedType, candidate.Type),
		FeedTitle:     parsed.FeedTitle,
		FetchedCount:  status.FetchedCount,
		AcceptedCount: status.AcceptedCount,
		LastChecked:   nowUTC(),
		Preview:       preview,
	})
}

func (a *App) handleSettingsSources(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req sourceCreateRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	candidate, err := buildCandidateSource(req.Name, req.URL, req.Type)
	if err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if err := a.mutateConfig(func(cfg *Config) error {
		cfg.Sources = append(cfg.Sources, candidate)
		return nil
	}, false, true); err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, map[string]string{"status": "created"})
}

func (a *App) handleSettingsSourceInspection(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sourceID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/settings/source-inspection/"), "/")
	if sourceID == "" {
		http.NotFound(w, r)
		return
	}

	a.mu.RLock()
	defer a.mu.RUnlock()

	for _, src := range a.cfg.Sources {
		if src.ID != sourceID {
			continue
		}
		if inspect, ok := a.sourceInspections[sourceID]; ok {
			writeJSON(w, inspect)
			return
		}
		writeJSON(w, emptySourceInspection(src))
		return
	}

	http.Error(w, "source not found", http.StatusNotFound)
}

func (a *App) handleSettingsSourceByID(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}

	sourceID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/settings/sources/"), "/")
	if sourceID == "" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodPatch:
		var req sourcePatchRequest
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		pruneNow := req.ContentModeOverride != nil || (req.Enabled != nil && !*req.Enabled)

		err := a.mutateConfig(func(cfg *Config) error {
			idx := findSourceIndexByID(cfg.Sources, sourceID)
			if idx < 0 {
				return errors.New("source not found")
			}

			source := &cfg.Sources[idx]
			if req.Name != nil {
				if source.BuiltIn && strings.TrimSpace(*req.Name) != source.Name {
					return errors.New("built-in source names cannot be changed")
				}
				if !source.BuiltIn {
					source.Name = strings.TrimSpace(*req.Name)
				}
			}
			if req.URL != nil {
				if strings.TrimSpace(*req.URL) == "" {
					return errors.New("source URL cannot be empty")
				}
				if _, err := neturl.ParseRequestURI(strings.TrimSpace(*req.URL)); err != nil {
					return errors.New("source URL must be a valid absolute URL")
				}
				source.URL = strings.TrimSpace(*req.URL)
			}
			if req.Type != nil {
				normalized := normalizeSourceType(*req.Type)
				if normalized == "" {
					return errors.New("source type must be auto, rss, or atom")
				}
				source.Type = normalized
			}
			if req.Enabled != nil {
				source.Enabled = *req.Enabled
			}
			if req.ContentModeOverride != nil {
				normalized := normalizeContentMode(*req.ContentModeOverride, true)
				if normalized == "" {
					return errors.New("contentModeOverride must be default, strict, balanced, or none")
				}
				source.ContentModeOverride = normalized
			}

			return nil
		}, pruneNow, true)
		if err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, map[string]string{"status": "updated"})
	case http.MethodDelete:
		err := a.mutateConfig(func(cfg *Config) error {
			idx := findSourceIndexByID(cfg.Sources, sourceID)
			if idx < 0 {
				return errors.New("source not found")
			}
			if cfg.Sources[idx].BuiltIn {
				return errors.New("built-in sources cannot be deleted")
			}
			cfg.Sources = append(cfg.Sources[:idx], cfg.Sources[idx+1:]...)
			return nil
		}, true, true)
		if err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, map[string]string{"status": "deleted"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *App) handleSettingsContent(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req contentPatchRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	err := a.mutateConfig(func(cfg *Config) error {
		mode := normalizeContentMode(req.ContentMode, false)
		if mode == "" {
			return errors.New("contentMode must be strict, balanced, or none")
		}
		cfg.ContentMode = mode
		return nil
	}, true, true)
	if err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, map[string]string{"status": "updated"})
}

func (a *App) handleSettingsFilters(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}

	switch r.Method {
	case http.MethodGet:
		a.mu.RLock()
		resp := buildFilterEditorResponse(a.cfg)
		a.mu.RUnlock()
		writeJSON(w, resp)
	case http.MethodPatch:
		var req filterEditorPatchRequest
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		err := a.mutateConfig(func(cfg *Config) error {
			return applyFilterPatch(cfg, req)
		}, true, true)
		if err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		a.mu.RLock()
		resp := buildFilterEditorResponse(a.cfg)
		a.mu.RUnlock()
		writeJSON(w, resp)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *App) handleHiddenStories(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}

	switch r.Method {
	case http.MethodGet:
		a.mu.RLock()
		resp := hiddenStoriesResponse{
			HiddenArticleURLs: append([]string(nil), a.cfg.HiddenArticleURLs...),
		}
		a.mu.RUnlock()
		writeJSON(w, resp)
	case http.MethodPost:
		var req hiddenStoryRequest
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		normalized := normalizeURL(req.URL, ParserHints{})
		if normalized == "" {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": "url is required"})
			return
		}

		if err := a.mutateConfig(func(cfg *Config) error {
			cfg.HiddenArticleURLs = append(cfg.HiddenArticleURLs, normalized)
			return nil
		}, true, false); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, map[string]string{"status": "hidden"})
	case http.MethodDelete:
		var req hiddenStoryRequest
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		normalized := normalizeURL(req.URL, ParserHints{})
		if normalized == "" {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": "url is required"})
			return
		}

		if err := a.mutateConfig(func(cfg *Config) error {
			next := make([]string, 0, len(cfg.HiddenArticleURLs))
			for _, hidden := range cfg.HiddenArticleURLs {
				if hidden != normalized {
					next = append(next, hidden)
				}
			}
			cfg.HiddenArticleURLs = next
			return nil
		}, false, true); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, map[string]string{"status": "unhidden"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *App) handleAllowedStories(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}

	switch r.Method {
	case http.MethodPost:
		var req hiddenStoryRequest
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		normalized := normalizeURL(req.URL, ParserHints{})
		if normalized == "" {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": "url is required"})
			return
		}

		if err := a.mutateConfig(func(cfg *Config) error {
			cfg.AllowedArticleURLs = append(cfg.AllowedArticleURLs, normalized)
			return nil
		}, false, true); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, map[string]string{"status": "allowed"})
	case http.MethodDelete:
		var req hiddenStoryRequest
		if err := decodeJSONBody(r, &req); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		normalized := normalizeURL(req.URL, ParserHints{})
		if normalized == "" {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": "url is required"})
			return
		}

		if err := a.mutateConfig(func(cfg *Config) error {
			next := make([]string, 0, len(cfg.AllowedArticleURLs))
			for _, allowed := range cfg.AllowedArticleURLs {
				if allowed != normalized {
					next = append(next, allowed)
				}
			}
			cfg.AllowedArticleURLs = next
			return nil
		}, true, true); err != nil {
			writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, map[string]string{"status": "allow removed"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *App) requireLoopback(w http.ResponseWriter, r *http.Request) bool {
	if isLoopbackRequest(r) {
		return true
	}
	http.Error(w, "local access only", http.StatusForbidden)
	return false
}

func (a *App) mutateConfig(mutator func(*Config) error, pruneNow bool, queueRefresh bool) error {
	a.mu.Lock()
	cloned, err := cloneConfig(a.cfg)
	if err != nil {
		a.mu.Unlock()
		return err
	}
	if err := mutator(&cloned); err != nil {
		a.mu.Unlock()
		return err
	}
	cloned.normalize()
	if err := cloned.validate(); err != nil {
		a.mu.Unlock()
		return err
	}
	if err := SaveConfigAtomic(a.configPath, cloned); err != nil {
		a.mu.Unlock()
		return err
	}

	a.cfg = cloned
	a.configRevision++
	a.rebuildSourceStatusLocked()
	if pruneNow {
		oldCount := len(a.articles)
		a.applyVisibilityRulesLocked()
		if len(a.articles) != oldCount {
			if err := a.saveCache(a.articles); err != nil {
				a.logger.Printf("cache save failed after settings change: %v", err)
			}
		}
	}
	a.mu.Unlock()
	if queueRefresh {
		a.requestRefresh("settings change")
	}

	return nil
}

func (a *App) rebuildSourceStatusLocked() {
	next := make(map[string]SourceStatus, len(a.cfg.Sources))
	nextInspect := make(map[string]SourceInspection, len(a.cfg.Sources))
	for _, src := range a.cfg.Sources {
		status, ok := a.sourceStatus[src.ID]
		if !ok {
			status = SourceStatus{}
		}
		status.ID = src.ID
		status.Name = src.Name
		status.URL = src.URL
		status.Type = src.Type
		status.Enabled = src.Enabled
		status.Notes = src.Notes
		if !src.Enabled {
			status.Error = "disabled in settings"
		} else if status.Error == "disabled in settings" {
			status.Error = ""
		}
		next[src.ID] = status

		if inspect, ok := a.sourceInspections[src.ID]; ok {
			nextInspect[src.ID] = inspect
		} else {
			nextInspect[src.ID] = emptySourceInspection(src)
		}
	}
	a.sourceStatus = next
	a.sourceInspections = nextInspect
}

func (a *App) applyVisibilityRulesLocked() {
	byID := make(map[string]SourceConfig, len(a.cfg.Sources))
	byName := make(map[string]SourceConfig, len(a.cfg.Sources))
	for _, src := range a.cfg.Sources {
		byID[src.ID] = src
		byName[strings.ToLower(src.Name)] = src
	}

	filtered := make([]Article, 0, len(a.articles))
	for _, article := range a.articles {
		src := byID[article.SourceID]
		if article.SourceID == "" {
			src = byName[strings.ToLower(article.Source)]
		}
		if src.Enabled && a.allowArticle(article, src) {
			filtered = append(filtered, article)
		}
	}
	a.articles = filtered
}

func (a *App) buildStatusResponseLocked() statusResponse {
	sources := a.buildStatusSourcesLocked()
	return statusResponse{
		AppName:               a.cfg.AppName,
		StartedAt:             a.startedAt,
		LocalDisplayURL:       a.localDisplayURL,
		LocalStatusURL:        a.localStatusURL,
		LANDisplayURL:         a.lanDisplayURL,
		LANStatusURL:          a.lanStatusURL,
		PrimaryLANIP:          a.primaryLANIP,
		Port:                  a.cfg.Port,
		ArticleCount:          len(a.articles),
		LastSuccessfulRefresh: a.lastSuccessfulRefresh,
		LastRefreshAttempt:    a.lastRefreshAttempt,
		LastRefreshError:      a.lastRefreshError,
		RefreshInProgress:     a.refreshInProgress,
		CachePath:             a.cachePath,
		LogPath:               a.logPath,
		ConfigPath:            a.configPath,
		Sources:               sources,
	}
}

func (a *App) buildSettingsResponseLocked() settingsResponse {
	presetName := ""
	if preset := findFilterPreset(a.cfg.FilterPreset); preset != nil {
		presetName = preset.Name
	}
	return settingsResponse{
		AppName:               a.cfg.AppName,
		StartedAt:             a.startedAt,
		LocalDisplayURL:       a.localDisplayURL,
		LocalStatusURL:        a.localStatusURL,
		LANDisplayURL:         a.lanDisplayURL,
		LANStatusURL:          a.lanStatusURL,
		PrimaryLANIP:          a.primaryLANIP,
		Port:                  a.cfg.Port,
		ArticleCount:          len(a.articles),
		LastSuccessfulRefresh: a.lastSuccessfulRefresh,
		LastRefreshAttempt:    a.lastRefreshAttempt,
		LastRefreshError:      a.lastRefreshError,
		RefreshInProgress:     a.refreshInProgress,
		CachePath:             a.cachePath,
		LogPath:               a.logPath,
		ConfigPath:            a.configPath,
		ContentMode:           a.cfg.ContentMode,
		FilterPresetName:      presetName,
		FilterPresetModified:  filterPresetModified(a.cfg),
		HiddenArticleURLs:     append([]string(nil), a.cfg.HiddenArticleURLs...),
		AllowedArticleURLs:    append([]string(nil), a.cfg.AllowedArticleURLs...),
		Sources:               a.buildSettingsSourcesLocked(),
	}
}

func (a *App) buildStatusSourcesLocked() []SourceStatus {
	sources := make([]SourceStatus, 0, len(a.sourceStatus))
	for _, src := range a.sourceStatus {
		sources = append(sources, src)
	}
	sort.Slice(sources, func(i, j int) bool {
		return strings.ToLower(sources[i].Name) < strings.ToLower(sources[j].Name)
	})
	return sources
}

func (a *App) buildSettingsSourcesLocked() []SettingsSource {
	sources := make([]SettingsSource, 0, len(a.cfg.Sources))
	for _, src := range a.cfg.Sources {
		status := a.sourceStatus[src.ID]
		sources = append(sources, SettingsSource{
			ID:                  src.ID,
			Name:                src.Name,
			URL:                 src.URL,
			Type:                src.Type,
			BuiltIn:             src.BuiltIn,
			Enabled:             src.Enabled,
			ContentModeOverride: src.ContentModeOverride,
			Notes:               src.Notes,
			LastAttempt:         status.LastAttempt,
			LastSuccess:         status.LastSuccess,
			FetchedCount:        status.FetchedCount,
			AcceptedCount:       status.AcceptedCount,
			Error:               status.Error,
		})
	}

	sort.Slice(sources, func(i, j int) bool {
		if sources[i].BuiltIn != sources[j].BuiltIn {
			return sources[i].BuiltIn && !sources[j].BuiltIn
		}
		return strings.ToLower(sources[i].Name) < strings.ToLower(sources[j].Name)
	})

	return sources
}

func buildCandidateSource(name, rawURL, rawType string) (SourceConfig, error) {
	url := strings.TrimSpace(rawURL)
	if url == "" {
		return SourceConfig{}, errors.New("feed URL is required")
	}
	if _, err := neturl.ParseRequestURI(url); err != nil {
		return SourceConfig{}, errors.New("feed URL must be a valid absolute URL")
	}

	sourceType := normalizeSourceType(rawType)
	if sourceType == "" {
		return SourceConfig{}, errors.New("source type must be auto, rss, or atom")
	}

	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = url
	}

	return SourceConfig{
		ID:                  "custom-" + slugify(firstNonEmpty(displayName, url, "source")),
		Name:                displayName,
		Enabled:             true,
		BuiltIn:             false,
		Type:                sourceType,
		URL:                 url,
		ContentModeOverride: contentModeDefault,
	}, nil
}

func findSourceIndexByID(sources []SourceConfig, id string) int {
	for i, src := range sources {
		if src.ID == id {
			return i
		}
	}
	return -1
}

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func writeJSONWithStatus(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}
