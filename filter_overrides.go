package main

import "strings"

const (
	filterSectionRequiredTerms      = "requiredTerms"
	filterSectionBlockedTerms       = "blockedTerms"
	filterSectionBlockedNames       = "blockedNames"
	filterSectionBlockedURLTerms    = "blockedUrlTerms"
	filterSectionCategoryBlockTerms = "categoryBlockTerms"
)

type FilterSectionOverride struct {
	CustomAdds      []string `json:"customAdds,omitempty"`
	RemovedDefaults []string `json:"removedDefaults,omitempty"`
}

type FilterOverridesConfig struct {
	RequiredTerms      FilterSectionOverride `json:"requiredTerms,omitempty"`
	BlockedTerms       FilterSectionOverride `json:"blockedTerms,omitempty"`
	BlockedNames       FilterSectionOverride `json:"blockedNames,omitempty"`
	BlockedURLTerms    FilterSectionOverride `json:"blockedUrlTerms,omitempty"`
	CategoryBlockTerms FilterSectionOverride `json:"categoryBlockTerms,omitempty"`
}

type filterSectionDefinition struct {
	ID           string
	Label        string
	Description  string
	BalancedNote string
}

var filterSectionDefinitions = []filterSectionDefinition{
	{
		ID:          filterSectionRequiredTerms,
		Label:       "Required tech topics",
		Description: "A story must match at least one active term here before it can enter the story pool.",
	},
	{
		ID:           filterSectionBlockedTerms,
		Label:        "Blocked topics",
		Description:  "These broad topics block stories when they appear in the headline, summary, or tags.",
		BalancedNote: "Balanced mode skips a softer entertainment subset here, but only for shipped default terms that remain enabled. Custom-added terms still block.",
	},
	{
		ID:          filterSectionBlockedNames,
		Label:       "Blocked names",
		Description: "These names block stories when they appear in the headline, summary, or tags.",
	},
	{
		ID:          filterSectionBlockedURLTerms,
		Label:       "Blocked URL fragments",
		Description: "These raw URL snippets block stories when they appear inside the article link.",
	},
	{
		ID:           filterSectionCategoryBlockTerms,
		Label:        "Blocked feed categories",
		Description:  "These feed tags or categories block stories before they enter the pool.",
		BalancedNote: "Balanced mode skips a softer entertainment subset here, but only for shipped default categories that remain enabled. Custom-added categories still block.",
	},
}

func defaultFilterConfig() FilterConfig {
	return FilterConfig{
		RequiredTerms: []string{
			"hardware", "software", "ai", "artificial intelligence", "apple", "iphone",
			"ipad", "mac", "macbook", "imac", "ios", "ipados", "watchos", "android",
			"pixel", "pc", "pcs", "windows", "linux", "chip", "chips", "cpu", "gpu",
			"silicon", "semiconductor", "nvidia", "amd", "intel", "arm", "qualcomm",
			"gadget", "gadgets", "device", "devices", "smartphone", "tablet", "laptop",
			"desktop", "monitor", "display", "camera", "battery", "benchmark", "benchmarks",
			"review", "reviews", "gaming hardware", "handheld", "security", "cybersecurity",
			"developer", "developers", "developer tools", "programming", "code", "coding",
			"cloud", "open source", "server", "robot", "robots", "robotics", "drone",
			"engineering", "engineering project", "science", "research", "startup",
			"wi-fi", "wifi", "router", "ethernet", "bluetooth",
			"ssd", "nvme", "nas", "firmware",
			"encryption", "cryptography", "passkey", "malware",
			"mobile app", "web browser", "messaging app", "smartphones",
		},
		BlockedTerms: []string{
			"politics", "political", "government", "regulation", "regulator", "policy",
			"congress", "senate", "house", "white house", "election", "campaign",
			"democrat", "democrats", "republican", "republicans", "parliament", "minister",
			"prime minister", "president", "administration", "lawmakers", "lawmaker",
			"antitrust", "ftc", "doj", "eu commission", "tariff", "tariffs", "sanction",
			"sanctions", "geopolitics", "supreme court", "court", "judge", "ruling",
			"lawsuit", "legal battle", "ban", "tax", "taxes", "bill", "legislation",
			"hearing", "permit", "permitting", "subsidy", "subsidies", "trade war",
			"union", "labor dispute", "culture war", "media war", "award", "awards",
			"movie", "movies", "tv series", "streaming", "celebrity", "box office",
			"trailer", "netflix", "hbo", "disney+", "marvel", "star wars", "anime",
		},
		BlockedNames: []string{
			"donald trump", "trump", "joe biden", "biden", "kamala harris", "harris",
			"jd vance", "vance", "robert f kennedy", "rfk jr", "rfk", "putin",
			"vladimir putin", "xi jinping", "netanyahu", "ursula von der leyen",
			"lina khan", "margrethe vestager", "elon musk for president",
		},
		BlockedURLTerms: []string{
			"/politics/", "/policy/", "/government/", "/election/", "/campaign/",
			"/antitrust/", "/tariff/", "/lawsuit/", "/court/", "/tv/", "/movies/",
			"/entertainment/", "/culture/", "/policy",
		},
		CategoryBlockTerms: []string{
			"politics", "policy", "government", "culture", "movies", "television",
			"entertainment", "opinion", "streaming", "lawsuits", "legal", "business",
		},
	}
}

