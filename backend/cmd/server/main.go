package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/devseed"
	"neworigami/internal/httpapi"
	"neworigami/internal/store"
)

//go:embed webdist/*
var embeddedFrontend embed.FS

var (
	version = "0.8.0-dev"
	commit  = "unknown"
)

type backupManifest struct {
	Version   int               `json:"version"`
	CreatedAt time.Time         `json:"created_at"`
	Files     map[string]string `json:"files"`
}

func main() {
	syscall.Umask(0o077)
	logger := configureLogger()
	dataDir := env("DATA_DIR", "./data")
	databasePath := filepath.Join(dataDir, "neworigami.sqlite")

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			source := databasePath
			if len(os.Args) > 2 {
				source = os.Args[2]
			}
			report, err := store.MigrateToCanonical(source)
			if err != nil {
				logger.Error("canonical migration failed", "source", source, "error", err)
				os.Exit(1)
			}
			logger.Info("canonical migration complete", "source_format", report.SourceFormat, "target_format", report.TargetFormat, "database", report.DatabasePath, "backup", report.BackupPath, "projects", report.Projects, "photographs", report.Photographs, "collections", report.Collections, "resources", report.Resources)
			return
		case "migrate-archive":
			if len(os.Args) != 4 {
				logger.Error("migrate-archive requires an input and output JSON path")
				os.Exit(2)
			}
			contents, err := os.ReadFile(os.Args[2])
			if err != nil {
				logger.Error("read legacy archive", "error", err)
				os.Exit(1)
			}
			migrated, err := store.MigrateContentExport(contents)
			if err != nil {
				logger.Error("archive migration failed", "error", err)
				os.Exit(1)
			}
			encoded, err := json.MarshalIndent(migrated, "", "  ")
			if err != nil {
				logger.Error("encode migrated archive", "error", err)
				os.Exit(1)
			}
			temporary := os.Args[3] + ".tmp"
			if err := os.WriteFile(temporary, append(encoded, '\n'), 0o600); err != nil {
				logger.Error("write migrated archive", "error", err)
				os.Exit(1)
			}
			if err := os.Rename(temporary, os.Args[3]); err != nil {
				_ = os.Remove(temporary)
				logger.Error("publish migrated archive", "error", err)
				os.Exit(1)
			}
			logger.Info("archive migration complete", "input", os.Args[2], "output", os.Args[3], "version", migrated.Version)
			return
		case "verify-backup":
			if len(os.Args) < 3 {
				logger.Error("verify-backup requires a backup directory")
				os.Exit(2)
			}
			if err := verifyBackup(os.Args[2]); err != nil {
				logger.Error("backup verification failed", "error", err)
				os.Exit(1)
			}
			logger.Info("backup verified", "path", os.Args[2])
			return
		case "restore-backup":
			if len(os.Args) < 3 {
				logger.Error("restore-backup requires a verified backup directory")
				os.Exit(2)
			}
			if err := restoreBackup(dataDir, os.Args[2]); err != nil {
				logger.Error("backup restore failed", "error", err)
				os.Exit(1)
			}
			logger.Info("backup restored", "path", os.Args[2])
			return
		case "backup":
			st, err := store.Open(databasePath)
			if err != nil {
				logger.Error("open database", "error", err)
				os.Exit(1)
			}
			defer st.Close()
			destination := filepath.Join(dataDir, "backups")
			if len(os.Args) > 2 {
				destination = os.Args[2]
			}
			path, err := createBackup(st, dataDir, destination)
			if err != nil {
				logger.Error("backup failed", "error", err)
				os.Exit(1)
			}
			retention := mustIntEnv(logger, "BACKUP_RETENTION", 2)
			pruneBackups(destination, retention)
			logger.Info("backup complete", "path", path, "retention", retention)
			return
		default:
			logger.Error("unknown command", "command", os.Args[1])
			os.Exit(2)
		}
	}

	appEnv := strings.ToLower(env("APP_ENV", "development"))
	if appEnv != "development" && appEnv != "test" && appEnv != "production" {
		fatal(logger, "APP_ENV must be development, test, or production")
	}
	production := appEnv == "production"
	addr := firstConfigured(os.Getenv("HTTP_ADDR"), os.Getenv("ADDR"), ":8080")
	baseURL := strings.TrimSpace(os.Getenv("BASE_URL"))
	siteAddress := strings.TrimSpace(os.Getenv("SITE_ADDRESS"))
	secret := os.Getenv("SESSION_SECRET")
	setupToken := os.Getenv("SETUP_TOKEN")
	cookieSecure := mustBoolEnv(logger, "COOKIE_SECURE", production)
	trustProxy := mustBoolEnv(logger, "TRUST_PROXY", false)

	if production {
		if len(secret) < 32 {
			fatal(logger, "SESSION_SECRET must contain at least 32 characters in production")
		}
		parsed, err := url.Parse(baseURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
			fatal(logger, "BASE_URL must be an HTTPS origin without a path, query, or fragment")
		}
		// SITE_ADDRESS is retained for the bundled standalone Caddy deployment,
		// but a runtime manager such as Microgarden only needs BASE_URL.
		if siteAddress != "" {
			if strings.Contains(siteAddress, "://") || strings.ContainsAny(siteAddress, "/?#") {
				fatal(logger, "SITE_ADDRESS must contain only the deployed hostname when configured")
			}
			siteURL, err := url.Parse("https://" + siteAddress)
			if err != nil || siteURL.Hostname() == "" || !strings.EqualFold(siteURL.Hostname(), parsed.Hostname()) {
				fatal(logger, "SITE_ADDRESS must match the hostname in BASE_URL when configured")
			}
		}
		if !cookieSecure {
			fatal(logger, "COOKIE_SECURE must be true in production")
		}
	} else {
		if len(secret) < 32 {
			secret = "development-only-session-secret-change-me"
			logger.Warn("using development session secret")
		}
		if baseURL == "" {
			baseURL = defaultBaseURL(addr)
		}
	}

	if err := ensureWritableDirectory(dataDir); err != nil {
		fatal(logger, fmt.Sprintf("DATA_DIR is not writable: %v", err))
	}
	if err := ensureWritableDirectory(filepath.Join(dataDir, "uploads")); err != nil {
		fatal(logger, fmt.Sprintf("uploads directory is not writable: %v", err))
	}
	if err := prepareScratch(dataDir); err != nil {
		fatal(logger, fmt.Sprintf("temporary directory is not usable: %v", err))
	}

	sessionDuration := mustDurationEnv(logger, "SESSION_DURATION", 30*24*time.Hour, false)
	maxImageBytes := mustInt64Env(logger, "MAX_IMAGE_BYTES", 100<<20)
	maxUploadRequestBytes := mustInt64Env(logger, "MAX_UPLOAD_REQUEST_BYTES", 500<<20)
	maxImagePixels := mustInt64Env(logger, "MAX_IMAGE_PIXELS", 120_000_000)
	maxStorageBytes := mustInt64Env(logger, "MAX_STORAGE_BYTES", 50<<30)
	maxAssetBytes := mustInt64Env(logger, "MAX_ASSET_BYTES", 500<<20)
	backupInterval := mustDurationEnv(logger, "BACKUP_INTERVAL", 24*time.Hour, true)
	backupRetention := mustIntEnv(logger, "BACKUP_RETENTION", 2)
	if maxUploadRequestBytes < maxImageBytes || maxUploadRequestBytes < maxAssetBytes {
		fatal(logger, "MAX_UPLOAD_REQUEST_BYTES must be at least MAX_IMAGE_BYTES and MAX_ASSET_BYTES")
	}

	st, err := store.Open(databasePath)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer st.Close()
	if transitions, err := st.ApplyScheduledPublicationTransitions(time.Now().UTC()); err != nil {
		fatal(logger, fmt.Sprintf("apply scheduled publication transitions: %v", err))
	} else if transitions.Changed() {
		logger.Info("scheduled publication transitions applied at startup",
			"projects_published", transitions.ProjectsPublished,
			"projects_archived", transitions.ProjectsArchived,
			"exhibitions_published", transitions.ExhibitionsPublished,
			"exhibitions_archived", transitions.ExhibitionsArchived)
	}
	devSeedUser := mustBoolEnv(logger, "DEV_SEED_USER", false)
	if devSeedUser {
		if appEnv != "development" {
			fatal(logger, "DEV_SEED_USER may only be enabled when APP_ENV=development")
		}
		_, created, err := devseed.EnsureDevUser(st)
		if err != nil {
			fatal(logger, fmt.Sprintf("seed development user: %v", err))
		}
		logger.Info("development user ready", "username", devseed.Username, "created", created)
	}
	if production && st.UserCount() == 0 && len(setupToken) < 24 {
		fatal(logger, "SETUP_TOKEN must contain at least 24 characters until the first owner account is created")
	}

	sessions, err := auth.NewSessionManager(secret, cookieSecure)
	if err != nil {
		logger.Error("configure sessions", "error", err)
		os.Exit(1)
	}
	sessions.SetLifetime(sessionDuration)
	staticFS, err := fs.Sub(embeddedFrontend, "webdist")
	if err != nil {
		logger.Error("load embedded frontend", "error", err)
		os.Exit(1)
	}
	server := httpapi.New(httpapi.Config{
		SetupToken: setupToken, AppEnv: appEnv, DataDir: dataDir, BaseURL: baseURL, DevFrontendURL: strings.TrimSpace(os.Getenv("DEV_FRONTEND_URL")), Logger: logger,
		StaticFS: staticFS, Version: version, Commit: commit,
		MaxImageBytes:         maxImageBytes,
		MaxUploadRequestBytes: maxUploadRequestBytes,
		MaxImagePixels:        maxImagePixels,
		MaxStorageBytes:       maxStorageBytes,
		MaxAssetBytes:         maxAssetBytes,
		LastFMAPIKey:          strings.TrimSpace(os.Getenv("LASTFM_API_KEY")),
		LastFMUserAgent:       firstConfigured(strings.TrimSpace(os.Getenv("LASTFM_USER_AGENT")), "neworigami/"+version+" ("+baseURL+")"),
		TrustProxy:            trustProxy,
	}, st, sessions)

	httpServer := &http.Server{
		Addr: addr, Handler: server.Handler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 10 * time.Minute, WriteTimeout: 10 * time.Minute, IdleTimeout: 120 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	backupContext, cancelBackups := context.WithCancel(context.Background())
	defer cancelBackups()
	if backupInterval > 0 {
		go automaticBackups(backupContext, logger, st, dataDir, backupInterval, backupRetention)
	}
	publicationContext, cancelPublications := context.WithCancel(context.Background())
	defer cancelPublications()
	go automaticPublicationTransitions(publicationContext, logger, st, 30*time.Second)

	errorsChannel := make(chan error, 1)
	go func() {
		logger.Info("neworigami listening", "address", addr, "data_dir", dataDir, "database", databasePath, "version", version, "commit", commit, "trust_proxy", trustProxy)
		errorsChannel <- httpServer.ListenAndServe()
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	select {
	case signalValue := <-signals:
		logger.Info("shutdown requested", "signal", signalValue.String())
	case err := <-errorsChannel:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped", "error", err)
			os.Exit(1)
		}
		return
	}
	server.BeginShutdown()
	cancelBackups()
	cancelPublications()
	shutdownContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownContext); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		_ = httpServer.Close()
		os.Exit(1)
	}
	logger.Info("shutdown complete")
}

