package httpapi

import (
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

type Config struct {
	SetupToken            string
	AppEnv                string
	DataDir               string
	BaseURL               string
	DevFrontendURL        string
	Logger                *slog.Logger
	StaticFS              fs.FS
	Version               string
	Commit                string
	MaxImageBytes         int64
	MaxUploadRequestBytes int64
	MaxImagePixels        int64
	MaxStorageBytes       int64
	MaxAssetBytes         int64
	LastFMAPIKey          string
	LastFMAPIURL          string
	LastFMUserAgent       string
	HTTPClient            *http.Client
	TrustProxy            bool
}

type Server struct {
	config     Config
	store      *store.Store
	sessions   *auth.SessionManager
	mux        *http.ServeMux
	startedAt  time.Time
	limiter    *rateLimiter
	imageQueue chan struct{}
	mediaMu    sync.Mutex
	restoring  atomic.Bool
	draining   atomic.Bool
	httpClient *http.Client
}

func New(config Config, st *store.Store, sessions *auth.SessionManager) *Server {
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	if config.MaxImageBytes <= 0 {
		config.MaxImageBytes = 100 << 20
	}
	if config.MaxUploadRequestBytes <= 0 {
		config.MaxUploadRequestBytes = 500 << 20
	}
	if config.MaxImagePixels <= 0 {
		config.MaxImagePixels = 120_000_000
	}
	if config.MaxStorageBytes <= 0 {
		config.MaxStorageBytes = 50 << 30
	}
	if config.MaxAssetBytes <= 0 {
		config.MaxAssetBytes = 500 << 20
	}
	if config.Version == "" {
		config.Version = "0.5.3"
	}
	if config.Commit == "" {
		config.Commit = "unknown"
	}
	if strings.TrimSpace(config.LastFMAPIURL) == "" {
		config.LastFMAPIURL = "https://ws.audioscrobbler.com/2.0/"
	}
	if strings.TrimSpace(config.LastFMUserAgent) == "" {
		config.LastFMUserAgent = "neworigami/" + config.Version
	}
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	s := &Server{config: config, store: st, sessions: sessions, mux: http.NewServeMux(), startedAt: time.Now().UTC(), limiter: newRateLimiter(), imageQueue: make(chan struct{}, 1), httpClient: client}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.recoverPanic(s.securityHeaders(s.csrfCookie(s.logRequests(s.publicationTransitions(s.mux)))))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /readyz", s.ready)
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/session", s.getSession)
	s.mux.HandleFunc("GET /favicon.ico", s.serveFavicon)
	s.mux.HandleFunc("POST /api/register", s.rateLimit("register", 5, 15*time.Minute, s.requireCSRF(s.register)))
	s.mux.HandleFunc("POST /api/login", s.rateLimit("login", 8, 15*time.Minute, s.requireCSRF(s.login)))
	s.mux.HandleFunc("POST /api/logout", s.requireCSRF(s.logout))
	s.mux.HandleFunc("POST /api/password-reset/verify", s.rateLimit("password-reset-verify", 6, 15*time.Minute, s.requireCSRF(s.passwordResetVerify)))
	s.mux.HandleFunc("POST /api/password-reset", s.rateLimit("password-reset", 4, 15*time.Minute, s.requireCSRF(s.passwordReset)))

	s.mux.HandleFunc("GET /api/projects", s.listProjects)
	s.mux.HandleFunc("GET /api/articles", s.listArticles)
	s.mux.HandleFunc("GET /api/house", s.houseTopology)
	s.mux.HandleFunc("GET /api/account/house", s.requireUser(s.houseTopologyAdmin))
	s.mux.HandleFunc("PUT /api/account/house", s.requireCSRF(s.requireUser(s.updateHouseTopology)))
	s.mux.HandleFunc("GET /api/projects/{slug}", s.getProject)
	s.mux.HandleFunc("GET /api/articles/{slug}", s.getProject)
	s.mux.HandleFunc("POST /api/projects/{slug}/unlock", s.rateLimit("project-unlock", 12, 15*time.Minute, s.requireCSRF(s.unlockProject)))
	s.mux.HandleFunc("POST /api/articles/{slug}/unlock", s.rateLimit("article-unlock", 12, 15*time.Minute, s.requireCSRF(s.unlockProject)))
	s.mux.HandleFunc("POST /api/projects", s.requireCSRF(s.requireUser(s.createProject)))
	s.mux.HandleFunc("POST /api/articles", s.requireCSRF(s.requireUser(s.createProject)))
	s.mux.HandleFunc("PUT /api/projects/{slug}", s.requireCSRF(s.requireUser(s.updateProject)))
	s.mux.HandleFunc("PUT /api/articles/{slug}", s.requireCSRF(s.requireUser(s.updateProject)))
	s.mux.HandleFunc("DELETE /api/projects/{slug}", s.requireCSRF(s.requireUser(s.deleteProject)))
	s.mux.HandleFunc("DELETE /api/articles/{slug}", s.requireCSRF(s.requireUser(s.deleteProject)))
	s.mux.HandleFunc("POST /api/projects/{slug}/duplicate", s.requireCSRF(s.requireUser(s.duplicateProject)))
	s.mux.HandleFunc("GET /api/projects/{slug}/revisions", s.requireUser(s.listProjectRevisions))
	s.mux.HandleFunc("POST /api/projects/{slug}/revisions/{revision}", s.requireCSRF(s.requireUser(s.restoreProjectRevision)))
	s.mux.HandleFunc("GET /api/projects/{slug}/assets/{asset}/content", s.serveProjectAsset)
	s.mux.HandleFunc("GET /api/projects/{slug}/assets/{asset}/download", s.downloadProjectAsset)
	s.mux.HandleFunc("GET /api/projects/{slug}/assets/{asset}/play", s.playProjectAsset)
	s.mux.HandleFunc("GET /api/projects/{slug}/assets/{asset}/waveform", s.waveformProjectAsset)
	s.mux.HandleFunc("GET /api/projects/{slug}/contact-sheet", s.contactSheet)

	s.mux.HandleFunc("GET /api/about", s.getAbout)
	s.mux.HandleFunc("GET /api/admin/about", s.requireUser(s.getAboutAdmin))
	s.mux.HandleFunc("PUT /api/admin/about", s.requireCSRF(s.requireUser(s.updateAbout)))
	s.mux.HandleFunc("GET /api/admin/about/revisions", s.requireUser(s.listAboutRevisions))
	s.mux.HandleFunc("POST /api/admin/about/revisions/{revision}", s.requireCSRF(s.requireUser(s.restoreAboutRevision)))

	s.mux.HandleFunc("GET /api/account", s.requireUser(s.getAccount))
	s.mux.HandleFunc("PUT /api/account/username", s.requireCSRF(s.requireUser(s.updateUsername)))
	s.mux.HandleFunc("POST /api/account/photo", s.requireCSRF(s.requireUser(s.updateUserPhoto)))
	s.mux.HandleFunc("POST /api/account/favicon", s.requireCSRF(s.requireUser(s.updateFavicon)))
	s.mux.HandleFunc("DELETE /api/account/photo", s.requireCSRF(s.requireUser(s.deleteUserPhoto)))
	s.mux.HandleFunc("PUT /api/account/password", s.requireCSRF(s.requireUser(s.updatePassword)))
	s.mux.HandleFunc("POST /api/account/recovery-key", s.requireCSRF(s.requireUser(s.regenerateRecoveryKey)))
	s.mux.HandleFunc("GET /api/account/revision-retention", s.requireUser(s.getRevisionRetention))
	s.mux.HandleFunc("PUT /api/account/revision-retention", s.requireCSRF(s.requireUser(s.updateRevisionRetention)))
	s.mux.HandleFunc("DELETE /api/account/projects", s.requireCSRF(s.requireUser(s.deleteAllProjects)))
	s.mux.HandleFunc("DELETE /api/account", s.requireCSRF(s.requireUser(s.deleteAccount)))
	s.mux.HandleFunc("GET /api/media", s.requireUser(s.listMedia))
	s.mux.HandleFunc("POST /api/media", s.requireCSRF(s.requireUser(s.uploadMedia)))
	s.mux.HandleFunc("PUT /api/media/{id}", s.requireCSRF(s.requireUser(s.updateMedia)))
	s.mux.HandleFunc("POST /api/media/{id}/replace", s.requireCSRF(s.requireUser(s.replaceMedia)))
	s.mux.HandleFunc("POST /api/media/{id}/photograph", s.requireCSRF(s.requireUser(s.createPhotographFromMedia)))
	s.mux.HandleFunc("DELETE /api/media/{id}", s.requireCSRF(s.requireUser(s.deleteMedia)))
	s.mux.HandleFunc("GET /api/account/resources", s.requireUser(s.listOntology))
	s.mux.HandleFunc("GET /api/account/resource-catalog", s.requireUser(s.resourceCatalog))
	s.mux.HandleFunc("GET /api/account/collections", s.requireUser(s.listCollections))
	s.mux.HandleFunc("POST /api/account/collections", s.requireCSRF(s.requireUser(s.createCollection)))
	s.mux.HandleFunc("GET /api/account/collections/{id}", s.requireUser(s.getCollection))
	s.mux.HandleFunc("PUT /api/account/collections/{id}", s.requireCSRF(s.requireUser(s.updateCollection)))
	s.mux.HandleFunc("DELETE /api/account/collections/{id}", s.requireCSRF(s.requireUser(s.deleteCollection)))
	s.mux.HandleFunc("POST /api/account/resource-relationships", s.requireCSRF(s.requireUser(s.createResourceRelationship)))
	s.mux.HandleFunc("PUT /api/account/resource-relationships/{id}", s.requireCSRF(s.requireUser(s.updateResourceRelationship)))
	s.mux.HandleFunc("DELETE /api/account/resource-relationships/{id}", s.requireCSRF(s.requireUser(s.deleteResourceRelationship)))
	s.mux.HandleFunc("GET /api/photographs", s.requireUser(s.listPhotographs))
	s.mux.HandleFunc("PUT /api/photographs/{id}", s.requireCSRF(s.requireUser(s.updatePhotograph)))
	s.mux.HandleFunc("DELETE /api/photographs/{id}", s.requireCSRF(s.requireUser(s.deletePhotograph)))
	s.mux.HandleFunc("GET /api/account/export", s.requireUser(s.exportAccountContent))
	s.mux.HandleFunc("POST /api/account/restore", s.requireCSRF(s.requireUser(s.restoreAccountContent)))
	s.mux.HandleFunc("GET /api/account/local-backup", s.requireUser(s.localBackupStatus))
	s.mux.HandleFunc("POST /api/account/local-backup", s.requireCSRF(s.requireUser(s.createLocalBackup)))
	s.mux.HandleFunc("POST /api/account/local-backup/restore", s.requireCSRF(s.requireUser(s.restoreLocalBackup)))
	s.mux.HandleFunc("GET /api/account/database-status", s.requireUser(s.databaseStatus))
	s.mux.HandleFunc("POST /api/account/database-maintenance", s.requireCSRF(s.requireUser(s.databaseMaintenance)))
	s.mux.HandleFunc("GET /api/account/media-gc", s.requireUser(s.mediaGarbageStatus))
	s.mux.HandleFunc("POST /api/account/media-gc", s.requireCSRF(s.requireUser(s.cleanMediaGarbage)))

	s.advancedRoutes()
	s.studioRoutes()
	s.discoveryRoutes()
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "API route not found")
	})
	// Project files and generated audio are always authorization-gated through
	// the project asset endpoints. They must never inherit the public image
	// file-server behavior.
	s.mux.HandleFunc("/uploads/assets/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "file not found") })
	s.mux.HandleFunc("/uploads/audio/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "file not found") })
	s.mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(filesOnly{http.Dir(filepath.Join(s.config.DataDir, "uploads"))})))
	s.mux.HandleFunc("/", s.serveFrontend)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.config.Version, "commit": s.config.Commit})
}

