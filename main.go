package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type launchOptions struct {
	background bool
	noBrowser  bool
}

var currentLaunchOptions launchOptions

func main() {
	currentLaunchOptions = parseLaunchOptions(os.Args[1:])

	exePath, err := os.Executable()
	if err != nil {
		fatalStartup("Could not locate the executable path.", err)
		return
	}
	exeDir := filepath.Dir(exePath)
	configPath := filepath.Join(exeDir, "config.json")

	createdConfig, err := EnsureConfigFile(configPath)
	if err != nil {
		fatalStartup("Could not create config.json next to the executable.", err)
		return
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		fatalStartup("Could not read config.json.", err)
		return
	}

	dataDir, err := ensureDataDir(exeDir)
	if err != nil {
		fatalStartup("Could not prepare a writable data folder.", err)
		return
	}

	logPath := resolveDataPath(cfg.LogFile, exeDir, dataDir)
	cachePath := resolveDataPath(cfg.CacheFile, exeDir, dataDir)

	logger, closer, err := newLogger(logPath)
	if err != nil {
		fatalStartup("Could not open the log file.", err)
		return
	}
	defer closer.Close()
	if currentLaunchOptions.background {
		logger.Printf("background launch mode enabled")
	}

	app, err := NewApp(cfg, configPath, exeDir, dataDir, cachePath, logPath, logger)
	if err != nil {
		fatalStartup("Could not initialize the app.", err)
		return
	}

	if err := app.loadCache(); err != nil {
		logger.Printf("cache load failed: %v", err)
	}

	listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", cfg.Host, cfg.Port))
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "address already in use") || strings.Contains(lower, "only one usage") {
			message := fmt.Sprintf("Port %d is already in use.\n\nClose the other app using that port or change the port in config.json.", cfg.Port)
			logger.Printf("startup blocked: port %d is already in use", cfg.Port)
			notifyError("Tech News Display already running?", message)
			return
		}
		fatalStartup("Could not start the local server.", err)
		return
	}
	defer listener.Close()

	logger.Printf("starting %s", cfg.AppName)
	logger.Printf("local display URL: %s", app.localDisplayURL)
	if app.lanDisplayURL != "" {
		logger.Printf("LAN display URL: %s", app.lanDisplayURL)
	}
	if createdConfig {
		logger.Printf("created default config at %s", configPath)
	}

	app.Start(listener)

	if cfg.OpenStatusPageOnLaunch && !currentLaunchOptions.noBrowser {
		go func() {
			time.Sleep(750 * time.Millisecond)
			_ = openBrowser(app.localStatusURL)
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		sig := <-sigCh
		logger.Printf("received signal %s", sig.String())
		app.Stop("system signal")
	}()

	<-app.Done()
}

func parseLaunchOptions(args []string) launchOptions {
	opts := launchOptions{}
	for _, arg := range args {
		switch strings.ToLower(strings.TrimSpace(arg)) {
		case "--background", "/background", "--boot", "/boot":
			opts.background = true
			opts.noBrowser = true
		case "--no-browser", "/no-browser":
			opts.noBrowser = true
		}
	}

	if truthyEnv("TECH_NEWS_DISPLAY_BACKGROUND") {
		opts.background = true
		opts.noBrowser = true
	}
	if truthyEnv("TECH_NEWS_DISPLAY_NO_BROWSER") {
		opts.noBrowser = true
	}

	return opts
}

func truthyEnv(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func fatalStartup(message string, err error) {
	full := message
	if err != nil {
		full += "\n\n" + err.Error()
	}
	notifyError("Tech News Display error", full)
}

func notifyError(title, message string) {
	if currentLaunchOptions.background {
		writeStartupError(title, message)
		return
	}
	showErrorDialog(title, message)
}

func writeStartupError(title, message string) {
	for _, path := range startupErrorLogCandidates() {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			continue
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			continue
		}
		_, _ = fmt.Fprintf(file, "%s %s\n%s\n\n", time.Now().Format(time.RFC3339), title, message)
		_ = file.Close()
		return
	}
}

func startupErrorLogCandidates() []string {
	paths := []string{}
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		paths = append(paths, filepath.Join(filepath.Dir(exePath), "data", "startup-error.log"))
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		paths = append(paths, filepath.Join(localAppData, "TechNewsDisplay", "startup-error.log"))
	}
	paths = append(paths, filepath.Join(os.TempDir(), "TechNewsDisplay-startup-error.log"))
	return paths
}

func ensureDataDir(exeDir string) (string, error) {
	candidates := []string{filepath.Join(exeDir, "data")}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		candidates = append(candidates, filepath.Join(localAppData, "TechNewsDisplay"))
	}

	for _, candidate := range candidates {
		if err := os.MkdirAll(candidate, 0o755); err != nil {
			continue
		}
		testFile := filepath.Join(candidate, ".write-test")
		if err := os.WriteFile(testFile, []byte("ok"), 0o644); err != nil {
			continue
		}
		_ = os.Remove(testFile)
		return candidate, nil
	}

	return "", errors.New("no writable data folder was available")
}

func resolveDataPath(value, exeDir, dataDir string) string {
	if filepath.IsAbs(value) {
		return value
	}
	cleaned := filepath.Clean(value)
	if strings.HasPrefix(cleaned, "data"+string(filepath.Separator)) || cleaned == "data" {
		return filepath.Join(exeDir, cleaned)
	}
	return filepath.Join(dataDir, cleaned)
}

func newLogger(logPath string) (*log.Logger, io.Closer, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, nil, err
	}

	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, err
	}

	return log.New(file, "", log.LstdFlags), file, nil
}