func (o *FilterOverridesConfig) normalize() {
	for _, sectionID := range filterSectionIDs() {
		override := filterSectionOverride(*o, sectionID)
		override.normalize(sectionID)
		setFilterSectionOverride(o, sectionID, override)
	}
}

func (o FilterOverridesConfig) isEmpty() bool {
	for _, sectionID := range filterSectionIDs() {
		override := filterSectionOverride(o, sectionID)
		if len(override.CustomAdds) > 0 || len(override.RemovedDefaults) > 0 {
			return false
		}
	}
	return true
}

func (o *FilterSectionOverride) normalize(sectionID string) {
	defaults := filterSectionTerms(defaultFilterConfig(), sectionID)
	defaultSet := normalizedStringSet(defaults)

	o.RemovedDefaults = compactStrings(o.RemovedDefaults)
	removed := make([]string, 0, len(o.RemovedDefaults))
	for _, value := range o.RemovedDefaults {
		if _, ok := defaultSet[normalizeFilterValue(value)]; ok {
			removed = append(removed, value)
		}
	}
	o.RemovedDefaults = removed

	removedSet := normalizedStringSet(o.RemovedDefaults)
	custom := compactStrings(o.CustomAdds)
	o.CustomAdds = make([]string, 0, len(custom))
	for _, value := range custom {
		key := normalizeFilterValue(value)
		_, isDefault := defaultSet[key]
		_, wasRemoved := removedSet[key]
		if isDefault && !wasRemoved {
			continue
		}
		o.CustomAdds = append(o.CustomAdds, value)
	}
}

func applyFilterOverrides(defaults FilterConfig, overrides FilterOverridesConfig) FilterConfig {
	out := defaults

	for _, sectionID := range filterSectionIDs() {
		base := append([]string(nil), filterSectionTerms(defaults, sectionID)...)
		override := filterSectionOverride(overrides, sectionID)
		removedSet := normalizedStringSet(override.RemovedDefaults)

		next := make([]string, 0, len(base)+len(override.CustomAdds))
		for _, value := range base {
			if _, ok := removedSet[normalizeFilterValue(value)]; ok {
				continue
			}
			next = append(next, value)
		}

		seen := normalizedStringSet(next)
		for _, value := range override.CustomAdds {
			key := normalizeFilterValue(value)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			next = append(next, value)
		}

		setFilterSectionTerms(&out, sectionID, next)
	}

	return out
}

func effectiveFilterOverrides(cfg Config) FilterOverridesConfig {
	if cfg.FilterOverrides != nil {
		overrides := *cfg.FilterOverrides
		overrides.normalize()
		return overrides
	}
	return deriveFilterOverrides(cfg.Filters, defaultFilterConfig())
}

func deriveFilterOverrides(effective FilterConfig, defaults FilterConfig) FilterOverridesConfig {
	var overrides FilterOverridesConfig

	for _, sectionID := range filterSectionIDs() {
		defaultValues := filterSectionTerms(defaults, sectionID)
		effectiveValues := filterSectionTerms(effective, sectionID)
		defaultSet := normalizedStringSet(defaultValues)
		effectiveSet := normalizedStringSet(effectiveValues)

		override := FilterSectionOverride{}
		for _, value := range defaultValues {
			if _, ok := effectiveSet[normalizeFilterValue(value)]; !ok {
				override.RemovedDefaults = append(override.RemovedDefaults, value)
			}
		}
		for _, value := range effectiveValues {
			if _, ok := defaultSet[normalizeFilterValue(value)]; ok {
				continue
			}
			override.CustomAdds = append(override.CustomAdds, value)
		}
		override.normalize(sectionID)
		setFilterSectionOverride(&overrides, sectionID, override)
	}

	return overrides
}