func (s *Server) ready(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.draining.Load() {
		writeError(w, http.StatusServiceUnavailable, "application is shutting down")
		return
	}
	if s.restoring.Load() {
		writeError(w, http.StatusServiceUnavailable, "archive restore is in progress")
		return
	}
	if err := s.store.IntegrityCheck(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database integrity check failed")
		return
	}
	if !writableDirectory(s.config.DataDir) || !writableDirectory(filepath.Join(s.config.DataDir, "uploads")) {
		writeError(w, http.StatusServiceUnavailable, "data directory is not writable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "version": s.config.Version, "commit": s.config.Commit})
}

// BeginShutdown marks the application unavailable to readiness probes before
// the HTTP listener is drained. Container orchestrators can stop routing new
// work while in-flight requests complete through http.Server.Shutdown.
func (s *Server) BeginShutdown() {
	s.draining.Store(true)
}

func (s *Server) serveFrontend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if s.config.AppEnv == "development" && strings.TrimSpace(s.config.DevFrontendURL) != "" {
		target := strings.TrimRight(strings.TrimSpace(s.config.DevFrontendURL), "/") + r.URL.RequestURI()
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
		return
	}
	if s.config.StaticFS == nil {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(r.URL.Path)), "/")
	if name == "." || name == "" {
		name = "index.html"
	}
	if info, err := fs.Stat(s.config.StaticFS, name); err == nil && !info.IsDir() && name != "index.html" {
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, s.config.StaticFS, name)
		return
	}
	contents, err := fs.ReadFile(s.config.StaticFS, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	contents = s.frontendHTML(r, contents)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(contents)
}

// filesOnly serves files but never directory listings: a listing would name
// every upload, including those of drafts and protected projects.
type filesOnly struct{ root http.FileSystem }

func (f filesOnly) Open(name string) (http.File, error) {
	file, err := f.root.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		_ = file.Close()
		return nil, os.ErrNotExist
	}
	return file, nil
}
