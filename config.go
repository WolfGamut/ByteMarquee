package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	contentModeStrict   = "strict"
	contentModeBalanced = "balanced"
	contentModeNone     = "none"
	contentModeDefault  = "default"
)

type Config struct {
	AppName                 string         `json:"appName"`
	Host                    string         `json:"host"`
	Port                    int            `json:"port"`
	OpenStatusPageOnLaunch  bool           `json:"openStatusPageOnLaunch"`
	RefreshMinutes          int            `json:"refreshMinutes"`
	ArticlePoolSize         int            `json:"articlePoolSize"`
	DisplaySeconds          int            `json:"displaySeconds"`
	PreferWindowHours       int            `json:"preferWindowHours"`
	FallbackWindowHours     int            `json:"fallbackWindowHours"`
	FeedRequestTimeoutSecs  int            `json:"feedRequestTimeoutSeconds"`
	ImageRequestTimeoutSecs int            `json:"imageRequestTimeoutSeconds"`
	MaxFeedItemsPerSource   int            `json:"maxFeedItemsPerSource"`
	MaxImageScrapeArticles  int            `json:"maxImageScrapeArticles"`
	UserAgent               string         `json:"userAgent"`
	LogFile                 string         `json:"logFile"`
	CacheFile               string         `json:"cacheFile"`
	ContentMode             string         `json:"contentMode"`
	FilterPreset            string         `json:"filterPreset,omitempty"`
	HiddenArticleURLs       []string               `json:"hiddenArticleURLs,omitempty"`
	AllowedArticleURLs      []string               `json:"allowedArticleURLs,omitempty"`
	FilterOverrides         *FilterOverridesConfig `json:"filterOverrides,omitempty"`
	Sources                 []SourceConfig         `json:"sources"`
	Filters                 FilterConfig           `json:"filters"`
}

type SourceConfig struct {
	ID                  string      `json:"id"`
	Name                string      `json:"name"`
	Enabled             bool        `json:"enabled"`
	BuiltIn             bool        `json:"builtIn,omitempty"`
	Type                string      `json:"type"`
	URL                 string      `json:"url"`
	Notes               string      `json:"notes,omitempty"`
	ContentModeOverride string      `json:"contentModeOverride,omitempty"`
	ParserHints         ParserHints `json:"parserHints,omitempty"`
	AllowTerms          []string    `json:"allowTerms,omitempty"`
	BlockTerms          []string    `json:"blockTerms,omitempty"`
}

type ParserHints struct {
	PreferContentEncoded bool     `json:"preferContentEncoded,omitempty"`
	PreferDescription    bool     `json:"preferDescription,omitempty"`
	StripQueryKeys       []string `json:"stripQueryKeys,omitempty"`
}

type FilterConfig struct {
	RequiredTerms      []string `json:"requiredTerms"`
	BlockedTerms       []string `json:"blockedTerms"`
	BlockedNames       []string `json:"blockedNames"`
	BlockedURLTerms    []string `json:"blockedUrlTerms"`
	CategoryBlockTerms []string `json:"categoryBlockTerms"`
}

func EnsureConfigFile(path string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	cfg := defaultConfig()
	body, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return false, err
	}

	if err := os.WriteFile(path, append(body, '\n'), 0o644); err != nil {
		return false, err
	}

	return true, nil
}

func LoadConfig(path string) (Config, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := json.Unmarshal(body, &cfg); err != nil {
		return Config{}, err
	}

	cfg.normalize()
	return cfg, cfg.validate()
}

func cloneConfig(cfg Config) (Config, error) {
	body, err := json.Marshal(cfg)
	if err != nil {
		return Config{}, err
	}

	var cloned Config
	if err := json.Unmarshal(body, &cloned); err != nil {
		return Config{}, err
	}

	cloned.normalize()
	return cloned, nil
}

