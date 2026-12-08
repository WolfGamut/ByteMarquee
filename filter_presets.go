package main

import (
	"fmt"
	"maps"
	"net/http"
	"sort"
	"time"
)

type filterPreset struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	RequiredTerms []string `json:"requiredTerms"`
}

var filterPresets = []filterPreset{
	{
		ID: "everyday", Name: "Everyday tech",
		Description:   "A broad mix of devices, computing, software, and security.",
		RequiredTerms: defaultFilterConfig().RequiredTerms,
	},
	{
		ID: "pc-home-lab", Name: "PCs & home lab",
		Description: "PC components, storage, networking, and self-hosted servers.",
		RequiredTerms: []string{
			"pc", "pcs", "windows", "linux", "chip", "chips", "cpu", "gpu", "silicon", "semiconductor",
			"nvidia", "amd", "intel", "arm", "laptop", "desktop", "monitor", "benchmark", "benchmarks",
			"gaming hardware", "server", "wi-fi", "wifi", "router", "ethernet", "ssd", "nvme", "nas", "firmware",
		},
	},
	{
		ID: "phones-gadgets", Name: "Phones & gadgets",
		Description: "Phones, tablets, wearables, accessories, and mobile apps.",
		RequiredTerms: []string{
			"apple", "iphone", "ipad", "ios", "ipados", "watchos", "android", "pixel", "qualcomm",
			"gadget", "gadgets", "smartphone", "smartphones", "tablet", "camera", "battery", "handheld",
			"drone", "bluetooth", "mobile app", "messaging app",
		},
	},
	{
		ID: "software-ai-security", Name: "Software, AI & security",
		Description: "Developer tools, operating systems, AI models, and digital security.",
		RequiredTerms: []string{
			"software", "ai", "artificial intelligence", "ios", "ipados", "watchos", "android", "windows",
			"linux", "security", "cybersecurity", "developer", "developers", "developer tools", "programming",
			"code", "coding", "cloud", "open source", "firmware", "encryption", "cryptography", "passkey",
			"malware", "mobile app", "web browser", "messaging app",
		},
	},
}

func findFilterPreset(id string) *filterPreset {
	for i := range filterPresets {
		if filterPresets[i].ID == id {
			return &filterPresets[i]
		}
	}
	return nil
}

func presetMatches(cfg Config, preset filterPreset) bool {
	if cfg.ContentMode != contentModeStrict || !maps.Equal(normalizedStringSet(cfg.Filters.RequiredTerms), normalizedStringSet(preset.RequiredTerms)) {
		return false
	}
	overrides := effectiveFilterOverrides(cfg)
	// Disabled default topics define each preset. Custom rules in any group,
	// including a default re-added as a custom rule, are user modifications.
	overrides.RequiredTerms.RemovedDefaults = nil
	return overrides.isEmpty()
}

func filterPresetModified(cfg Config) bool {
	preset := findFilterPreset(cfg.FilterPreset)
	return preset != nil && !presetMatches(cfg, *preset)
}

func applyFilterPatch(cfg *Config, req filterEditorPatchRequest) error {
	overrides := effectiveFilterOverrides(*cfg)
	if req.PresetID != nil {
		preset := findFilterPreset(*req.PresetID)
		if preset == nil {
			return fmt.Errorf("unknown filter preset %q", *req.PresetID)
		}
		cfg.FilterPreset = preset.ID
		cfg.ContentMode = contentModeStrict
		topics := normalizedStringSet(preset.RequiredTerms)
		overrides.RequiredTerms = FilterSectionOverride{}
		for _, term := range defaultFilterConfig().RequiredTerms {
			if !containsNormalizedString(topics, term) {
				overrides.RequiredTerms.RemovedDefaults = append(overrides.RequiredTerms.RemovedDefaults, term)
			}
		}
	}
	if req.ContentMode != "" {
		mode := normalizeContentMode(req.ContentMode, false)
		if mode == "" {
			return fmt.Errorf("contentMode must be strict, balanced, or none")
		}
		cfg.ContentMode = mode
	}
	for _, section := range req.Sections {
		if !isValidFilterSectionID(section.ID) {
			return fmt.Errorf("unknown filter section %q", section.ID)
		}
		setFilterSectionOverride(&overrides, section.ID, FilterSectionOverride{
			CustomAdds:      section.CustomAdds,
			RemovedDefaults: section.RemovedDefaults,
		})
	}
	overrides.normalize()
	cfg.Filters = applyFilterOverrides(defaultFilterConfig(), overrides)
	if overrides.isEmpty() {
		cfg.FilterOverrides = nil
	} else {
		cfg.FilterOverrides = &overrides
	}
	return nil
}

type filterPreviewStory struct {
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Source      string    `json:"source"`
	PublishedAt time.Time `json:"publishedAt"`
}

type filterPreview struct {
	Available bool                 `json:"available"`
	Total     int                  `json:"total"`
	Matched   int                  `json:"matched"`
	Examples  []filterPreviewStory `json:"examples"`
}

func (a *App) handleFilterPreview(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req filterEditorPatchRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Settings writes replace the complete Config, and finished inspections are
	// replaced rather than edited. Evaluate the same snapshot outside the lock.
	a.mu.RLock()
	cfg := a.cfg
	inspections := maps.Clone(a.sourceInspections)
	a.mu.RUnlock()
	if err := applyFilterPatch(&cfg, req); err != nil {
		writeJSONWithStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, previewInspections(cfg, inspections))
}

func previewInspections(cfg Config, inspections map[string]SourceInspection) filterPreview {
	result := filterPreview{Examples: []filterPreviewStory{}}
	seen := make(map[string]struct{})
	matches := make(map[string]filterPreviewStory)
	reader := App{cfg: cfg}

	for _, source := range cfg.Sources {
		inspection := inspections[source.ID]
		if !source.Enabled || inspection.UpdatedAt.IsZero() {
			continue
		}
		result.Available = true
		for _, bucket := range [][]SourceStory{inspection.Accepted, inspection.Blocked} {
			for _, story := range bucket {
				url := normalizeURL(story.URL, source.ParserHints)
				if url == "" {
					continue
				}
				seen[url] = struct{}{}
				article := Article{ID: story.ID, URL: story.URL, Title: story.Title, Summary: story.Summary,
					Tags: story.Tags, PublishedAt: story.PublishedAt, Source: source.Name, SourceID: source.ID}
				if !reader.allowArticle(article, source) {
					continue
				}
				// Different sources may attach different tags or apply different
				// rules to the same story. Any passing copy qualifies the URL.
				if previous, ok := matches[url]; !ok || story.PublishedAt.After(previous.PublishedAt) {
					matches[url] = filterPreviewStory{Title: story.Title, URL: url, Source: source.Name, PublishedAt: story.PublishedAt}
				}
			}
		}
	}

	result.Total = len(seen)
	result.Matched = len(matches)
	for _, example := range matches {
		result.Examples = append(result.Examples, example)
	}
	sort.Slice(result.Examples, func(i, j int) bool {
		left, right := result.Examples[i], result.Examples[j]
		if left.PublishedAt.Equal(right.PublishedAt) {
			return left.URL < right.URL
		}
		return left.PublishedAt.After(right.PublishedAt)
	})
	if len(result.Examples) > 3 {
		result.Examples = result.Examples[:3]
	}
	return result
}
