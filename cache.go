package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

func (a *App) loadCache() error {
	body, err := os.ReadFile(a.cachePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	var cache cacheEnvelope
	if err := json.Unmarshal(body, &cache); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.articles = normalizeCachedArticles(cache.Articles)
	a.applyVisibilityRulesLocked()
	a.lastSuccessfulRefresh = cache.UpdatedAt
	return nil
}

func (a *App) saveCache(articles []Article) error {
	cache := cacheEnvelope{
		UpdatedAt: nowUTC(),
		Articles:  articles,
	}

	body, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(a.cachePath), 0o755); err != nil {
		return err
	}

	return os.WriteFile(a.cachePath, append(body, '\n'), 0o644)
}

func normalizeCachedArticles(articles []Article) []Article {
	out := make([]Article, 0, len(articles))
	for _, article := range articles {
		article.URL = normalizeURL(article.URL, ParserHints{})
		out = append(out, article)
	}
	return out
}