func SaveConfigAtomic(path string, cfg Config) error {
	cfg.normalize()
	if err := cfg.validate(); err != nil {
		return err
	}

	body, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if _, err := tmp.Write(append(body, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpName, path); err == nil {
		return nil
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(tmpName, path)
}

func (c *Config) normalize() {
	def := defaultConfig()

	if strings.TrimSpace(c.AppName) == "" {
		c.AppName = def.AppName
	}
	if strings.TrimSpace(c.Host) == "" {
		c.Host = def.Host
	}
	if c.Port <= 0 {
		c.Port = def.Port
	}
	if c.RefreshMinutes <= 0 {
		c.RefreshMinutes = def.RefreshMinutes
	}
	if c.ArticlePoolSize <= 0 {
		c.ArticlePoolSize = def.ArticlePoolSize
	}
	if c.DisplaySeconds <= 0 {
		c.DisplaySeconds = def.DisplaySeconds
	}
	if c.PreferWindowHours <= 0 {
		c.PreferWindowHours = def.PreferWindowHours
	}
	if c.FallbackWindowHours < c.PreferWindowHours {
		c.FallbackWindowHours = def.FallbackWindowHours
	}
	if c.FeedRequestTimeoutSecs <= 0 {
		c.FeedRequestTimeoutSecs = def.FeedRequestTimeoutSecs
	}
	if c.ImageRequestTimeoutSecs <= 0 {
		c.ImageRequestTimeoutSecs = def.ImageRequestTimeoutSecs
	}
	if c.MaxFeedItemsPerSource <= 0 {
		c.MaxFeedItemsPerSource = def.MaxFeedItemsPerSource
	}
	if c.MaxImageScrapeArticles <= 0 {
		c.MaxImageScrapeArticles = def.MaxImageScrapeArticles
	}
	if strings.TrimSpace(c.UserAgent) == "" {
		c.UserAgent = def.UserAgent
	}
	if strings.TrimSpace(c.LogFile) == "" {
		c.LogFile = def.LogFile
	}
	if strings.TrimSpace(c.CacheFile) == "" {
		c.CacheFile = def.CacheFile
	}
	c.ContentMode = normalizeContentMode(c.ContentMode, false)
	if c.ContentMode == "" {
		c.ContentMode = contentModeStrict
	}
	if len(c.Sources) == 0 {
		c.Sources = def.Sources
	} else {
		c.Sources = normalizeSources(c.Sources)
	}
	c.HiddenArticleURLs = compactNormalizedURLs(c.HiddenArticleURLs)
	c.AllowedArticleURLs = compactNormalizedURLs(c.AllowedArticleURLs)
	if c.FilterOverrides != nil {
		c.FilterOverrides.normalize()
		if c.FilterOverrides.isEmpty() {
			c.FilterOverrides = nil
			c.Filters = defaultFilterConfig()
		} else {
			c.Filters = applyFilterOverrides(defaultFilterConfig(), *c.FilterOverrides)
		}
	} else {
		if len(c.Filters.RequiredTerms) == 0 {
			c.Filters.RequiredTerms = def.Filters.RequiredTerms
		}
		if len(c.Filters.BlockedTerms) == 0 {
			c.Filters.BlockedTerms = def.Filters.BlockedTerms
		}
		if len(c.Filters.BlockedNames) == 0 {
			c.Filters.BlockedNames = def.Filters.BlockedNames
		}
		if len(c.Filters.BlockedURLTerms) == 0 {
			c.Filters.BlockedURLTerms = def.Filters.BlockedURLTerms
		}
		if len(c.Filters.CategoryBlockTerms) == 0 {
			c.Filters.CategoryBlockTerms = def.Filters.CategoryBlockTerms
		}
	}
	c.Filters.RequiredTerms = compactStrings(c.Filters.RequiredTerms)
	c.Filters.BlockedTerms = compactStrings(c.Filters.BlockedTerms)
	c.Filters.BlockedNames = compactStrings(c.Filters.BlockedNames)
	c.Filters.BlockedURLTerms = compactStrings(c.Filters.BlockedURLTerms)
	c.Filters.CategoryBlockTerms = compactStrings(c.Filters.CategoryBlockTerms)
	// Older configs have no preset identifier. Attribute only the unchanged
	// Everyday settings, leaving all other legacy configurations unlabelled.
	if c.FilterPreset == "" && presetMatches(*c, filterPresets[0]) {
		c.FilterPreset = filterPresets[0].ID
	}
}

func (c Config) validate() error {
	if c.FilterPreset != "" && findFilterPreset(c.FilterPreset) == nil {
		return fmt.Errorf("unknown filter preset %q", c.FilterPreset)
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if normalizeContentMode(c.ContentMode, false) == "" {
		return errors.New("contentMode must be strict, balanced, or none")
	}
	if len(c.Sources) == 0 {
		return errors.New("at least one source must be configured")
	}

	seenIDs := make(map[string]struct{}, len(c.Sources))
	for _, src := range c.Sources {
		if strings.TrimSpace(src.ID) == "" {
			return errors.New("every source needs an id")
		}
		if strings.TrimSpace(src.Name) == "" {
			return errors.New("every source needs a name")
		}
		if strings.TrimSpace(src.URL) == "" {
			return errors.New("every source needs a URL")
		}
		if _, ok := seenIDs[src.ID]; ok {
			return errors.New("source ids must be unique")
		}
		seenIDs[src.ID] = struct{}{}
		if normalizeSourceType(src.Type) == "" {
			return errors.New("source type must be auto, rss, or atom")
		}
		if normalizeContentMode(src.ContentModeOverride, true) == "" {
			return errors.New("contentModeOverride must be default, strict, balanced, or none")
		}
	}

	return nil
}

func normalizeSources(sources []SourceConfig) []SourceConfig {
	defaults := defaultConfig().Sources
	defaultByID := make(map[string]SourceConfig, len(defaults))
	defaultByName := make(map[string]SourceConfig, len(defaults))
	defaultByURL := make(map[string]SourceConfig, len(defaults))
	for _, src := range defaults {
		defaultByID[src.ID] = src
		defaultByName[strings.ToLower(strings.TrimSpace(src.Name))] = src
		defaultByURL[strings.ToLower(strings.TrimSpace(src.URL))] = src
	}

	used := make(map[string]int, len(sources))
	out := make([]SourceConfig, 0, len(sources))
	for _, src := range sources {
		src.Name = strings.TrimSpace(src.Name)
		src.URL = strings.TrimSpace(src.URL)
		src.Type = normalizeSourceType(src.Type)
		src.ContentModeOverride = normalizeContentMode(src.ContentModeOverride, true)
		if src.ContentModeOverride == "" {
			src.ContentModeOverride = contentModeDefault
		}
		src.AllowTerms = compactStrings(src.AllowTerms)
		src.BlockTerms = compactStrings(src.BlockTerms)
		src.ParserHints.StripQueryKeys = compactStrings(src.ParserHints.StripQueryKeys)

		if src.Name == "" {
			src.Name = firstNonEmpty(src.URL, "Source")
		}
		if src.Type == "" {
			src.Type = "auto"
		}

		defaultSrc, ok := defaultByID[strings.TrimSpace(src.ID)]
		if !ok && src.BuiltIn {
			defaultSrc, ok = defaultByURL[strings.ToLower(src.URL)]
			if !ok {
				defaultSrc, ok = defaultByName[strings.ToLower(src.Name)]
			}
		}
		if !ok && strings.TrimSpace(src.ID) == "" {
			defaultSrc, ok = defaultByURL[strings.ToLower(src.URL)]
			if !ok {
				defaultSrc, ok = defaultByName[strings.ToLower(src.Name)]
			}
		}
		if ok {
			if strings.TrimSpace(src.ID) == "" {
				src.ID = defaultSrc.ID
			}
			src.BuiltIn = true
			if src.Notes == "" && defaultSrc.Notes != "" {
				src.Notes = defaultSrc.Notes
			}
		}

		if strings.TrimSpace(src.ID) == "" {
			if src.BuiltIn {
				src.ID = slugify(firstNonEmpty(src.Name, src.URL, "source"))
			} else {
				src.ID = "custom-" + slugify(firstNonEmpty(src.Name, src.URL, "source"))
			}
		}
		if !src.BuiltIn {
			src.BuiltIn = false
		}

		src.ID = uniqueSourceID(src.ID, used)
		out = append(out, src)
	}

	return out
}

func uniqueSourceID(base string, used map[string]int) string {
	base = slugify(base)
	if count, ok := used[base]; !ok {
		used[base] = 1
		return base
	} else {
		count++
		used[base] = count
		return base + "-" + strconv.Itoa(count)
	}
}

func compactNormalizedURLs(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		normalized := normalizeURL(value, ParserHints{})
		if normalized == "" {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}

func normalizeContentMode(value string, allowDefault bool) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case contentModeStrict:
		return contentModeStrict
	case contentModeBalanced:
		return contentModeBalanced
	case contentModeNone:
		return contentModeNone
	case contentModeDefault:
		if allowDefault {
			return contentModeDefault
		}
	}
	return ""
}

func normalizeSourceType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return "auto"
	case "rss":
		return "rss"
	case "atom":
		return "atom"
	default:
		return ""
	}
}

