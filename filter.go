package main

import (
	"fmt"
	"strings"
	"unicode"
)

var balancedSoftBlockedTerms = map[string]struct{}{
	"award":      {},
	"awards":     {},
	"movie":      {},
	"movies":     {},
	"tv series":  {},
	"streaming":  {},
	"celebrity":  {},
	"box office": {},
	"trailer":    {},
	"netflix":    {},
	"hbo":        {},
	"disney+":    {},
	"marvel":     {},
	"star wars":  {},
	"anime":      {},
}

var balancedSoftCategoryTerms = map[string]struct{}{
	"culture":       {},
	"movies":        {},
	"television":    {},
	"entertainment": {},
	"opinion":       {},
	"streaming":     {},
}

func (a *App) allowArticle(article Article, source SourceConfig) bool {
	allowed, _ := a.allowArticleWithReason(article, source)
	return allowed
}

func (a *App) allowArticleWithReason(article Article, source SourceConfig) (bool, string) {
	if strings.TrimSpace(article.Title) == "" || strings.TrimSpace(article.URL) == "" || article.PublishedAt.IsZero() {
		return false, "Missing required article fields"
	}

	if a.isHiddenArticleURL(article.URL) {
		return false, "Hidden manually"
	}
	if a.isAllowedArticleURL(article.URL) {
		return true, "Allowed manually"
	}

	mode := a.effectiveContentMode(source)
	if mode == contentModeNone {
		return true, ""
	}

	text := normalizeForTerms(article.Title + " " + article.Summary + " " + strings.Join(article.Tags, " "))
	urlText := strings.ToLower(article.URL)
	tagText := normalizeForTerms(strings.Join(article.Tags, " "))

	if term := a.matchingGlobalBlockedTerm(text, mode); term != "" {
		return false, fmt.Sprintf("Blocked by global term filter: %q", term)
	}
	if term := matchingTerm(text, a.cfg.Filters.BlockedNames); term != "" {
		return false, fmt.Sprintf("Blocked by blocked-name filter: %q", term)
	}
	if term := a.matchingGlobalBlockedCategory(tagText, mode); term != "" {
		return false, fmt.Sprintf("Blocked by category filter: %q", term)
	}
	if snippet := matchingSubstring(urlText, a.cfg.Filters.BlockedURLTerms); snippet != "" {
		return false, fmt.Sprintf("Blocked by URL filter: %q", snippet)
	}
	if term := matchingTerm(text, source.BlockTerms); term != "" {
		return false, fmt.Sprintf("Blocked by %s source filter: %q", firstNonEmpty(source.Name, "source"), term)
	}
	if len(source.AllowTerms) > 0 && matchingTerm(text, source.AllowTerms) == "" {
		return false, fmt.Sprintf("Did not match %s allow-list", firstNonEmpty(source.Name, "source"))
	}
	if len(a.cfg.Filters.RequiredTerms) > 0 && matchingTerm(text, a.cfg.Filters.RequiredTerms) == "" {
		return false, "Did not match required tech topics"
	}

	return true, ""
}

func (a *App) effectiveContentMode(source SourceConfig) string {
	override := normalizeContentMode(source.ContentModeOverride, true)
	switch override {
	case contentModeStrict:
		return contentModeStrict
	case contentModeBalanced:
		return contentModeBalanced
	case contentModeNone:
		return contentModeNone
	default:
		mode := normalizeContentMode(a.cfg.ContentMode, false)
		if mode == "" {
			return contentModeStrict
		}
		return mode
	}
}

func (a *App) isHiddenArticleURL(raw string) bool {
	return containsNormalizedURL(raw, a.cfg.HiddenArticleURLs)
}

func (a *App) isAllowedArticleURL(raw string) bool {
	return containsNormalizedURL(raw, a.cfg.AllowedArticleURLs)
}

func containsNormalizedURL(raw string, list []string) bool {
	normalized := normalizeURL(raw, ParserHints{})
	if normalized == "" {
		return false
	}
	for _, item := range list {
		if item == normalized {
			return true
		}
	}
	return false
}

func containsBlockedTermsForMode(text string, terms []string, mode string) bool {
	return matchingBlockedTermForMode(text, terms, mode) != ""
}

func (a *App) matchingGlobalBlockedTerm(text, mode string) string {
	return matchingConfiguredBlockedSectionForMode(text, mode, filterSectionBlockedTerms, balancedSoftBlockedTerms, effectiveFilterOverrides(a.cfg))
}

func matchingBlockedTermForMode(text string, terms []string, mode string) string {
	bestValue := ""
	bestNeedle := ""
	for _, term := range terms {
		if mode == contentModeBalanced {
			if _, ok := balancedSoftBlockedTerms[strings.ToLower(strings.TrimSpace(term))]; ok {
				continue
			}
		}
		trimmed, needle := normalizedMatchTerm(term)
		if needle == "" || !strings.Contains(text, needle) {
			continue
		}
		if len(needle) > len(bestNeedle) || (len(needle) == len(bestNeedle) && len(trimmed) > len(bestValue)) {
			bestValue = trimmed
			bestNeedle = needle
		}
	}
	return bestValue
}

