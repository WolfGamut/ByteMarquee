package main

import "time"

type Article struct {
	ID          string    `json:"id"`
	SourceID    string    `json:"sourceId"`
	Source      string    `json:"source"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	Image       string    `json:"image"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
	Tags        []string  `json:"tags,omitempty"`
}

type SourceStatus struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	URL           string    `json:"url"`
	Type          string    `json:"type"`
	Enabled       bool      `json:"enabled"`
	LastAttempt   time.Time `json:"lastAttempt,omitempty"`
	LastSuccess   time.Time `json:"lastSuccess,omitempty"`
	FetchedCount  int       `json:"fetchedCount"`
	AcceptedCount int       `json:"acceptedCount"`
	Error         string    `json:"error,omitempty"`
	Notes         string    `json:"notes,omitempty"`
}

type SettingsSource struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	URL                 string    `json:"url"`
	Type                string    `json:"type"`
	BuiltIn             bool      `json:"builtIn"`
	Enabled             bool      `json:"enabled"`
	ContentModeOverride string    `json:"contentModeOverride"`
	Notes               string    `json:"notes,omitempty"`
	LastAttempt         time.Time `json:"lastAttempt,omitempty"`
	LastSuccess         time.Time `json:"lastSuccess,omitempty"`
	FetchedCount        int       `json:"fetchedCount"`
	AcceptedCount       int       `json:"acceptedCount"`
	Error               string    `json:"error,omitempty"`
}

type SourceStory struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary,omitempty"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	Reason      string    `json:"reason,omitempty"`
}

type SourceInspection struct {
	SourceID      string        `json:"sourceId"`
	SourceName    string        `json:"sourceName"`
	UpdatedAt     time.Time     `json:"updatedAt,omitempty"`
	FetchedCount  int           `json:"fetchedCount"`
	AcceptedCount int           `json:"acceptedCount"`
	BlockedCount  int           `json:"blockedCount"`
	Accepted      []SourceStory `json:"accepted"`
	Blocked       []SourceStory `json:"blocked"`
}

type cacheEnvelope struct {
	UpdatedAt time.Time `json:"updatedAt"`
	Articles  []Article `json:"articles"`
}

type articlesResponse struct {
	Articles           []Article `json:"articles"`
	DisplaySeconds     int       `json:"displaySeconds"`
	RefreshMinutes     int       `json:"refreshMinutes"`
	LastUpdated        time.Time `json:"lastUpdated"`
	LastRefreshAttempt time.Time `json:"lastRefreshAttempt"`
	LastRefreshError   string    `json:"lastRefreshError,omitempty"`
}

type statusResponse struct {
	AppName               string         `json:"appName"`
	StartedAt             time.Time      `json:"startedAt"`
	LocalDisplayURL       string         `json:"localDisplayUrl"`
	LocalStatusURL        string         `json:"localStatusUrl"`
	LANDisplayURL         string         `json:"lanDisplayUrl,omitempty"`
	LANStatusURL          string         `json:"lanStatusUrl,omitempty"`
	PrimaryLANIP          string         `json:"primaryLanIp,omitempty"`
	Port                  int            `json:"port"`
	ArticleCount          int            `json:"articleCount"`
	LastSuccessfulRefresh time.Time      `json:"lastSuccessfulRefresh"`
	LastRefreshAttempt    time.Time      `json:"lastRefreshAttempt"`
	LastRefreshError      string         `json:"lastRefreshError,omitempty"`
	RefreshInProgress     bool           `json:"refreshInProgress"`
	CachePath             string         `json:"cachePath"`
	LogPath               string         `json:"logPath"`
	ConfigPath            string         `json:"configPath"`
	Sources               []SourceStatus `json:"sources"`
}

type settingsResponse struct {
	AppName               string           `json:"appName"`
	StartedAt             time.Time        `json:"startedAt"`
	LocalDisplayURL       string           `json:"localDisplayUrl"`
	LocalStatusURL        string           `json:"localStatusUrl"`
	LANDisplayURL         string           `json:"lanDisplayUrl,omitempty"`
	LANStatusURL          string           `json:"lanStatusUrl,omitempty"`
	PrimaryLANIP          string           `json:"primaryLanIp,omitempty"`
	Port                  int              `json:"port"`
	ArticleCount          int              `json:"articleCount"`
	LastSuccessfulRefresh time.Time        `json:"lastSuccessfulRefresh"`
	LastRefreshAttempt    time.Time        `json:"lastRefreshAttempt"`
	LastRefreshError      string           `json:"lastRefreshError,omitempty"`
	RefreshInProgress     bool             `json:"refreshInProgress"`
	CachePath             string           `json:"cachePath"`
	LogPath               string           `json:"logPath"`
	ConfigPath            string           `json:"configPath"`
	ContentMode           string           `json:"contentMode"`
	FilterPresetName      string           `json:"filterPresetName"`
	FilterPresetModified  bool             `json:"filterPresetModified"`
	HiddenArticleURLs     []string         `json:"hiddenArticleURLs"`
	AllowedArticleURLs    []string         `json:"allowedArticleURLs"`
	Sources               []SettingsSource `json:"sources"`
}

type hiddenStoriesResponse struct {
	HiddenArticleURLs []string `json:"hiddenArticleURLs"`
}

type sourceTestRequest struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Type string `json:"type"`
}

type sourceCreateRequest struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Type string `json:"type"`
}

type sourcePatchRequest struct {
	Name                *string `json:"name"`
	URL                 *string `json:"url"`
	Type                *string `json:"type"`
	Enabled             *bool   `json:"enabled"`
	ContentModeOverride *string `json:"contentModeOverride"`
}

type contentPatchRequest struct {
	ContentMode string `json:"contentMode"`
}

type filterEditorResponse struct {
	PresetID    string                `json:"presetId"`
	Modified    bool                  `json:"modified"`
	Presets     []filterPreset        `json:"presets"`
	ContentMode string                `json:"contentMode"`
	Sections    []filterEditorSection `json:"sections"`
}

type filterEditorSection struct {
	ID           string             `json:"id"`
	Label        string             `json:"label"`
	Description  string             `json:"description"`
	BalancedNote string             `json:"balancedNote,omitempty"`
	Items        []filterEditorItem `json:"items"`
}

type filterEditorItem struct {
	Value                 string `json:"value"`
	Origin                string `json:"origin"`
	Enabled               bool   `json:"enabled"`
	SoftSkippedInBalanced bool   `json:"softSkippedInBalanced,omitempty"`
}

type filterEditorPatchRequest struct {
	PresetID    *string                    `json:"presetId,omitempty"`
	ContentMode string                     `json:"contentMode,omitempty"`
	Sections    []filterEditorSectionPatch `json:"sections"`
}

type filterEditorSectionPatch struct {
	ID              string   `json:"id"`
	CustomAdds      []string `json:"customAdds"`
	RemovedDefaults []string `json:"removedDefaults"`
}

type hiddenStoryRequest struct {
	URL string `json:"url"`
}

type sourceTestResponse struct {
	Name          string    `json:"name"`
	URL           string    `json:"url"`
	DetectedType  string    `json:"detectedType"`
	FeedTitle     string    `json:"feedTitle,omitempty"`
	FetchedCount  int       `json:"fetchedCount"`
	AcceptedCount int       `json:"acceptedCount"`
	LastChecked   time.Time `json:"lastChecked"`
	Preview       []Article `json:"preview"`
}