func configureLogger() *slog.Logger {
	options := &slog.HandlerOptions{Level: slog.LevelInfo}
	if strings.EqualFold(os.Getenv("LOG_FORMAT"), "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, options))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, options))
}

func fatal(logger *slog.Logger, message string) {
	logger.Error(message)
	os.Exit(1)
}

func automaticPublicationTransitions(ctx context.Context, logger *slog.Logger, st *store.Store, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			result, err := st.ApplyScheduledPublicationTransitions(now.UTC())
			if err != nil {
				logger.Error("scheduled publication transition failed", "error", err)
				continue
			}
			if result.Changed() {
				logger.Info("scheduled publication transitions applied",
					"projects_published", result.ProjectsPublished,
					"projects_archived", result.ProjectsArchived,
					"exhibitions_published", result.ExhibitionsPublished,
					"exhibitions_archived", result.ExhibitionsArchived)
			}
		}
	}
}

func automaticBackups(ctx context.Context, logger *slog.Logger, st *store.Store, dataDir string, interval time.Duration, retention int) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			path, err := createBackup(st, dataDir, filepath.Join(dataDir, "backups"))
			if err != nil {
				logger.Error("automatic backup failed", "error", err)
				continue
			}
			logger.Info("automatic backup complete", "path", path)
			pruneBackups(filepath.Join(dataDir, "backups"), retention)
		}
	}
}