func containsBlockedCategoriesForMode(text string, terms []string, mode string) bool {
	return matchingBlockedCategoryForMode(text, terms, mode) != ""
}

func (a *App) matchingGlobalBlockedCategory(text, mode string) string {
	return matchingConfiguredBlockedSectionForMode(text, mode, filterSectionCategoryBlockTerms, balancedSoftCategoryTerms, effectiveFilterOverrides(a.cfg))
}

func matchingBlockedCategoryForMode(text string, terms []string, mode string) string {
	bestValue := ""
	bestNeedle := ""
	for _, term := range terms {
		if mode == contentModeBalanced {
			if _, ok := balancedSoftCategoryTerms[strings.ToLower(strings.TrimSpace(term))]; ok {
				continue
			}
		}
		trimmed, needle := normalizedMatchTerm(term)
		if needle == "" || !strings.Contains(text, needle) {
			continue
		}
		if len(needle) > len(bestNeedle) || (len(needle) == len(bestNeedle) && len(trimmed) > len(bestValue)) {
			bestValue = trimmed
			bestNeedle = needle
		}
	}
	return bestValue
}

func normalizeForTerms(value string) string {
	var b strings.Builder
	b.Grow(len(value) + 2)
	b.WriteByte(' ')
	lastSpace := true

	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
			continue
		}
		if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}

	if !lastSpace {
		b.WriteByte(' ')
	}

	return b.String()
}

func containsAnyTerm(text string, terms []string) bool {
	return matchingTerm(text, terms) != ""
}

func matchingTerm(text string, terms []string) string {
	bestValue := ""
	bestNeedle := ""
	for _, term := range terms {
		trimmed, needle := normalizedMatchTerm(term)
		if needle == "" || !strings.Contains(text, needle) {
			continue
		}
		if len(needle) > len(bestNeedle) || (len(needle) == len(bestNeedle) && len(trimmed) > len(bestValue)) {
			bestValue = trimmed
			bestNeedle = needle
		}
	}
	return bestValue
}

func normalizedMatchTerm(term string) (string, string) {
	trimmed := strings.TrimSpace(term)
	if trimmed == "" {
		return "", ""
	}
	needle := normalizeForTerms(trimmed)
	if needle == " " {
		return "", ""
	}
	return trimmed, needle
}

func containsTerm(text, term string) bool {
	_, needle := normalizedMatchTerm(term)
	return needle != "" && strings.Contains(text, needle)
}

func containsAnySubstring(text string, snippets []string) bool {
	return matchingSubstring(text, snippets) != ""
}

func matchingSubstring(text string, snippets []string) string {
	best := ""
	for _, snippet := range snippets {
		trimmed := strings.TrimSpace(snippet)
		if trimmed == "" {
			continue
		}
		if strings.Contains(text, strings.ToLower(trimmed)) && len(trimmed) > len(best) {
			best = trimmed
		}
	}
	return best
}

func matchingConfiguredBlockedSectionForMode(text, mode, sectionID string, softDefaults map[string]struct{}, overrides FilterOverridesConfig) string {
	defaultTerms := activeDefaultBlockedTerms(sectionID, mode, softDefaults, overrides)
	best := matchingTerm(text, defaultTerms)
	custom := matchingTerm(text, filterSectionOverride(overrides, sectionID).CustomAdds)
	return betterNormalizedMatch(best, custom)
}

func activeDefaultBlockedTerms(sectionID, mode string, softDefaults map[string]struct{}, overrides FilterOverridesConfig) []string {
	defaultTerms := filterSectionTerms(defaultFilterConfig(), sectionID)
	override := filterSectionOverride(overrides, sectionID)
	removedSet := normalizedStringSet(override.RemovedDefaults)
	active := make([]string, 0, len(defaultTerms))

	for _, term := range defaultTerms {
		key := normalizeFilterValue(term)
		if _, ok := removedSet[key]; ok {
			continue
		}
		if mode == contentModeBalanced {
			if _, ok := softDefaults[key]; ok {
				continue
			}
		}
		active = append(active, term)
	}

	return active
}

func betterNormalizedMatch(left, right string) string {
	leftValue, leftNeedle := normalizedMatchTerm(left)
	rightValue, rightNeedle := normalizedMatchTerm(right)

	if len(rightNeedle) > len(leftNeedle) {
		return rightValue
	}
	if len(rightNeedle) == len(leftNeedle) && len(rightValue) > len(leftValue) {
		return rightValue
	}
	return leftValue
}
