package main

import (
	"testing"
	"time"
)

func TestSelectFreshArticlesKeepsLatestRegardlessOfAge(t *testing.T) {
	now := time.Now()
	app := App{
		cfg: Config{
			ArticlePoolSize: 2,
		},
	}

	articles := []Article{
		{ID: "older", PublishedAt: now.Add(-7 * 24 * time.Hour)},
		{ID: "newest", PublishedAt: now.Add(-1 * time.Hour)},
		{ID: "middle", PublishedAt: now.Add(-48 * time.Hour)},
	}

	selected := app.selectFreshArticles(articles)
	if len(selected) != 2 {
		t.Fatalf("expected 2 selected articles, got %d", len(selected))
	}
	if selected[0].ID != "newest" || selected[1].ID != "middle" {
		t.Fatalf("expected newest and middle by recency, got %q then %q", selected[0].ID, selected[1].ID)
	}
}