func createBackup(st *store.Store, dataDir, root string) (string, error) {
	if err := st.IntegrityCheck(); err != nil {
		return "", fmt.Errorf("database integrity check before backup: %w", err)
	}
	if root == "" {
		return "", errors.New("backup root is required")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	baseName := "neworigami-" + time.Now().UTC().Format("20060102T150405Z")
	name := baseName
	for suffix := 2; ; suffix++ {
		if _, err := os.Stat(filepath.Join(root, name)); errors.Is(err, os.ErrNotExist) {
			break
		}
		name = fmt.Sprintf("%s-%d", baseName, suffix)
	}
	temporary := filepath.Join(root, "."+name+".tmp")
	final := filepath.Join(root, name)
	_ = os.RemoveAll(temporary)
	if err := os.MkdirAll(temporary, 0o700); err != nil {
		return "", err
	}
	defer os.RemoveAll(temporary)
	if err := st.Backup(filepath.Join(temporary, "neworigami.sqlite")); err != nil {
		return "", err
	}
	files := map[string]string{}
	if err := copyTreeWithChecksums(filepath.Join(dataDir, "uploads"), filepath.Join(temporary, "uploads"), files); err != nil {
		return "", err
	}
	if checksum, err := checksumFile(filepath.Join(temporary, "neworigami.sqlite")); err == nil {
		files["neworigami.sqlite"] = checksum
	} else {
		return "", err
	}
	manifest := backupManifest{Version: 1, CreatedAt: time.Now().UTC(), Files: files}
	contents, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(temporary, "manifest.json"), contents, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(temporary, final); err != nil {
		return "", err
	}
	return final, verifyBackup(final)
}

func copyTreeWithChecksums(sourceRoot, destinationRoot string, files map[string]string) error {
	if _, err := os.Stat(sourceRoot); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(sourceRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(sourceRoot, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(destinationRoot, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o700)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if err := copyFile(path, destination); err != nil {
			return err
		}
		checksum, err := checksumFile(destination)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(filepath.Join("uploads", relative))] = checksum
		return nil
	})
}

func copyFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func checksumFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func verifyBackup(path string) error {
	contents, err := os.ReadFile(filepath.Join(path, "manifest.json"))
	if err != nil {
		return err
	}
	var manifest backupManifest
	if err := json.Unmarshal(contents, &manifest); err != nil {
		return err
	}
	if manifest.Version != 1 || len(manifest.Files) == 0 {
		return errors.New("backup manifest is invalid or empty")
	}
	for relative, expected := range manifest.Files {
		clean := filepath.Clean(filepath.FromSlash(relative))
		if clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || clean == ".." {
			return fmt.Errorf("unsafe manifest path %q", relative)
		}
		actual, err := checksumFile(filepath.Join(path, clean))
		if err != nil {
			return fmt.Errorf("verify %s: %w", relative, err)
		}
		if actual != expected {
			return fmt.Errorf("checksum mismatch for %s", relative)
		}
	}
	return nil
}

func restoreBackup(dataDir, snapshot string) error {
	if err := verifyBackup(snapshot); err != nil {
		return fmt.Errorf("verify snapshot: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	databasePath := filepath.Join(dataDir, "neworigami.sqlite")
	if _, err := os.Stat(databasePath); err == nil {
		current, openErr := store.Open(databasePath)
		if openErr != nil {
			return fmt.Errorf("open current database: %w", openErr)
		}
		_, backupErr := createBackup(current, dataDir, filepath.Join(dataDir, "backups"))
		closeErr := current.Close()
		if backupErr != nil {
			return fmt.Errorf("create pre-restore snapshot: %w", backupErr)
		}
		if closeErr != nil {
			return closeErr
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	staging := filepath.Join(dataDir, ".restore-"+time.Now().UTC().Format("20060102T150405.000000000Z"))
	defer os.RemoveAll(staging)
	if err := os.MkdirAll(filepath.Join(staging, "uploads"), 0o700); err != nil {
		return err
	}
	stagedDatabase := filepath.Join(staging, "neworigami.sqlite")
	if err := copyFile(filepath.Join(snapshot, "neworigami.sqlite"), stagedDatabase); err != nil {
		return err
	}
	if err := copyTreeWithChecksums(filepath.Join(snapshot, "uploads"), filepath.Join(staging, "uploads"), map[string]string{}); err != nil {
		return err
	}
	check, err := store.Open(stagedDatabase)
	if err != nil {
		return fmt.Errorf("open staged database: %w", err)
	}
	if err := check.IntegrityCheck(); err != nil {
		_ = check.Close()
		return fmt.Errorf("staged database integrity: %w", err)
	}
	if err := check.Close(); err != nil {
		return err
	}
	_ = os.Remove(stagedDatabase + "-wal")
	_ = os.Remove(stagedDatabase + "-shm")

	tag := time.Now().UTC().Format("20060102T150405.000000000Z")
	currentUploads := filepath.Join(dataDir, "uploads")
	oldUploads := filepath.Join(dataDir, ".uploads-before-restore-"+tag)
	if _, err := os.Stat(currentUploads); err == nil {
		if err := os.Rename(currentUploads, oldUploads); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(filepath.Join(staging, "uploads"), currentUploads); err != nil {
		_ = os.Rename(oldUploads, currentUploads)
		return err
	}

	oldDatabase := filepath.Join(dataDir, ".neworigami-before-restore-"+tag+".sqlite")
	_ = os.Remove(databasePath + "-wal")
	_ = os.Remove(databasePath + "-shm")
	if _, err := os.Stat(databasePath); err == nil {
		if err := os.Rename(databasePath, oldDatabase); err != nil {
			_ = os.RemoveAll(currentUploads)
			_ = os.Rename(oldUploads, currentUploads)
			return err
		}
	}
	if err := os.Rename(stagedDatabase, databasePath); err != nil {
		_ = os.Rename(oldDatabase, databasePath)
		_ = os.RemoveAll(currentUploads)
		_ = os.Rename(oldUploads, currentUploads)
		return err
	}
	_ = os.Remove(oldDatabase)
	_ = os.RemoveAll(oldUploads)
	return nil
}

func pruneBackups(root string, retention int) {
	if retention < 1 {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	paths := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "neworigami-") {
			paths = append(paths, filepath.Join(root, entry.Name()))
		}
	}
	sort.Strings(paths)
	for len(paths) > retention {
		_ = os.RemoveAll(paths[0])
		paths = paths[1:]
	}
}

func defaultBaseURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
}

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func firstConfigured(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func ensureWritableDirectory(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	probe, err := os.CreateTemp(path, ".write-test-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Remove(name)
}

func mustBoolEnv(logger *slog.Logger, name string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		fatal(logger, fmt.Sprintf("%s must be true or false", name))
	}
	return parsed
}

func mustDurationEnv(logger *slog.Logger, name string, fallback time.Duration, allowZero bool) time.Duration {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed < 0 || (!allowZero && parsed == 0) {
		fatal(logger, fmt.Sprintf("%s must be a valid positive duration", name))
	}
	return parsed
}

func mustInt64Env(logger *slog.Logger, name string, fallback int64) int64 {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 1 {
		fatal(logger, fmt.Sprintf("%s must be a positive integer", name))
	}
	return parsed
}

func mustIntEnv(logger *slog.Logger, name string, fallback int) int {
	value := mustInt64Env(logger, name, int64(fallback))
	if int64(int(value)) != value {
		fatal(logger, fmt.Sprintf("%s is too large", name))
	}
	return int(value)
}

// prepareScratch makes sure TMPDIR (and ImageMagick's MAGICK_TEMPORARY_PATH)
// exist and are writable. When either sits inside DATA_DIR it is emptied
// first: a container restart would otherwise keep the leftovers of
// interrupted uploads and conversions forever.
func prepareScratch(dataDir string) error {
	data, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, dir := range []string{os.TempDir(), os.Getenv("MAGICK_TEMPORARY_PATH")} {
		if dir == "" {
			continue
		}
		dir, err := filepath.Abs(dir)
		if err != nil || seen[dir] {
			continue
		}
		seen[dir] = true
		if inside, _ := filepath.Rel(data, dir); dir != data && inside != "" && !strings.HasPrefix(inside, "..") {
			entries, _ := os.ReadDir(dir)
			for _, entry := range entries {
				_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
			}
		}
		if err := ensureWritableDirectory(dir); err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
	}
	return nil
}