func defaultConfig() Config {
	return Config{
		AppName:                 "ByteMarquee",
		Host:                    "0.0.0.0",
		Port:                    8787,
		OpenStatusPageOnLaunch:  true,
		RefreshMinutes:          1440,
		ArticlePoolSize:         20,
		DisplaySeconds:          60,
		PreferWindowHours:       24,
		FallbackWindowHours:     24,
		FeedRequestTimeoutSecs:  18,
		ImageRequestTimeoutSecs: 10,
		MaxFeedItemsPerSource:   40,
		MaxImageScrapeArticles:  10,
		UserAgent:               "ByteMarquee/1.0 (+https://github.com/WolfGamut/ByteMarquee)",
		LogFile:                 filepath.Join("data", "app.log"),
		CacheFile:               filepath.Join("data", "cache.json"),
		ContentMode:             contentModeStrict,
		FilterPreset:            filterPresets[0].ID,
		Sources: []SourceConfig{
			{
				ID:                  "ars-technica",
				Name:                "Ars Technica",
				Enabled:             true,
				BuiltIn:             true,
				Type:                "rss",
				URL:                 "https://arstechnica.com/feed/",
				ContentModeOverride: contentModeDefault,
				AllowTerms: []string{
					"hardware", "software", "chip", "chips", "cpu", "gpu", "ai", "security",
					"apple", "android", "pc", "developer", "science", "engineering", "battery",
					"robot", "robotics", "benchmark", "review", "gadget",
				},
			},
			{
				ID:                  "techcrunch",
				Name:                "TechCrunch",
				Enabled:             true,
				BuiltIn:             true,
				Type:                "rss",
				URL:                 "https://techcrunch.com/feed/",
				ContentModeOverride: contentModeDefault,
				AllowTerms: []string{
					"ai", "software", "hardware", "startup", "robot", "robotics", "developer",
					"app", "apps", "security", "chip", "chips", "drone", "cloud", "open source",
				},
			},
			{
				ID:                  "engadget",
				Name:                "Engadget",
				Enabled:             true,
				BuiltIn:             true,
				Type:                "rss",
				URL:                 "https://www.engadget.com/rss.xml",
				ContentModeOverride: contentModeDefault,
				ParserHints: ParserHints{
					PreferDescription: true,
					StripQueryKeys:    []string{"src"},
				},
			},
			{
				ID:                  "toms-hardware",
				Name:                "Tom's Hardware",
				Enabled:             true,
				BuiltIn:             true,
				Type:                "rss",
				URL:                 "https://www.tomshardware.com/feeds.xml",
				ContentModeOverride: contentModeDefault,
			},
			{
				ID:                  "9to5mac",
				Name:                "9to5Mac",
				Enabled:             true,
				BuiltIn:             true,
				Type:                "rss",
				URL:                 "https://9to5mac.com/feed/",
				ContentModeOverride: contentModeDefault,
				AllowTerms: []string{
					"apple", "iphone", "ipad", "mac", "macbook", "imac", "ios", "ipados",
					"watchos", "vision pro", "apple silicon", "airpods", "homepod", "carplay",
				},
				BlockTerms: []string{
					"bafta", "award", "awards", "season", "episode", "movie", "movies",
					"streaming", "tv series", "celebrity",
				},
			},
			{
				ID:                  "anandtech",
				Name:                "AnandTech",
				Enabled:             false,
				BuiltIn:             true,
				Type:                "rss",
				URL:                 "https://www.anandtech.com/rss/",
				Notes:               "Disabled by default because AnandTech's official RSS URL redirected to the forum instead of a feed on March 25, 2026. You can replace this URL later if the site restores a working feed.",
				ContentModeOverride: contentModeDefault,
			},
			{
				ID:                  "gizmodo",
				Name:                "Gizmodo",
				Enabled:             true,
				BuiltIn:             true,
				Type:                "rss",
				URL:                 "https://gizmodo.com/feed",
				ContentModeOverride: contentModeDefault,
				AllowTerms: []string{
					"ai", "artificial intelligence", "hardware", "software", "security",
					"cybersecurity", "apple", "iphone", "android", "google", "microsoft",
					"nvidia", "amd", "intel", "chip", "chips", "robot", "robotics", "science",
					"engineering", "gadget", "hacking", "developer",
				},
				BlockTerms: []string{
					"movie", "movies", "tv", "television", "review roundup", "streaming",
					"marvel", "star wars", "trailer", "comic", "celebrity", "culture",
				},
			},
			{
				ID:                  "the-verge",
				Name:                "The Verge",
				Enabled:             true,
				BuiltIn:             true,
				Type:                "atom",
				URL:                 "https://www.theverge.com/rss/index.xml",
				ContentModeOverride: contentModeDefault,
			},
		},
		Filters: defaultFilterConfig(),
	}
}
