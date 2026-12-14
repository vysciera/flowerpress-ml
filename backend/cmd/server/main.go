// Command neworigami runs Flowerpress: one process, one owner, everything
// persistent under DATA_DIR.
package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"neworigami/internal/archive"
	"neworigami/internal/auth"
	"neworigami/internal/backup"
	"neworigami/internal/httpapi"
	"neworigami/internal/media"
	"neworigami/internal/store"
)

var (
	version = "0.9.0-dev"
	commit  = "unknown"
)

//go:embed all:webdist
var webdist embed.FS

func main() {
	format := os.Getenv("LOG_FORMAT")
	var log *slog.Logger
	if format == "json" {
		log = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	} else {
		log = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(log)
	case "version":
		fmt.Printf("neworigami %s (%s)\n", version, commit)
	case "backup":
		err = runBackup(args[1:])
	case "verify-backup":
		err = runVerify(args[1:])
	case "restore-backup":
		err = runRestore(args[1:])
	case "rehearse":
		err = runRehearse(args[1:])
	case "import":
		err = runImport(args[1:])
	case "static-export":
		err = runStaticExport(args[1:])
	default:
		err = fmt.Errorf("unknown command %q (serve, backup [dir], verify-backup <path>, restore-backup <path>, rehearse <snapshot|export.zip>, import <export.zip>, static-export <out.zip>, version)", cmd)
	}
	if err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func dataDir() string { return env("DATA_DIR", "./data") }

func serve(log *slog.Logger) error {
	production := env("APP_ENV", "production") == "production"
	addr := env("HTTP_ADDR", env("ADDR", ":8080"))
	data := dataDir()
	baseURL := env("BASE_URL", "")
	if production && baseURL == "" {
		return errors.New("BASE_URL is required in production")
	}
	if baseURL == "" {
		baseURL = "http://localhost" + addr
	}
	secure := env("COOKIE_SECURE", strconv.FormatBool(production)) == "true"
	if production && !strings.HasPrefix(baseURL, "https://") && env("ALLOW_INSECURE_BASE_URL", "") != "1" {
		return errors.New("BASE_URL must be https:// in production")
	}
	if production && !secure && env("ALLOW_INSECURE_BASE_URL", "") != "1" {
		return errors.New("COOKIE_SECURE must be true in production")
	}
	secret := env("SESSION_SECRET", "")
	if !production && secret == "" {
		secret = "development-only-session-secret-not-for-production"
	}
	lifetime, err := time.ParseDuration(env("SESSION_DURATION", "720h"))
	if err != nil {
		return fmt.Errorf("SESSION_DURATION: %w", err)
	}
	cookies, err := auth.NewCookies(secret, secure, lifetime)
	if err != nil {
		return err
	}
	for _, dir := range []string{data, filepath.Join(data, "objects"), filepath.Join(data, "renditions"), filepath.Join(data, "backups")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("DATA_DIR is not writable: %w", err)
		}
	}
	if err := prepareScratch(data); err != nil {
		return fmt.Errorf("temporary directory: %w", err)
	}
	st, err := store.Open(filepath.Join(data, "flowerpress.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	setupToken := env("SETUP_TOKEN", "")
	if !st.HasOwner() {
		if production && len(setupToken) < 24 {
			return errors.New("SETUP_TOKEN must contain at least 24 characters until the first owner account is created")
		}
		if !production && env("DEV_SEED_USER", "") == "1" {
			if err := seedDevOwner(st); err != nil {
				return err
			}
			log.Info("development owner created", "username", "dev", "password", "flowerpress123")
		}
	}
	maxUpload, _ := strconv.ParseInt(env("MAX_UPLOAD_REQUEST_BYTES", strconv.Itoa(500<<20)), 10, 64)
	tools := media.FindTools(os.Getenv("IMAGEMAGICK_BIN"), os.Getenv("FFMPEG_BIN"))
	var web fs.FS
	if sub, err := fs.Sub(webdist, "webdist"); err == nil {
		if _, err := fs.Stat(sub, "index.html"); err == nil {
			web = sub
		}
	}
	server := httpapi.New(httpapi.Config{
		DataDir: data, BaseURL: baseURL, SetupToken: setupToken, TrustProxy: env("TRUST_PROXY", "false") == "true",
		MaxUploadBytes: maxUpload, Development: !production, DevFrontendURL: os.Getenv("DEV_FRONTEND_URL"),
		Version: version, Commit: commit, LastFMAPIKey: os.Getenv("LASTFM_API_KEY"),
	}, st, &media.Library{Root: data}, tools, cookies, log, web)

	interval, err := time.ParseDuration(env("BACKUP_INTERVAL", "24h"))
	if err != nil {
		return fmt.Errorf("BACKUP_INTERVAL: %w", err)
	}
	retention, _ := strconv.Atoi(env("BACKUP_RETENTION", "2"))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	work, cancelWork := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		server.Run(work, interval, retention)
		close(done)
	}()

	httpServer := &http.Server{Addr: addr, Handler: server.Handler(), ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 1 << 20}
	errs := make(chan error, 1)
	go func() {
		log.Info("flowerpress listening", "address", addr, "data_dir", data, "version", version,
			"imagemagick", tools.ImageMagick != "", "ffmpeg", tools.FFmpeg != "")
		errs <- httpServer.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		log.Info("shutdown requested")
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			cancelWork()
			return err
		}
	}
	server.Drain()
	shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err = httpServer.Shutdown(shutdown)
	cancelWork()
	<-done
	log.Info("shutdown complete")
	return err
}