func buildFilterEditorResponse(cfg Config) filterEditorResponse {
	overrides := effectiveFilterOverrides(cfg)
	defaults := defaultFilterConfig()

	sections := make([]filterEditorSection, 0, len(filterSectionDefinitions))
	for _, definition := range filterSectionDefinitions {
		override := filterSectionOverride(overrides, definition.ID)
		removedSet := normalizedStringSet(override.RemovedDefaults)
		defaultItems := filterSectionTerms(defaults, definition.ID)
		items := make([]filterEditorItem, 0, len(defaultItems)+len(override.CustomAdds))

		for _, value := range defaultItems {
			items = append(items, filterEditorItem{
				Value:                 value,
				Origin:                "default",
				Enabled:               !containsNormalizedString(removedSet, value),
				SoftSkippedInBalanced: isBalancedSoftSkippedDefault(definition.ID, value),
			})
		}
		for _, value := range override.CustomAdds {
			items = append(items, filterEditorItem{
				Value:   value,
				Origin:  "custom",
				Enabled: true,
			})
		}

		sections = append(sections, filterEditorSection{
			ID:           definition.ID,
			Label:        definition.Label,
			Description:  definition.Description,
			BalancedNote: definition.BalancedNote,
			Items:        items,
		})
	}

	return filterEditorResponse{
		PresetID:    cfg.FilterPreset,
		Modified:    filterPresetModified(cfg),
		Presets:     filterPresets,
		ContentMode: cfg.ContentMode,
		Sections:    sections,
	}
}

func filterSectionIDs() []string {
	return []string{
		filterSectionRequiredTerms,
		filterSectionBlockedTerms,
		filterSectionBlockedNames,
		filterSectionBlockedURLTerms,
		filterSectionCategoryBlockTerms,
	}
}

func isValidFilterSectionID(sectionID string) bool {
	for _, candidate := range filterSectionIDs() {
		if candidate == sectionID {
			return true
		}
	}
	return false
}

func filterSectionTerms(cfg FilterConfig, sectionID string) []string {
	switch sectionID {
	case filterSectionRequiredTerms:
		return cfg.RequiredTerms
	case filterSectionBlockedTerms:
		return cfg.BlockedTerms
	case filterSectionBlockedNames:
		return cfg.BlockedNames
	case filterSectionBlockedURLTerms:
		return cfg.BlockedURLTerms
	case filterSectionCategoryBlockTerms:
		return cfg.CategoryBlockTerms
	default:
		return nil
	}
}

func setFilterSectionTerms(cfg *FilterConfig, sectionID string, values []string) {
	switch sectionID {
	case filterSectionRequiredTerms:
		cfg.RequiredTerms = values
	case filterSectionBlockedTerms:
		cfg.BlockedTerms = values
	case filterSectionBlockedNames:
		cfg.BlockedNames = values
	case filterSectionBlockedURLTerms:
		cfg.BlockedURLTerms = values
	case filterSectionCategoryBlockTerms:
		cfg.CategoryBlockTerms = values
	}
}

func filterSectionOverride(overrides FilterOverridesConfig, sectionID string) FilterSectionOverride {
	switch sectionID {
	case filterSectionRequiredTerms:
		return overrides.RequiredTerms
	case filterSectionBlockedTerms:
		return overrides.BlockedTerms
	case filterSectionBlockedNames:
		return overrides.BlockedNames
	case filterSectionBlockedURLTerms:
		return overrides.BlockedURLTerms
	case filterSectionCategoryBlockTerms:
		return overrides.CategoryBlockTerms
	default:
		return FilterSectionOverride{}
	}
}

func setFilterSectionOverride(overrides *FilterOverridesConfig, sectionID string, value FilterSectionOverride) {
	switch sectionID {
	case filterSectionRequiredTerms:
		overrides.RequiredTerms = value
	case filterSectionBlockedTerms:
		overrides.BlockedTerms = value
	case filterSectionBlockedNames:
		overrides.BlockedNames = value
	case filterSectionBlockedURLTerms:
		overrides.BlockedURLTerms = value
	case filterSectionCategoryBlockTerms:
		overrides.CategoryBlockTerms = value
	}
}

func isBalancedSoftSkippedDefault(sectionID, value string) bool {
	key := normalizeFilterValue(value)
	switch sectionID {
	case filterSectionBlockedTerms:
		_, ok := balancedSoftBlockedTerms[key]
		return ok
	case filterSectionCategoryBlockTerms:
		_, ok := balancedSoftCategoryTerms[key]
		return ok
	default:
		return false
	}
}

func normalizeFilterValue(value string) string {
	return strings.ToLower(strings.TrimSpace(collapseWhitespace(value)))
}

func normalizedStringSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		key := normalizeFilterValue(value)
		if key == "" {
			continue
		}
		set[key] = struct{}{}
	}
	return set
}

func containsNormalizedString(set map[string]struct{}, value string) bool {
	_, ok := set[normalizeFilterValue(value)]
	return ok
}
