package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed web/* web/assets/*
var webFiles embed.FS

type App struct {
	cfg        Config
	configPath string
	exeDir     string
	dataDir    string
	cachePath  string
	logPath    string
	logger     *log.Logger

	feedClient  *http.Client
	imageClient *http.Client

	startedAt time.Time

	localDisplayURL string
	localStatusURL  string
	lanDisplayURL   string
	lanStatusURL    string
	primaryLANIP    string

	mux          *http.ServeMux
	server       *http.Server
	cancel       context.CancelFunc
	done         chan struct{}
	stopOnce     sync.Once
	refreshQueue chan string

	mu                    sync.RWMutex
	configRevision        uint64
	articles              []Article
	lastSuccessfulRefresh time.Time
	lastRefreshAttempt    time.Time
	lastRefreshError      string
	refreshInProgress     bool
	sourceStatus          map[string]SourceStatus
	sourceInspections     map[string]SourceInspection
}

func NewApp(cfg Config, configPath, exeDir, dataDir, cachePath, logPath string, logger *log.Logger) (*App, error) {
	localDisplayURL := makeDisplayURL("127.0.0.1", cfg.Port)
	localStatusURL := makeStatusURL("127.0.0.1", cfg.Port)

	bindHost := strings.TrimSpace(cfg.Host)
	primaryLANIP := ""
	lanDisplayURL := ""
	lanStatusURL := ""
	switch {
	case bindHost == "", bindHost == "0.0.0.0", bindHost == "::":
		ips := detectLANIPs()
		if len(ips) > 0 {
			primaryLANIP = ips[0]
			lanDisplayURL = makeDisplayURL(primaryLANIP, cfg.Port)
			lanStatusURL = makeStatusURL(primaryLANIP, cfg.Port)
		}
	default:
		if ip := net.ParseIP(bindHost); ip != nil && !ip.IsLoopback() {
			primaryLANIP = ip.String()
			lanDisplayURL = makeDisplayURL(primaryLANIP, cfg.Port)
			lanStatusURL = makeStatusURL(primaryLANIP, cfg.Port)
		}
	}

	app := &App{
		cfg:               cfg,
		configPath:        configPath,
		exeDir:            exeDir,
		dataDir:           dataDir,
		cachePath:         cachePath,
		logPath:           logPath,
		logger:            logger,
		feedClient:        &http.Client{Timeout: time.Duration(cfg.FeedRequestTimeoutSecs) * time.Second},
		imageClient:       &http.Client{Timeout: time.Duration(cfg.ImageRequestTimeoutSecs) * time.Second},
		startedAt:         nowUTC(),
		localDisplayURL:   localDisplayURL,
		localStatusURL:    localStatusURL,
		lanDisplayURL:     lanDisplayURL,
		lanStatusURL:      lanStatusURL,
		primaryLANIP:      primaryLANIP,
		done:              make(chan struct{}),
		refreshQueue:      make(chan string, 1),
		sourceStatus:      make(map[string]SourceStatus, len(cfg.Sources)),
		sourceInspections: make(map[string]SourceInspection, len(cfg.Sources)),
	}

	for _, src := range cfg.Sources {
		status := SourceStatus{
			ID:      src.ID,
			Name:    src.Name,
			URL:     src.URL,
			Type:    src.Type,
			Enabled: src.Enabled,
			Notes:   src.Notes,
		}
		if !src.Enabled {
			status.Error = "disabled in settings"
		}
		app.sourceStatus[src.ID] = status
	}

	app.mux = app.routes()
	return app, nil
}

func (a *App) Start(listener net.Listener) {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.server = &http.Server{
		Handler:           a.mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := a.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.logger.Printf("server error: %v", err)
			notifyError("Tech News Display error", err.Error())
			a.Stop("server error")
		}
	}()

	go a.refreshLoop(ctx)
	a.requestRefresh("startup")
}

func (a *App) Stop(reason string) {
	a.stopOnce.Do(func() {
		a.logger.Printf("stopping app: %s", reason)
		go func() {
			if a.cancel != nil {
				a.cancel()
			}
			if a.server != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_ = a.server.Shutdown(ctx)
			}
			close(a.done)
		}()
	})
}

func (a *App) Done() <-chan struct{} {
	return a.done
}

func (a *App) requestRefresh(reason string) bool {
	select {
	case a.refreshQueue <- reason:
		return true
	default:
		return false
	}
}

func (a *App) refreshLoop(ctx context.Context) {
	a.mu.RLock()
	interval := time.Duration(a.cfg.RefreshMinutes) * time.Minute
	a.mu.RUnlock()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.runRefresh("scheduled")
		case reason := <-a.refreshQueue:
			a.runRefresh(reason)
		}
	}
}

func (a *App) runRefresh(reason string) {
	a.mu.Lock()
	if a.refreshInProgress {
		a.mu.Unlock()
		return
	}
	a.refreshInProgress = true
	a.lastRefreshAttempt = nowUTC()
	revision := a.configRevision
	worker := a.feedWorkerLocked()
	a.mu.Unlock()

	a.logger.Printf("refresh started: %s", reason)
	articles, statuses, inspections, err := worker.fetchArticles()

	a.mu.Lock()
	defer a.mu.Unlock()

	a.refreshInProgress = false
	if revision != a.configRevision {
		a.requestRefresh("settings changed during refresh")
		return
	}
	a.sourceStatus = statuses
	for sourceID, inspect := range inspections {
		if inspect.UpdatedAt.IsZero() {
			if previous, ok := a.sourceInspections[sourceID]; ok && !previous.UpdatedAt.IsZero() {
				inspections[sourceID] = previous
			}
		}
	}
	a.sourceInspections = inspections

	if err != nil {
		a.lastRefreshError = err.Error()
		a.logger.Printf("refresh failed: %v", err)
		return
	}

	if len(articles) == 0 {
		// A completed feed with no matches replaces its old stories. A source
		// that could not be fetched may still have eligible cached articles.
		unavailableNames := make(map[string]bool)
		for _, status := range statuses {
			if status.Enabled && status.Error != "" {
				unavailableNames[strings.ToLower(status.Name)] = true
			}
		}
		for _, cached := range a.articles {
			status := statuses[cached.SourceID]
			if (status.Enabled && status.Error != "") || (cached.SourceID == "" && unavailableNames[strings.ToLower(cached.Source)]) {
				articles = append(articles, cached)
			}
		}
	}
	a.articles = articles
	a.lastSuccessfulRefresh = nowUTC()
	a.lastRefreshError = ""
	if cacheErr := a.saveCache(articles); cacheErr != nil {
		a.logger.Printf("cache save failed: %v", cacheErr)
	}
	a.logger.Printf("refresh completed: %d articles", len(articles))
}

// Configurations are replaced on save. A fetch uses one immutable snapshot
// until it completes, including all of its parallel source requests.
func (a *App) feedWorkerLocked() *App {
	return &App{cfg: a.cfg, feedClient: a.feedClient, imageClient: a.imageClient, logger: a.logger}
}

func (a *App) routes() *http.ServeMux {
	mux := http.NewServeMux()

	webFS, _ := fs.Sub(webFiles, "web")
	assetsFS, _ := fs.Sub(webFiles, "web/assets")

	assetHandler := http.StripPrefix("/assets/", http.FileServer(http.FS(assetsFS)))
	mux.Handle("/assets/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		assetHandler.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		serveEmbeddedFile(w, r, webFS, "index.html", "text/html; charset=utf-8")
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		if !a.requireLoopback(w, r) {
			return
		}
		serveEmbeddedFile(w, r, webFS, "status.html", "text/html; charset=utf-8")
	})
	mux.HandleFunc("/api/articles", a.handleArticles)
	mux.HandleFunc("/api/status", a.handleStatus)
	mux.HandleFunc("/api/refresh", a.handleRefresh)
	mux.HandleFunc("/api/quit", a.handleQuit)
	mux.HandleFunc("/api/settings", a.handleSettings)
	mux.HandleFunc("/api/settings/content", a.handleSettingsContent)
	mux.HandleFunc("/api/settings/filters", a.handleSettingsFilters)
	mux.HandleFunc("/api/settings/filters/preview", a.handleFilterPreview)
	mux.HandleFunc("/api/settings/source-inspection/", a.handleSettingsSourceInspection)
	mux.HandleFunc("/api/settings/sources/test", a.handleSettingsSourceTest)
	mux.HandleFunc("/api/settings/sources/", a.handleSettingsSourceByID)
	mux.HandleFunc("/api/settings/sources", a.handleSettingsSources)
	mux.HandleFunc("/api/settings/allowed-stories", a.handleAllowedStories)
	mux.HandleFunc("/api/settings/hidden-stories", a.handleHiddenStories)

	return mux
}

func serveEmbeddedFile(w http.ResponseWriter, r *http.Request, root fs.FS, name, contentType string) {
	body, err := fs.ReadFile(root, name)
	if err != nil {
		http.Error(w, "asset not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, nowUTC(), bytes.NewReader(body))
}

func (a *App) handleArticles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	a.mu.RLock()
	resp := articlesResponse{
		Articles:           append([]Article(nil), a.articles...),
		DisplaySeconds:     a.cfg.DisplaySeconds,
		RefreshMinutes:     a.cfg.RefreshMinutes,
		LastUpdated:        a.lastSuccessfulRefresh,
		LastRefreshAttempt: a.lastRefreshAttempt,
		LastRefreshError:   a.lastRefreshError,
	}
	a.mu.RUnlock()

	writeJSON(w, resp)
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	a.mu.RLock()
	resp := a.buildStatusResponseLocked()
	a.mu.RUnlock()

	writeJSON(w, resp)
}

func (a *App) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if ok := a.requestRefresh("manual"); !ok {
		writeJSON(w, map[string]string{"status": "already queued"})
		return
	}

	writeJSON(w, map[string]string{"status": "queued"})
}

func (a *App) handleQuit(w http.ResponseWriter, r *http.Request) {
	if !a.requireLoopback(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	writeJSON(w, map[string]string{"status": "shutting down"})
	go func() {
		time.Sleep(200 * time.Millisecond)
		a.Stop("quit from status page")
	}()
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}
