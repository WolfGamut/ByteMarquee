package main

import (
	"testing"
	"time"
)

func TestApplyFilterOverridesReaddsRemovedDefaultAsCustom(t *testing.T) {
	overrides := FilterOverridesConfig{
		BlockedTerms: FilterSectionOverride{
			CustomAdds:      []string{"movie"},
			RemovedDefaults: []string{"movie"},
		},
	}

	got := applyFilterOverrides(defaultFilterConfig(), overrides)
	matchCount := 0
	for _, term := range got.BlockedTerms {
		if normalizeFilterValue(term) == "movie" {
			matchCount++
		}
	}

	if matchCount != 1 {
		t.Fatalf("expected movie to appear once after re-adding as custom, got %d", matchCount)
	}
}

func TestDeriveFilterOverridesFromEffectiveFilters(t *testing.T) {
	effective := defaultFilterConfig()
	effective.BlockedTerms = append([]string{"policy"}, effective.BlockedTerms[1:]...)
	effective.BlockedNames = append(effective.BlockedNames, "Example Person")

	overrides := deriveFilterOverrides(effective, defaultFilterConfig())

	if len(overrides.BlockedTerms.RemovedDefaults) == 0 || normalizeFilterValue(overrides.BlockedTerms.RemovedDefaults[0]) != "politics" {
		t.Fatalf("expected politics to be marked removed, got %#v", overrides.BlockedTerms.RemovedDefaults)
	}
	if len(overrides.BlockedNames.CustomAdds) == 0 || normalizeFilterValue(overrides.BlockedNames.CustomAdds[0]) != "example person" {
		t.Fatalf("expected custom blocked name to be captured, got %#v", overrides.BlockedNames.CustomAdds)
	}
}

func TestBalancedKeepsCustomSoftBlockedTerm(t *testing.T) {
	overrides := FilterOverridesConfig{
		BlockedTerms: FilterSectionOverride{
			CustomAdds:      []string{"movie"},
			RemovedDefaults: []string{"movie"},
		},
	}

	got := matchingConfiguredBlockedSectionForMode(
		normalizeForTerms("Movie review roundup"),
		contentModeBalanced,
		filterSectionBlockedTerms,
		balancedSoftBlockedTerms,
		overrides,
	)
	if normalizeFilterValue(got) != "movie" {
		t.Fatalf("expected balanced mode to keep custom movie block, got %q", got)
	}
}

func TestNoFilterModeBypassesTopicRules(t *testing.T) {
	app := App{
		cfg: Config{
			ContentMode: contentModeNone,
			Filters:     defaultFilterConfig(),
		},
	}

	allowed, reason := app.allowArticleWithReason(Article{
		Title:       "Government policy update",
		URL:         "https://example.com/story",
		PublishedAt: time.Now(),
	}, SourceConfig{})
	if !allowed {
		t.Fatalf("expected no-filter mode to allow article, got blocked with reason %q", reason)
	}
}