func seedDevOwner(st *store.Store) error {
	hash, err := auth.HashPassword("flowerpress123")
	if err != nil {
		return err
	}
	_, recovery, err := auth.NewRecoveryKey()
	if err != nil {
		return err
	}
	_, err = st.CreateOwner("dev", hash, recovery)
	return err
}

// prepareScratch makes sure TMPDIR (and ImageMagick's MAGICK_TEMPORARY_PATH)
// exist and are writable, emptying them when they sit inside DATA_DIR.
func prepareScratch(data string) error {
	abs, err := filepath.Abs(data)
	if err != nil {
		return err
	}
	for _, dir := range []string{os.TempDir(), os.Getenv("MAGICK_TEMPORARY_PATH")} {
		if dir == "" {
			continue
		}
		if !filepath.IsAbs(dir) {
			return fmt.Errorf("%q must be an absolute path", dir)
		}
		if rel, err := filepath.Rel(abs, dir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				_ = os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func runBackup(args []string) error {
	dir := filepath.Join(dataDir(), "backups")
	if len(args) > 0 {
		dir = args[0]
	}
	st, err := store.Open(filepath.Join(dataDir(), "flowerpress.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	info, err := backup.Create(st, &media.Library{Root: dataDir()}, dir, 0)
	if err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d objects)\n", filepath.Join(dir, info.Name), info.Objects)
	return nil
}

func runVerify(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: neworigami verify-backup <path>")
	}
	m, err := backup.Verify(args[0])
	if err != nil {
		return err
	}
	fmt.Printf("ok: %d objects, schema %d, made %s\n", len(m.Objects), m.Schema, m.CreatedAt.Format(time.RFC3339))
	return nil
}

func runRestore(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: neworigami restore-backup <path> (with the server stopped)")
	}
	if err := backup.Restore(args[0], dataDir()); err != nil {
		return err
	}
	fmt.Println("restored; renditions are regenerated when the server starts")
	return nil
}

func printReport(rep archive.Report) {
	raw, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(raw))
}

// runRehearse checks that a snapshot directory or an export ZIP would
// restore, without touching the archive.
func runRehearse(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: neworigami rehearse <snapshot directory | export.zip>")
	}
	scratch, err := os.MkdirTemp("", "neworigami-rehearse-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	step := func(s string) { fmt.Fprintln(os.Stderr, "…", s) }
	var rep archive.Report
	if info, err := os.Stat(args[0]); err == nil && info.IsDir() {
		rep, _ = archive.RehearseSnapshot(args[0], scratch, step)
	} else {
		rep, _ = archive.RehearseExport(args[0], filepath.Base(args[0]), scratch, step)
	}
	printReport(rep)
	if !rep.Restorable {
		return errors.New("not restorable")
	}
	return nil
}

// runImport fills a new archive (no owner yet) from an export ZIP. Run it
// before the first start, or with the server stopped.
func runImport(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: neworigami import <export.zip> (into an archive with no owner, server stopped)")
	}
	data := dataDir()
	for _, dir := range []string{data, filepath.Join(data, "objects"), filepath.Join(data, "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	st, err := store.Open(filepath.Join(data, "flowerpress.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	rep, err := archive.Import(st, &media.Library{Root: data}, args[0], filepath.Base(args[0]), filepath.Join(data, "tmp"),
		func(s string) { fmt.Fprintln(os.Stderr, "…", s) })
	printReport(rep)
	if err != nil {
		return err
	}
	st.Audit("archive.import", filepath.Base(args[0]), rep.Summary.Owner, "")
	fmt.Println("imported; renditions are made when the server starts. Sign in as", rep.Summary.Owner)
	return nil
}

// runStaticExport writes the static site (what an anonymous visitor sees)
// to a ZIP file. It reads the archive; the server may keep running.
func runStaticExport(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: neworigami static-export <out.zip>")
	}
	data := dataDir()
	st, err := store.Open(filepath.Join(data, "flowerpress.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	cookies, err := auth.NewCookies(hex.EncodeToString(secret), true, time.Hour)
	if err != nil {
		return err
	}
	srv := httpapi.New(httpapi.Config{DataDir: data, BaseURL: env("BASE_URL", "")}, st, &media.Library{Root: data},
		media.Tools{}, cookies, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	out, err := os.OpenFile(args[0], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	rep, err := srv.WriteStaticSite(out)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(args[0])
		return err
	}
	fmt.Printf("wrote %s: %d pages, %d files", args[0], len(rep.Pages), len(rep.Files))
	if rep.Pending > 0 {
		fmt.Printf(", %d image(s) left out because their renditions aren't ready", rep.Pending)
	}
	fmt.Println()
	return nil
}
