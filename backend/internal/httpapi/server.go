package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)
var houseWordPattern = regexp.MustCompile(`(?i)\bhouse\b`)

type Config struct {
	SetupToken            string
	AppEnv                string
	DataDir               string
	BaseURL               string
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
}

type Server struct {
	config     Config
	store      *store.Store
	sessions   *auth.SessionManager
	mux        *http.ServeMux
	startedAt  time.Time
	limiter    *rateLimiter
	imageQueue chan struct{}
	restoring  atomic.Bool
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
		config.Version = "0.4.0"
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
	return s.recoverPanic(s.securityHeaders(s.csrfCookie(s.logRequests(s.mux))))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("GET /api/healthz", s.health)
	s.mux.HandleFunc("GET /api/readyz", s.ready)
	s.mux.HandleFunc("GET /api/session", s.getSession)
	s.mux.HandleFunc("GET /favicon.ico", s.serveFavicon)
	s.mux.HandleFunc("POST /api/register", s.rateLimit("register", 5, 15*time.Minute, s.requireCSRF(s.register)))
	s.mux.HandleFunc("POST /api/login", s.rateLimit("login", 8, 15*time.Minute, s.requireCSRF(s.login)))
	s.mux.HandleFunc("POST /api/logout", s.requireCSRF(s.logout))
	s.mux.HandleFunc("POST /api/password-reset/verify", s.rateLimit("password-reset-verify", 6, 15*time.Minute, s.requireCSRF(s.passwordResetVerify)))
	s.mux.HandleFunc("POST /api/password-reset", s.rateLimit("password-reset", 4, 15*time.Minute, s.requireCSRF(s.passwordReset)))

	s.mux.HandleFunc("GET /api/projects", s.listProjects)
	s.mux.HandleFunc("GET /api/house", s.houseTopology)
	s.mux.HandleFunc("GET /api/internal-topology", s.houseTopology)
	s.mux.HandleFunc("GET /api/account/house", s.requireUser(s.houseTopologyAdmin))
	s.mux.HandleFunc("PUT /api/account/house", s.requireCSRF(s.requireUser(s.updateHouseTopology)))
	s.mux.HandleFunc("GET /api/projects/{slug}", s.getProject)
	s.mux.HandleFunc("POST /api/projects/{slug}/unlock", s.rateLimit("project-unlock", 12, 15*time.Minute, s.requireCSRF(s.unlockProject)))
	s.mux.HandleFunc("POST /api/projects", s.requireCSRF(s.requireUser(s.createProject)))
	s.mux.HandleFunc("PUT /api/projects/{slug}", s.requireCSRF(s.requireUser(s.updateProject)))
	s.mux.HandleFunc("DELETE /api/projects/{slug}", s.requireCSRF(s.requireUser(s.deleteProject)))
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
	s.mux.HandleFunc("DELETE /api/account/projects", s.requireCSRF(s.requireUser(s.deleteAllProjects)))
	s.mux.HandleFunc("DELETE /api/account", s.requireCSRF(s.requireUser(s.deleteAccount)))
	s.mux.HandleFunc("GET /api/media", s.requireUser(s.listMedia))
	s.mux.HandleFunc("POST /api/media", s.requireCSRF(s.requireUser(s.uploadMedia)))
	s.mux.HandleFunc("PUT /api/media/{id}", s.requireCSRF(s.requireUser(s.updateMedia)))
	s.mux.HandleFunc("POST /api/media/{id}/replace", s.requireCSRF(s.requireUser(s.replaceMedia)))
	s.mux.HandleFunc("DELETE /api/media/{id}", s.requireCSRF(s.requireUser(s.deleteMedia)))
	s.mux.HandleFunc("GET /api/account/export", s.requireUser(s.exportAccountContent))
	s.mux.HandleFunc("POST /api/account/restore", s.requireCSRF(s.requireUser(s.restoreAccountContent)))
	s.mux.HandleFunc("GET /api/account/local-backup", s.requireUser(s.localBackupStatus))
	s.mux.HandleFunc("POST /api/account/local-backup", s.requireCSRF(s.requireUser(s.createLocalBackup)))
	s.mux.HandleFunc("POST /api/account/local-backup/restore", s.requireCSRF(s.requireUser(s.restoreLocalBackup)))

	s.advancedRoutes()
	s.studioRoutes()
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "API route not found")
	})
	// Project files and generated audio are always authorization-gated through
	// the project asset endpoints. They must never inherit the public image
	// file-server behavior.
	s.mux.HandleFunc("/uploads/assets/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "file not found") })
	s.mux.HandleFunc("/uploads/audio/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "file not found") })
	s.mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir(filepath.Join(s.config.DataDir, "uploads")))))
	s.mux.HandleFunc("/", s.serveFrontend)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, _ *http.Request) {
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
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) serveFrontend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusNotFound, "not found")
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
	if info, err := fs.Stat(s.config.StaticFS, name); err == nil && !info.IsDir() {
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
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(contents)
}

func (s *Server) currentUser(r *http.Request) (store.User, bool) {
	uid, version, ok := s.sessions.UserIDVersion(r)
	if !ok {
		return store.User{}, false
	}
	user, err := s.store.UserByID(uid)
	if err != nil || user.SessionVersion != version {
		return store.User{}, false
	}
	return user, true
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.sessions.ClearSession(w)
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false, "setup_required": s.store.UserCount() == 0})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "setup_required": false, "user": user.Public()})
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	user, err := s.store.UserByUsername(input.Username)
	if err != nil || !auth.CheckPassword(user.PasswordHash, input.Password) {
		s.store.AppendAudit(input.Username, "failure", "login", "", map[string]any{"remote_address": clientAddress(r)})
		writeError(w, http.StatusUnauthorized, "invalid username/password")
		return
	}
	if auth.NeedsPasswordRehash(user.PasswordHash) {
		upgradedHash, hashErr := auth.HashPassword(input.Password)
		if hashErr != nil {
			s.internalError(w, hashErr)
			return
		}
		updated, updateErr := s.store.UpdatePasswordRecovery(user.ID, upgradedHash, "", false)
		if updateErr != nil {
			s.internalError(w, updateErr)
			return
		}
		user = updated
	}
	if err := s.sessions.SetVersionedSession(w, user.ID, user.SessionVersion); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "login successful", "user": user.Public()})
}
func (s *Server) logout(w http.ResponseWriter, _ *http.Request) {
	s.sessions.ClearSession(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "logged out"})
}

func secureTokenEqual(actual, expected string) bool {
	if len(actual) == 0 || len(actual) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) == 1
}

func validateUsername(username string) error {
	if !usernamePattern.MatchString(username) {
		return errors.New("username must be 3–32 characters using letters, numbers, or underscores")
	}
	return nil
}
func validatePassword(password string) error {
	if len(password) < 12 {
		return errors.New("password must be at least 12 characters")
	}
	if len(password) > 1024 {
		return errors.New("password is too long")
	}
	hasLetter, hasNumber := false, false
	for _, r := range password {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			hasLetter = true
		}
		if r >= '0' && r <= '9' {
			hasNumber = true
		}
	}
	if !hasLetter || !hasNumber {
		return errors.New("password must contain letters and numbers")
	}
	return nil
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if s.store.UserCount() > 0 || s.config.SetupToken == "" {
		writeError(w, http.StatusForbidden, "initial setup is closed")
		return
	}
	if !s.parseMultipart(w, r, 4<<20, 4<<20, "invalid form") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	var faviconContents []byte
	if icons := r.MultipartForm.File["favicon"]; len(icons) > 0 {
		if len(icons) != 1 {
			writeError(w, http.StatusUnprocessableEntity, "select one favicon.ico file")
			return
		}
		var iconErr error
		faviconContents, iconErr = readFavicon(icons[0])
		if iconErr != nil {
			writeError(w, http.StatusUnprocessableEntity, iconErr.Error())
			return
		}
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	confirmation := r.FormValue("password_confirmation")
	if token := strings.TrimSpace(firstNonEmpty(r.FormValue("setup_token"), r.FormValue("uniqkey"))); !secureTokenEqual(token, s.config.SetupToken) {
		writeError(w, http.StatusForbidden, "setup token is invalid or unavailable")
		return
	}
	accepted := r.FormValue("license_accepted")
	if accepted != "true" && accepted != "on" && accepted != "1" {
		writeError(w, http.StatusUnprocessableEntity, "license acceptance is required")
		return
	}
	if err := validateUsername(username); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := validatePassword(password); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if password != confirmation {
		writeError(w, http.StatusUnprocessableEntity, "passwords do not match")
		return
	}
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	recovery := auth.GenerateRecoveryKey()
	if len(faviconContents) > 0 {
		if err := s.saveFavicon(faviconContents); err != nil {
			s.internalError(w, fmt.Errorf("save favicon: %w", err))
			return
		}
	}
	user, err := s.store.CreateInitialUser(username, passwordHash, auth.HashRecoveryKey(recovery))
	if errors.Is(err, store.ErrSetupClosed) {
		writeError(w, http.StatusForbidden, "initial setup is closed")
		return
	}
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, "username is already in use")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := s.sessions.SetVersionedSession(w, user.ID, user.SessionVersion); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"message": "registered", "user": user.Public(), "recovery_key": recovery})
}

func readFavicon(header *multipart.FileHeader) ([]byte, error) {
	if header == nil {
		return nil, errors.New("favicon is missing")
	}
	if !strings.EqualFold(filepath.Ext(header.Filename), ".ico") {
		return nil, errors.New("favicon must be an .ico file")
	}
	if header.Size < 6 || header.Size > 2<<20 {
		return nil, errors.New("favicon must be between 6 bytes and 2 MB")
	}
	file, err := header.Open()
	if err != nil {
		return nil, errors.New("favicon could not be read")
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, (2<<20)+1))
	if err != nil || len(contents) > 2<<20 {
		return nil, errors.New("favicon could not be read")
	}
	if len(contents) < 6 || contents[0] != 0 || contents[1] != 0 || contents[2] != 1 || contents[3] != 0 {
		return nil, errors.New("favicon is not a valid ICO file")
	}
	return contents, nil
}

func (s *Server) saveFavicon(contents []byte) error {
	destination := filepath.Join(s.config.DataDir, "uploads", "site", "favicon.ico")
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".favicon-*.ico")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(0o640); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(contents); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(name, destination)
}

func (s *Server) serveFavicon(w http.ResponseWriter, r *http.Request) {
	custom := filepath.Join(s.config.DataDir, "uploads", "site", "favicon.ico")
	if info, err := os.Stat(custom); err == nil && info.Mode().IsRegular() {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.ServeFile(w, r, custom)
		return
	}
	if s.config.StaticFS != nil {
		if contents, err := fs.ReadFile(s.config.StaticFS, "favicon.ico"); err == nil {
			w.Header().Set("Content-Type", "image/x-icon")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			_, _ = w.Write(contents)
			return
		}
	}
	http.NotFound(w, r)
}

type recoveryInput struct {
	Username             string `json:"username"`
	RecoveryKey          string `json:"recovery_key"`
	Password             string `json:"password,omitempty"`
	PasswordConfirmation string `json:"password_confirmation,omitempty"`
}

func (s *Server) recoveryUser(input recoveryInput) (store.User, bool) {
	user, err := s.store.UserByUsername(strings.TrimSpace(input.Username))
	if err != nil || user.RecoveryKeyHash == "" || !auth.CheckRecoveryKey(user.RecoveryKeyHash, input.RecoveryKey) {
		return store.User{}, false
	}
	return user, true
}
func (s *Server) passwordResetVerify(w http.ResponseWriter, r *http.Request) {
	var input recoveryInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, ok := s.recoveryUser(input); !ok {
		writeError(w, http.StatusUnauthorized, "username and recovery key do not match our records")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"valid": true})
}
func (s *Server) passwordReset(w http.ResponseWriter, r *http.Request) {
	var input recoveryInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, ok := s.recoveryUser(input)
	if !ok {
		writeError(w, http.StatusUnauthorized, "username and recovery key do not match our records")
		return
	}
	if err := validatePassword(input.Password); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if input.Password != input.PasswordConfirmation {
		writeError(w, http.StatusUnprocessableEntity, "passwords do not match")
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		s.internalError(w, err)
		return
	}
	newKey := auth.GenerateRecoveryKey()
	if _, err = s.store.UpdatePasswordRecovery(user.ID, hash, auth.HashRecoveryKey(newKey), true); err != nil {
		s.internalError(w, err)
		return
	}
	s.sessions.ClearSession(w)
	writeJSON(w, http.StatusOK, map[string]any{"message": "password updated", "recovery_key": newKey})
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	_, signedIn := s.currentUser(r)
	includeDrafts := signedIn && r.URL.Query().Get("admin") == "1"
	items := s.store.Projects(includeDrafts)
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if statusFilter != "" {
		if !signedIn {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		filtered := make([]store.Project, 0, len(items))
		for _, item := range items {
			if strings.EqualFold(item.Status, statusFilter) {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 5)
	if limit > 100 {
		limit = 100
	}
	total := len(items)
	pages := (total + limit - 1) / limit
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	projects := make([]store.PublicProject, 0, end-start)
	for _, p := range items[start:end] {
		public := p.Public()
		if !signedIn {
			public = p.PublicPublished()
		}
		if !signedIn && public.PasswordProtected {
			public.Text = ""
			public.Images = nil
			public.ImageURLs = nil
		}
		projects = append(projects, public)
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects, "page": page, "pages": pages, "total": total, "limit": limit})
}
func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func (s *Server) projectFromPath(w http.ResponseWriter, r *http.Request) (store.Project, bool, bool) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	if slug == "" {
		writeError(w, http.StatusNotFound, "project not found")
		return store.Project{}, false, false
	}
	if id, err := strconv.ParseInt(slug, 10, 64); err == nil && id > 0 {
		p, err := s.store.ProjectByID(id)
		if err == nil {
			return p, p.ResourceKey() != slug, true
		}
	}
	project, redirected, err := s.store.ProjectBySlug(slug)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return store.Project{}, false, false
	}
	if err != nil {
		s.internalError(w, err)
		return store.Project{}, false, false
	}
	return project, redirected, true
}
func (s *Server) projectReviewAccess(r *http.Request, p store.Project) bool {
	token := strings.TrimSpace(r.URL.Query().Get("review"))
	return token != "" && s.store.ValidateReviewToken(p.ID, token)
}

func (s *Server) canReadProject(r *http.Request, p store.Project) (owner bool, review bool, readable bool) {
	_, owner = s.currentUser(r)
	if owner {
		return true, false, true
	}
	// A URL that explicitly supplies a review token must authenticate through
	// that token. Invalid, expired, and revoked links must never fall back to
	// the project's ordinary public visibility.
	if strings.TrimSpace(r.URL.Query().Get("review")) != "" {
		review = s.projectReviewAccess(r, p)
		return false, review, review
	}
	return false, false, p.IsPubliclyReadable(time.Now().UTC()) && publicProjectRouteAllowed(r, p)
}

func publicProjectRouteAllowed(r *http.Request, p store.Project) bool {
	if !p.WorkingCopy || p.PublishedVersion == nil {
		return true
	}
	requested := strings.TrimSpace(r.PathValue("slug"))
	if requested == "" {
		return true
	}
	if id, err := strconv.ParseInt(requested, 10, 64); err == nil && id == p.ID {
		return true
	}
	published := p.PublishedCopy()
	if requested == published.ResourceKey() || requested == published.ResourceName || requested == published.Slug {
		return true
	}
	for _, previous := range published.SlugHistory {
		if requested == previous {
			return true
		}
	}
	return false
}

func (s *Server) projectResponse(p store.Project, redirected bool, includeBacklinks bool) map[string]any {
	publicBacklinks := []store.PublicProject{}
	if includeBacklinks {
		backlinks := s.store.ProjectBacklinks(p.ID)
		publicBacklinks = make([]store.PublicProject, 0, len(backlinks))
		for _, backlink := range backlinks {
			publicBacklinks = append(publicBacklinks, backlink.Public())
		}
	}
	return map[string]any{"project": p.Public(), "redirected": redirected, "backlinks": publicBacklinks}
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, redirected, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	owner, review, readable := s.canReadProject(r, p)
	if !readable {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	display := p
	if !owner && !review {
		display = p.PublishedCopy()
	}
	if strings.TrimSpace(display.PasswordHash) != "" && !owner && !review && !s.sessions.HasProjectAccess(r, p.ID) {
		public := display.Public()
		public.Text = ""
		public.Images = nil
		public.ImageURLs = nil
		writeJSON(w, http.StatusLocked, map[string]any{"message": "project password required", "password_required": true, "project": public, "redirected": redirected})
		return
	}
	writeJSON(w, http.StatusOK, s.projectResponse(display, redirected, owner || review || !display.HideBacklinks))
}

func (s *Server) unlockProject(w http.ResponseWriter, r *http.Request) {
	p, redirected, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	owner, review, readable := s.canReadProject(r, p)
	if !readable {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	display := p
	if !owner && !review {
		display = p.PublishedCopy()
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(display.PasswordHash) == "" || !auth.CheckPassword(display.PasswordHash, input.Password) {
		s.store.AppendAudit("anonymous", "failure", "project-unlock", strconv.FormatInt(p.ID, 10), map[string]any{"remote_address": clientAddress(r)})
		writeError(w, http.StatusUnauthorized, "project password is invalid")
		return
	}
	if err := s.sessions.SetProjectAccess(w, p.ID); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.projectResponse(display, redirected, !display.HideBacklinks))
}
func (s *Server) createProject(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.parseProjectMultipart(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()

	project, err := projectFromForm(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if password := r.FormValue("project_password"); password != "" {
		if len(password) < 8 {
			writeError(w, http.StatusUnprocessableEntity, "project password must be at least 8 characters")
			return
		}
		project.PasswordHash, err = auth.HashPassword(password)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	libraryImages, err := s.libraryProjectImages(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	metadata, err := newProjectImageMetadata(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	uploadedImages, err := s.saveProjectImages(r.MultipartForm, metadata)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	assetMetadata, err := newProjectAssetMetadata(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	assets, err := s.saveProjectAssets(r.MultipartForm, assetMetadata)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	reusedAssets, err := s.reusedProjectAssets(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	project.Assets, err = mergeProjectAssets(nil, nil, append(reusedAssets, assets...))
	if err != nil {
		s.removeUnusedUploads(assetPaths(assets))
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	baseImages := deduplicateProjectImages(append(libraryImages, uploadedImages...))
	if err := validateProjectContent(project, baseImages, project.Assets); err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	uploadedThumbnail, err := s.saveOptionalImage(r.MultipartForm, "thumbnail", "projects")
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	mediaThumbnailPath, err := s.selectedMediaThumbnailPath(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	thumbnailPath, thumbnailImageID, err := resolveThumbnail(r.MultipartForm, nil, baseImages, uploadedThumbnail, mediaThumbnailPath, "", "", nil)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	images, err := orderedProjectImages(r.MultipartForm, nil, libraryImages, uploadedImages)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	project.Images = images
	project.ThumbnailPath = thumbnailPath
	project.ThumbnailImageID = thumbnailImageID
	created, err := s.store.CreateProject(project)
	if errors.Is(err, store.ErrSlugTaken) {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusConflict, "slug is already in use")
		return
	}
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "create", "project", strconv.FormatInt(created.ID, 10), map[string]any{"route": created.Public().LinkURL, "status": created.Status})
	writeJSON(w, http.StatusCreated, map[string]any{"message": "project created", "project": created.Public()})
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request, user store.User) {
	existing, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	if !s.parseProjectMultipart(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()

	replacement, err := projectFromForm(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	replacement.PasswordHash = existing.PasswordHash
	if r.FormValue("clear_project_password") == "1" || r.FormValue("clear_project_password") == "true" {
		replacement.PasswordHash = ""
	} else if password := r.FormValue("project_password"); password != "" {
		if len(password) < 8 {
			writeError(w, http.StatusUnprocessableEntity, "project password must be at least 8 characters")
			return
		}
		replacement.PasswordHash, err = auth.HashPassword(password)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	retained, err := retainedProjectImages(r.MultipartForm, existing.Images)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	libraryImages, err := s.libraryProjectImages(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	metadata, err := newProjectImageMetadata(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	newImages, err := s.saveProjectImages(r.MultipartForm, metadata)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	retainedAssets, err := retainedProjectAssets(r.MultipartForm, existing.Assets)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	assetMetadata, err := newProjectAssetMetadata(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	newAssets, err := s.saveProjectAssets(r.MultipartForm, assetMetadata)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	reusedAssets, err := s.reusedProjectAssets(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	replacement.Assets, err = mergeProjectAssets(existing.Assets, retainedAssets, append(reusedAssets, newAssets...))
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	added := deduplicateProjectImages(append(libraryImages, newImages...))
	baseImages := deduplicateProjectImages(append(append([]store.ProjectImage(nil), retained...), added...))
	if err := validateProjectContent(replacement, baseImages, replacement.Assets); err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	uploadedThumbnail, err := s.saveOptionalImage(r.MultipartForm, "thumbnail", "projects")
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	mediaThumbnailPath, err := s.selectedMediaThumbnailPath(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	thumbnailPath, thumbnailImageID, err := resolveThumbnail(r.MultipartForm, retained, added, uploadedThumbnail, mediaThumbnailPath, existing.ThumbnailPath, existing.ThumbnailImageID, existing.Images)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	images, err := orderedProjectImages(r.MultipartForm, retained, libraryImages, newImages)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	replacement.Images = images
	replacement.ThumbnailPath = thumbnailPath
	replacement.ThumbnailImageID = thumbnailImageID
	updated, err := s.store.UpdateProject(existing.ID, replacement)
	if errors.Is(err, store.ErrSlugTaken) {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusConflict, "slug is already in use")
		return
	}
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.removeUnusedUploads(removedImagePaths(existing.AllStoredPaths(), updated.AllStoredPaths()))
	s.reconcilePublicHouseOrbitSettings()
	s.audit(user, "update", "project", strconv.FormatInt(updated.ID, 10), map[string]any{"route": updated.Public().LinkURL, "status": updated.Status})
	writeJSON(w, http.StatusOK, map[string]any{"message": "project updated", "project": updated.Public()})
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request, user store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	deleted, err := s.store.DeleteProject(project.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.removeUnusedUploads(deleted.AllStoredPaths())
	s.reconcilePublicHouseOrbitSettings()
	s.audit(user, "delete", "project", strconv.FormatInt(deleted.ID, 10), map[string]any{"title": deleted.Title})
	writeJSON(w, http.StatusOK, map[string]string{"message": "project deleted"})
}

func (s *Server) duplicateProject(w http.ResponseWriter, r *http.Request, user store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	if project.Slug != "" {
		base := project.Slug + "-copy"
		project.Slug = base
		for n := 2; ; n++ {
			if _, _, err := s.store.ProjectBySlug(project.Slug); errors.Is(err, store.ErrNotFound) {
				break
			}
			project.Slug = fmt.Sprintf("%s-%d", base, n)
		}
	}

	// Duplicated projects reuse the same immutable media records instead of copying bytes.
	project.ID = 0
	project.ResourceName = ""
	project.SlugHistory = nil
	project.Title += " copy"
	project.Status = store.ProjectStatusDraft
	created, err := s.store.CreateProject(project)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "duplicate", "project", strconv.FormatInt(created.ID, 10), map[string]any{"source_id": project.ID})
	writeJSON(w, http.StatusCreated, map[string]any{"project": created.Public()})
}

func (s *Server) parseProjectMultipart(w http.ResponseWriter, r *http.Request) bool {
	return s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 16<<20, "invalid project form")
}

func projectFromForm(r *http.Request) (store.Project, error) {
	projectType, err := parseProjectType(r.FormValue("type"))
	if err != nil {
		return store.Project{}, err
	}
	status, err := parseProjectStatus(r.FormValue("status"))
	if err != nil {
		return store.Project{}, err
	}
	collectionView, err := parseCollectionView(r.FormValue("collection_view"))
	if err != nil {
		return store.Project{}, err
	}
	readingMode, err := parseReadingMode(r.FormValue("reading_mode"))
	if err != nil {
		return store.Project{}, err
	}
	artifactLayout, err := parseArtifactLayout(r.FormValue("artifact_layout"))
	if err != nil {
		return store.Project{}, err
	}
	artifactSubtype, err := parseArtifactSubtype(r.FormValue("artifact_subtype"))
	if err != nil {
		return store.Project{}, err
	}
	publishAt, err := parseOptionalTime(r.FormValue("publish_at"))
	if err != nil {
		return store.Project{}, errors.New("scheduled publication time is invalid")
	}
	if status == store.ProjectStatusScheduled && publishAt.IsZero() {
		return store.Project{}, errors.New("scheduled projects require a publication time")
	}
	sortOrder := 0
	if raw := strings.TrimSpace(r.FormValue("sort_order")); raw != "" {
		sortOrder, err = strconv.Atoi(raw)
		if err != nil || sortOrder < 0 || sortOrder > 1000000 {
			return store.Project{}, errors.New("sort order must be a positive number")
		}
	}
	project := store.Project{
		WorkingCopy: strings.EqualFold(strings.TrimSpace(r.FormValue("working_copy")), "true") || strings.TrimSpace(r.FormValue("working_copy")) == "1",
		Slug:        strings.TrimSpace(r.FormValue("slug")), Title: strings.TrimSpace(r.FormValue("title")),
		DateYear: strings.TrimSpace(r.FormValue("date_year")), Description: strings.TrimSpace(r.FormValue("description")),
		Text: strings.TrimSpace(r.FormValue("text")), Type: projectType, Status: status, PublishAt: publishAt,
		SortOrder: sortOrder, Group: strings.TrimSpace(r.FormValue("group")), CollectionView: collectionView, ReadingMode: readingMode, ArtifactLayout: artifactLayout, ArtifactSubtype: artifactSubtype,
		HideArtifactImageInfo: strings.EqualFold(strings.TrimSpace(r.FormValue("hide_artifact_image_info")), "true") || strings.TrimSpace(r.FormValue("hide_artifact_image_info")) == "1",
		HideBacklinks:         strings.EqualFold(strings.TrimSpace(r.FormValue("hide_backlinks")), "true") || strings.TrimSpace(r.FormValue("hide_backlinks")) == "1",
		PasswordHint:          strings.TrimSpace(r.FormValue("password_hint")),
		ParentProjectID:       parseOptionalInt64(r.FormValue("parent_project_id")),
		PreviousProjectID:     parseOptionalInt64(r.FormValue("previous_project_id")),
		NextProjectID:         parseOptionalInt64(r.FormValue("next_project_id")),
	}
	if raw := strings.TrimSpace(r.FormValue("related_project_ids")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &project.RelatedProjectIDs); err != nil {
			return store.Project{}, errors.New("related projects are invalid")
		}
	}
	if project.Title == "" && project.Type == store.ProjectTypeArtifact {
		project.Title = "untitled"
	}
	if project.Title == "" {
		return store.Project{}, errors.New("title is required")
	}
	if err := store.ValidateSlug(project.Slug); err != nil {
		return store.Project{}, err
	}
	if len(project.Title) > 160 || len(project.DateYear) > 80 || len(project.Description) > 20000 || len(project.Text) > 100000 || len(project.Group) > 120 || len(project.PasswordHint) > 240 {
		return store.Project{}, errors.New("one or more fields are too long")
	}
	return project, nil
}

func parseOptionalTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, errors.New("invalid time")
}

func parseOptionalInt64(raw string) int64 {
	value, _ := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if value < 0 {
		return 0
	}
	return value
}

func parseProjectType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "article":
		return store.ProjectTypeArticle, nil
	case "collection":
		return store.ProjectTypeCollection, nil
	case "artifact":
		return store.ProjectTypeArtifact, nil
	default:
		return "", errors.New("project type must be Article, Collection, or Artifact")
	}
}

func parseProjectStatus(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "draft":
		return store.ProjectStatusDraft, nil
	case "published":
		return store.ProjectStatusPublished, nil
	case "unlisted":
		return store.ProjectStatusUnlisted, nil
	case "scheduled":
		return store.ProjectStatusScheduled, nil
	case "archived":
		return store.ProjectStatusArchived, nil
	default:
		return "", errors.New("status must be Draft, Published, Unlisted, Scheduled, or Archived")
	}
}

func parseCollectionView(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "slideshow":
		return store.CollectionViewSlideshow, nil
	case "vertical":
		return store.CollectionViewVertical, nil
	case "grid":
		return store.CollectionViewGrid, nil
	case "contactsheet", "contact-sheet", "contact sheet":
		return store.CollectionViewContactSheet, nil
	case "interspersed":
		return store.CollectionViewInterspersed, nil
	default:
		return "", errors.New("collection view is invalid")
	}
}

func parseReadingMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "paged":
		return store.ReadingModePaged, nil
	case "continuous":
		return store.ReadingModeContinuous, nil
	default:
		return "", errors.New("reading mode must be Paged or Continuous")
	}
}

func parseArtifactLayout(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "sidebyside", "side-by-side", "side by side", "horizontal":
		return store.ArtifactLayoutSideBySide, nil
	case "stacked", "vertical":
		return store.ArtifactLayoutStacked, nil
	default:
		return "", errors.New("artifact layout must be side by side or stacked")
	}
}

func parseArtifactSubtype(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case store.ArtifactSubtypeImage:
		return store.ArtifactSubtypeImage, nil
	case store.ArtifactSubtypeAudio:
		return store.ArtifactSubtypeAudio, nil
	case store.ArtifactSubtypeFile, "document":
		return store.ArtifactSubtypeFile, nil
	default:
		return "", errors.New("artifact subtype must be image, audio, or file")
	}
}

func validateProjectContent(project store.Project, images []store.ProjectImage, assets []store.ProjectAsset) error {
	imageCount := len(images)
	assetCount := len(assets)
	if project.Type == store.ProjectTypeArtifact {
		subtype := project.ArtifactSubtype
		if subtype == "" {
			subtype = store.ArtifactSubtypeImage
			if assetCount > 0 {
				if assets[0].Kind == store.AssetKindAudio {
					subtype = store.ArtifactSubtypeAudio
				} else {
					subtype = store.ArtifactSubtypeFile
				}
			}
		}
		switch subtype {
		case store.ArtifactSubtypeImage:
			if imageCount > 3 {
				return errors.New("image artifacts support up to three images")
			}
			if assetCount > 0 {
				return errors.New("image artifacts cannot contain audio or file assets")
			}
		case store.ArtifactSubtypeAudio:
			if imageCount > 0 {
				return errors.New("audio artifacts cannot contain project images; use a dedicated thumbnail instead")
			}
			if assetCount > 1 {
				return errors.New("audio artifacts support one audio asset")
			}
			if assetCount == 1 && assets[0].Kind != store.AssetKindAudio {
				return errors.New("audio artifacts require an audio asset")
			}
		case store.ArtifactSubtypeFile:
			if imageCount > 0 {
				return errors.New("file artifacts cannot contain project images; use a dedicated thumbnail instead")
			}
			if assetCount > 1 {
				return errors.New("file artifacts support one file asset")
			}
			if assetCount == 1 && assets[0].Kind == store.AssetKindAudio {
				return errors.New("file artifacts cannot use an audio asset")
			}
		}
	}
	if project.Status == store.ProjectStatusDraft {
		return nil
	}
	switch project.Type {
	case store.ProjectTypeArtifact:
		if imageCount < 1 && assetCount < 1 {
			return errors.New("add an image, file, or audio asset before publishing")
		}
	case store.ProjectTypeCollection:
		if strings.TrimSpace(project.Text) == "" {
			return errors.New("content is required before publishing")
		}
		if imageCount < 1 {
			return errors.New("collections require at least one image before publishing")
		}
	default:
		if strings.TrimSpace(project.Text) == "" {
			return errors.New("content is required before publishing")
		}
	}
	return nil
}

type projectImageInput struct {
	ID          string  `json:"id,omitempty"`
	URL         string  `json:"url,omitempty"`
	Title       string  `json:"title,omitempty"`
	Description string  `json:"description,omitempty"`
	Date        string  `json:"date,omitempty"`
	AltText     string  `json:"alt_text,omitempty"`
	FocalX      float64 `json:"focal_x,omitempty"`
	FocalY      float64 `json:"focal_y,omitempty"`
}

func cleanImageMetadata(input projectImageInput) (store.ProjectImage, error) {
	input.ID = strings.TrimSpace(input.ID)
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.Date = strings.TrimSpace(input.Date)
	input.AltText = strings.TrimSpace(input.AltText)
	if len(input.ID) > 160 || len(input.Title) > 240 || len(input.Description) > 5000 || len(input.Date) > 120 || len(input.AltText) > 1000 {
		return store.ProjectImage{}, errors.New("an image field is too long")
	}
	if input.FocalX <= 0 || input.FocalX > 100 {
		input.FocalX = 50
	}
	if input.FocalY <= 0 || input.FocalY > 100 {
		input.FocalY = 50
	}
	return store.ProjectImage{ID: input.ID, Title: input.Title, Description: input.Description, Date: input.Date, AltText: input.AltText, FocalX: input.FocalX, FocalY: input.FocalY}, nil
}

func newProjectImageMetadata(form *multipart.Form) ([]store.ProjectImage, error) {
	fileCount := len(form.File["images"]) + len(form.File["image"])
	metadata := make([]store.ProjectImage, fileCount)
	for index := range metadata {
		metadata[index].FocalX = 50
		metadata[index].FocalY = 50
	}
	values := form.Value["new_image_metadata"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		return metadata, nil
	}
	var input []projectImageInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &input); err != nil {
		return nil, errors.New("new image metadata is invalid")
	}
	if len(input) != fileCount {
		return nil, errors.New("new image metadata does not match the uploaded images")
	}
	for index, item := range input {
		image, err := cleanImageMetadata(item)
		if err != nil {
			return nil, err
		}
		metadata[index] = image
	}
	return metadata, nil
}

func retainedProjectImages(form *multipart.Form, existing []store.ProjectImage) ([]store.ProjectImage, error) {
	values := form.Value["existing_images"]
	if len(values) == 0 {
		legacyURLs, provided := form.Value["keep_image_url"]
		if !provided {
			return append([]store.ProjectImage(nil), existing...), nil
		}
		input := make([]projectImageInput, 0, len(legacyURLs))
		for _, imageURL := range legacyURLs {
			input = append(input, projectImageInput{URL: imageURL})
		}
		contents, _ := json.Marshal(input)
		values = []string{string(contents)}
	}
	var input []projectImageInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &input); err != nil {
		return nil, errors.New("existing image data is invalid")
	}
	available := make(map[string]store.ProjectImage, len(existing))
	for _, image := range existing {
		available[publicUploadURL(image.Path)] = image
	}
	out := make([]store.ProjectImage, 0, len(input))
	seen := make(map[string]struct{}, len(input))
	for _, item := range input {
		image, ok := available[strings.TrimSpace(item.URL)]
		if !ok {
			return nil, errors.New("one or more retained images do not belong to this project")
		}
		if _, duplicate := seen[image.Path]; duplicate {
			continue
		}
		metadata, err := cleanImageMetadata(item)
		if err != nil {
			return nil, err
		}
		metadata.Path = image.Path
		metadata.Width = image.Width
		metadata.Height = image.Height
		metadata.SizeBytes = image.SizeBytes
		metadata.ProcessingStatus = image.ProcessingStatus
		metadata.SHA256 = image.SHA256
		metadata.ColorProfile = image.ColorProfile
		metadata.CapturedAt = image.CapturedAt
		metadata.Camera = image.Camera
		metadata.Lens = image.Lens
		metadata.Exposure = image.Exposure
		metadata.ISO = image.ISO
		metadata.Derivatives = append([]store.ImageDerivative(nil), image.Derivatives...)
		if metadata.ID == "" {
			metadata.ID = image.ID
		}
		out = append(out, metadata)
		seen[image.Path] = struct{}{}
	}
	return out, nil
}

func (s *Server) libraryProjectImages(form *multipart.Form) ([]store.ProjectImage, error) {
	values := form.Value["library_images"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		return nil, nil
	}
	var input []projectImageInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &input); err != nil {
		return nil, errors.New("media library image data is invalid")
	}
	out := make([]store.ProjectImage, 0, len(input))
	for _, item := range input {
		path := strings.TrimPrefix(strings.TrimSpace(item.URL), "/uploads/")
		asset, err := s.store.MediaAssetByPath(path)
		if err != nil {
			return nil, errors.New("one or more media library images are unavailable")
		}
		metadata, err := cleanImageMetadata(item)
		if err != nil {
			return nil, err
		}
		metadata.Path = asset.Path
		if metadata.ID == "" {
			metadata.ID = strings.ToLower(randomFilename())
		}
		metadata.Width = asset.Width
		metadata.Height = asset.Height
		metadata.SizeBytes = asset.SizeBytes
		metadata.ProcessingStatus = asset.ProcessingStatus
		metadata.SHA256 = asset.SHA256
		metadata.ColorProfile = asset.ColorProfile
		metadata.Derivatives = append([]store.ImageDerivative(nil), asset.Derivatives...)
		out = append(out, metadata)
	}
	return deduplicateProjectImages(out), nil
}

func orderedProjectImages(form *multipart.Form, existing, library, uploaded []store.ProjectImage) ([]store.ProjectImage, error) {
	fallback := deduplicateProjectImages(append(append(append([]store.ProjectImage(nil), existing...), library...), uploaded...))
	values := form.Value["image_sequence"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		return fallback, nil
	}
	var sequence []string
	if err := json.Unmarshal([]byte(values[len(values)-1]), &sequence); err != nil {
		return nil, errors.New("image sequence is invalid")
	}
	existingByID := make(map[string]store.ProjectImage, len(existing))
	for _, image := range existing {
		existingByID[image.ID] = image
	}
	out := make([]store.ProjectImage, 0, len(fallback))
	seen := make(map[string]struct{}, len(fallback))
	appendImage := func(key string, image store.ProjectImage) {
		if _, duplicate := seen[key]; duplicate {
			return
		}
		seen[key] = struct{}{}
		out = append(out, image)
	}
	for _, raw := range sequence {
		token := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(token, "existing:"):
			id := strings.TrimPrefix(token, "existing:")
			image, ok := existingByID[id]
			if !ok {
				return nil, errors.New("image sequence references an unavailable existing image")
			}
			appendImage("existing:"+id, image)
		case strings.HasPrefix(token, "library:"):
			index, err := strconv.Atoi(strings.TrimPrefix(token, "library:"))
			if err != nil || index < 0 || index >= len(library) {
				return nil, errors.New("image sequence references an unavailable library image")
			}
			appendImage(fmt.Sprintf("library:%d", index), library[index])
		case strings.HasPrefix(token, "new:"):
			index, err := strconv.Atoi(strings.TrimPrefix(token, "new:"))
			if err != nil || index < 0 || index >= len(uploaded) {
				return nil, errors.New("image sequence references an unavailable uploaded image")
			}
			appendImage(fmt.Sprintf("new:%d", index), uploaded[index])
		default:
			return nil, errors.New("image sequence contains an unsupported entry")
		}
	}
	for _, image := range existing {
		appendImage("existing:"+image.ID, image)
	}
	for index, image := range library {
		appendImage(fmt.Sprintf("library:%d", index), image)
	}
	for index, image := range uploaded {
		appendImage(fmt.Sprintf("new:%d", index), image)
	}
	return out, nil
}

func deduplicateProjectImages(images []store.ProjectImage) []store.ProjectImage {
	// Media deduplication is a storage concern. A project may intentionally
	// reference the same underlying asset more than once in its sequence.
	out := make([]store.ProjectImage, 0, len(images))
	for _, image := range images {
		if strings.TrimSpace(image.Path) != "" {
			out = append(out, image)
		}
	}
	return out
}

func (s *Server) selectedMediaThumbnailPath(form *multipart.Form) (string, error) {
	raw := strings.TrimSpace(lastFormValue(form, "thumbnail_media_id"))
	if raw == "" {
		return "", nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return "", errors.New("selected thumbnail media is invalid")
	}
	asset, err := s.store.MediaAssetByID(id)
	if errors.Is(err, store.ErrNotFound) {
		return "", errors.New("selected thumbnail media no longer exists")
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(asset.Path) == "" || strings.EqualFold(asset.ProcessingStatus, "failed") {
		return "", errors.New("selected thumbnail media is unavailable")
	}
	return asset.Path, nil
}

func resolveThumbnail(form *multipart.Form, retained, added []store.ProjectImage, uploaded, mediaPath, currentPath, currentID string, existing []store.ProjectImage) (string, string, error) {
	if uploaded != "" {
		return uploaded, "", nil
	}
	if mediaPath != "" {
		return mediaPath, "", nil
	}
	if values := form.Value["thumbnail_existing_id"]; len(values) > 0 {
		raw := strings.TrimSpace(values[len(values)-1])
		if raw != "" {
			for _, image := range retained {
				if image.ID == raw {
					return image.Path, image.ID, nil
				}
			}
			return "", "", errors.New("the selected thumbnail is not a retained project image")
		}
	}
	if values := form.Value["thumbnail_existing_url"]; len(values) > 0 {
		raw := strings.TrimSpace(values[len(values)-1])
		if raw != "" {
			for _, image := range retained {
				if publicUploadURL(image.Path) == raw {
					return image.Path, image.ID, nil
				}
			}
			return "", "", errors.New("the selected thumbnail is not a retained project image")
		}
	}
	if values := form.Value["thumbnail_new_index"]; len(values) > 0 && strings.TrimSpace(values[len(values)-1]) != "" {
		index, err := strconv.Atoi(strings.TrimSpace(values[len(values)-1]))
		if err != nil || index < 0 || index >= len(added) {
			return "", "", errors.New("the selected uploaded thumbnail is invalid")
		}
		return added[index].Path, added[index].ID, nil
	}
	if currentID != "" {
		for _, image := range append(append([]store.ProjectImage(nil), retained...), added...) {
			if image.ID == currentID {
				return image.Path, image.ID, nil
			}
		}
	}
	currentWasImage := false
	for _, image := range existing {
		if image.Path == currentPath {
			currentWasImage = true
			break
		}
	}
	if currentPath != "" {
		if !currentWasImage {
			return currentPath, "", nil
		}
		for _, image := range append(append([]store.ProjectImage(nil), retained...), added...) {
			if image.Path == currentPath {
				return currentPath, image.ID, nil
			}
		}
	}
	if len(retained) > 0 {
		return retained[0].Path, retained[0].ID, nil
	}
	if len(added) > 0 {
		return added[0].Path, added[0].ID, nil
	}
	return "", "", nil
}

func lastFormValue(form *multipart.Form, key string) string {
	values := form.Value[key]
	if len(values) == 0 {
		return ""
	}
	return values[len(values)-1]
}

func projectImagePaths(images []store.ProjectImage) []string {
	out := make([]string, 0, len(images))
	for _, image := range images {
		if image.Path != "" {
			out = append(out, image.Path)
		}
	}
	return out
}

func removedImagePaths(existing, retained []string) []string {
	kept := make(map[string]struct{}, len(retained))
	for _, imagePath := range retained {
		kept[imagePath] = struct{}{}
	}
	out := []string{}
	for _, imagePath := range existing {
		if _, ok := kept[imagePath]; !ok {
			out = append(out, imagePath)
		}
	}
	return out
}

func (s *Server) aboutImage(path string, metadata store.AboutImageMetadata) *store.PublicProjectImage {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	url := publicUploadURL(path)
	if url == "" {
		return nil
	}
	alt := strings.TrimSpace(metadata.AltText)
	if alt == "" {
		alt = strings.TrimSpace(metadata.Title)
	}
	if alt == "" {
		alt = "About image"
	}
	title := strings.TrimSpace(metadata.Title)
	if title == "" {
		title = "untitled"
	}
	image := &store.PublicProjectImage{
		ID: "about", URL: url, Title: title, Date: strings.TrimSpace(metadata.Date),
		Description: strings.TrimSpace(metadata.Description), AltText: alt, FocalX: 50, FocalY: 50,
		DeepLink: "/about/#image-about",
	}
	if asset, err := s.store.MediaAssetByPath(path); err == nil {
		public := asset.Public()
		image.Width = public.Width
		image.Height = public.Height
		image.SizeBytes = public.SizeBytes
		image.ProcessingStatus = public.ProcessingStatus
		image.SHA256 = public.SHA256
		image.ColorProfile = public.ColorProfile
		image.Sources = public.Sources
		image.SrcSet = public.SrcSet
	}
	return image
}

func (s *Server) ownerAvatarPath() string {
	owner, err := s.store.FirstUser()
	if err != nil {
		return ""
	}
	return owner.AvatarPath
}

func (s *Server) publicAbout(a store.AboutPage) store.PublicAboutPage {
	public := a.Public()
	path := a.ImagePath
	metadata := a.ImageMetadata
	if strings.TrimSpace(path) == "" {
		path = s.ownerAvatarPath()
		metadata = store.AboutImageMetadata{Title: "untitled", AltText: "User photo"}
	}
	public.Image = s.aboutImage(path, metadata)
	if public.Image != nil {
		public.ImageURL = public.Image.URL
	}
	return public
}

func (s *Server) getAbout(w http.ResponseWriter, _ *http.Request) {
	a := s.store.About()
	writeJSON(w, http.StatusOK, map[string]any{"about": s.publicAbout(a)})
}
func (s *Server) getAboutAdmin(w http.ResponseWriter, _ *http.Request, _ store.User) {
	a := s.store.About()
	draftPath := a.DraftImagePath
	draftMetadata := a.DraftImageMetadata
	usingUserPhoto := false
	if strings.TrimSpace(draftPath) == "" {
		draftPath = a.ImagePath
		draftMetadata = a.ImageMetadata
	}
	if strings.TrimSpace(draftPath) == "" {
		draftPath = s.ownerAvatarPath()
		draftMetadata = store.AboutImageMetadata{Title: "untitled", AltText: "User photo"}
		usingUserPhoto = draftPath != ""
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"about": a, "public": s.publicAbout(a), "draft_image_url": publicUploadURL(draftPath),
		"draft_image": s.aboutImage(draftPath, draftMetadata), "using_user_photo": usingUserPhoto,
		"user_photo_url": publicUploadURL(s.ownerAvatarPath()),
	})
}
func (s *Server) updateAbout(w http.ResponseWriter, r *http.Request, _ store.User) {
	if !s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 16<<20, "invalid form") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	a := s.store.About()
	text := strings.TrimSpace(r.FormValue("text"))
	if text == "" {
		writeError(w, http.StatusUnprocessableEntity, "about text is required")
		return
	}
	links := []store.ContactLink{}
	if raw := r.FormValue("contact_links"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &links); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "contact links are invalid")
			return
		}
	}
	imagePath := a.DraftImagePath
	if imagePath == "" {
		imagePath = a.ImagePath
	}
	removeImage := r.FormValue("remove_image") == "1" || r.FormValue("remove_image") == "true"
	if removeImage {
		if a.DraftImagePath != "" && a.DraftImagePath != a.ImagePath {
			s.removeUnusedUploads([]string{a.DraftImagePath})
		}
		imagePath = ""
	}
	newPath, err := s.saveOptionalImage(r.MultipartForm, "image", "about")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if newPath != "" {
		imagePath = newPath
	}
	metadata := store.AboutImageMetadata{
		Title:       strings.TrimSpace(r.FormValue("image_title")),
		Date:        strings.TrimSpace(r.FormValue("image_date")),
		Description: strings.TrimSpace(r.FormValue("image_description")),
		AltText:     strings.TrimSpace(r.FormValue("image_alt_text")),
	}
	imageDisplaySizeValue := strings.TrimSpace(r.FormValue("image_display_size"))
	if imageDisplaySizeValue == "" {
		imageDisplaySizeValue = a.DraftImageDisplaySize
		if imageDisplaySizeValue == "" {
			imageDisplaySizeValue = a.ImageDisplaySize
		}
	}
	imageDisplaySize := store.NormalizeAboutImageDisplaySize(imageDisplaySizeValue)
	if imagePath == "" {
		metadata = store.AboutImageMetadata{}
	}
	a.DraftText = text
	a.DraftLinks = links
	a.DraftImagePath = imagePath
	a.DraftImageMetadata = metadata
	a.DraftImageDisplaySize = imageDisplaySize
	action := r.FormValue("action")
	if action == "publish" {
		old := a.ImagePath
		a.Text = text
		a.ContactLinks = links
		a.ImagePath = imagePath
		a.ImageMetadata = metadata
		a.ImageDisplaySize = imageDisplaySize
		a.PublishedAt = time.Now().UTC()
		if old != "" && old != imagePath {
			s.removeUnusedUploads([]string{old})
		}
	}
	saved, err := s.store.SaveAbout(a)
	if err != nil {
		if newPath != "" {
			removeUpload(s.config.DataDir, newPath)
		}
		s.internalError(w, err)
		return
	}
	publicSaved := s.publicAbout(saved)
	usingUserPhoto := saved.DraftImagePath == "" && saved.ImagePath == "" && s.ownerAvatarPath() != ""
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "about page saved", "about": saved, "public": publicSaved,
		"draft_image_url": publicSaved.ImageURL, "draft_image": publicSaved.Image, "using_user_photo": usingUserPhoto,
		"user_photo_url": publicUploadURL(s.ownerAvatarPath()),
	})
}

func houseWordCount(values ...string) int {
	count := 0
	for _, value := range values {
		count += len(houseWordPattern.FindAllString(value, -1))
	}
	return count
}

func (s *Server) siteHouseCount(projects []store.Project, exhibitions []store.PublicExhibition, listening store.ListeningState) int {
	count := 0
	for _, project := range projects {
		count += houseWordCount(project.Title, project.Description, project.Text, project.Group, project.PasswordHint)
		for _, image := range project.Images {
			count += houseWordCount(image.Title, image.Description, image.AltText)
		}
		for _, asset := range project.Assets {
			count += houseWordCount(asset.Title, asset.Description, asset.Creator, asset.OriginalName)
		}
	}
	about := s.store.About()
	count += houseWordCount(about.Text, about.ImageMetadata.Title, about.ImageMetadata.Description, about.ImageMetadata.AltText)
	for _, link := range about.ContactLinks {
		count += houseWordCount(link.Label)
	}
	for _, exhibition := range exhibitions {
		count += houseWordCount(exhibition.Title, exhibition.Text)
		for _, item := range exhibition.Items {
			count += houseWordCount(item.Caption)
		}
	}
	settings := s.store.Settings()
	count += houseWordCount(settings.SiteTitle, settings.Intro, settings.HouseDescription)
	for _, motd := range listening.MOTDs {
		count += houseWordCount(motd.Text)
	}
	count += houseWordCount(listening.Laboratory.LabelText, listening.Laboratory.Prefix, listening.Laboratory.Suffix, listening.Laboratory.CustomTemplate)
	return count
}

func (s *Server) getAccount(w http.ResponseWriter, _ *http.Request, user store.User) {
	projects := s.store.Projects(true)
	exhibitionRecords := s.store.Exhibitions(true)
	exhibitions := len(exhibitionRecords)
	articles, collections, drafts, published, scheduled, unlisted, archived := 0, 0, 0, 0, 0, 0, 0
	uploadedAudio, uploadedDocuments, uploadedZIPs := 0, 0, 0
	recent := []store.PublicProject{}
	for _, p := range projects {
		if p.Type == store.ProjectTypeArticle {
			articles++
		} else {
			collections++
		}
		switch p.Status {
		case store.ProjectStatusDraft:
			drafts++
		case store.ProjectStatusPublished:
			published++
		case store.ProjectStatusScheduled:
			scheduled++
		case store.ProjectStatusUnlisted:
			unlisted++
		case store.ProjectStatusArchived:
			archived++
		}
		for _, asset := range p.Assets {
			switch asset.Kind {
			case store.AssetKindAudio:
				uploadedAudio++
			case store.AssetKindArchive:
				if asset.Format == "zip" {
					uploadedZIPs++
				}
			case store.AssetKindDocument, store.AssetKindText:
				if asset.Format == "pdf" || asset.Format == "odt" || asset.Format == "txt" {
					uploadedDocuments++
				}
			}
		}
		if p.Status != store.ProjectStatusArchived && len(recent) < 5 {
			recent = append(recent, p.Public())
		}
	}
	listening := s.store.ListeningState()
	houses := s.siteHouseCount(projects, exhibitionRecords, listening)
	writeJSON(w, http.StatusOK, map[string]any{"user": user.Public(), "stats": map[string]int{
		"projects": len(projects), "articles": articles, "collections": collections,
		"drafts": drafts, "published": published, "scheduled": scheduled, "unlisted": unlisted, "archived": archived, "exhibitions": exhibitions,
		"uploaded_audio": uploadedAudio, "uploaded_documents": uploadedDocuments, "uploaded_zips": uploadedZIPs,
		"media_assets": len(s.store.MediaAssets()), "listening_publications": len(listening.History), "houses": houses,
	}, "diagnostics": s.store.Diagnostics(), "recent_projects": recent, "listening": listening.Summary(strings.TrimSpace(s.config.LastFMAPIKey) != "")})
}
func (s *Server) updateUserPhoto(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 8<<20, "invalid user photo") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["photo"]
	if len(files) != 1 {
		writeError(w, http.StatusUnprocessableEntity, "select one user photo")
		return
	}
	path, err := s.saveImage(files[0], "avatars")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	updated, err := s.store.UpdateAvatarPath(user.ID, path)
	if err != nil {
		removeUpload(s.config.DataDir, path)
		s.internalError(w, err)
		return
	}
	if user.AvatarPath != "" && user.AvatarPath != path {
		removeUpload(s.config.DataDir, user.AvatarPath)
	}
	s.audit(user, "update", "user-photo", strconv.FormatInt(user.ID, 10), nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "user photo updated", "user": updated.Public()})
}

func (s *Server) updateFavicon(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.parseMultipart(w, r, 3<<20, 3<<20, "invalid favicon") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["favicon"]
	if len(files) != 1 {
		writeError(w, http.StatusUnprocessableEntity, "select one favicon.ico file")
		return
	}
	contents, err := readFavicon(files[0])
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.saveFavicon(contents); err != nil {
		s.internalError(w, fmt.Errorf("save favicon: %w", err))
		return
	}
	s.audit(user, "update", "favicon", "site", nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "favicon updated", "url": fmt.Sprintf("/favicon.ico?v=%d", time.Now().Unix())})
}

func (s *Server) deleteUserPhoto(w http.ResponseWriter, _ *http.Request, user store.User) {
	updated, err := s.store.UpdateAvatarPath(user.ID, "")
	if err != nil {
		s.internalError(w, err)
		return
	}
	if user.AvatarPath != "" {
		removeUpload(s.config.DataDir, user.AvatarPath)
	}
	s.audit(user, "delete", "user-photo", strconv.FormatInt(user.ID, 10), nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "user photo removed", "user": updated.Public()})
}

func (s *Server) updateUsername(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Username        string `json:"username"`
		CurrentPassword string `json:"current_password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if err := validateUsername(input.Username); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	updated, err := s.store.UpdateUsername(user.ID, input.Username)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, "username is already in use")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated.Public()})
}
func (s *Server) updatePassword(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		CurrentPassword      string `json:"current_password"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"password_confirmation"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if err := validatePassword(input.Password); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if input.Password != input.PasswordConfirmation {
		writeError(w, http.StatusUnprocessableEntity, "passwords do not match")
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		s.internalError(w, err)
		return
	}
	updated, err := s.store.UpdatePasswordRecovery(user.ID, hash, "", true)
	if err != nil {
		s.internalError(w, err)
		return
	}
	_ = s.sessions.SetVersionedSession(w, updated.ID, updated.SessionVersion)
	writeJSON(w, http.StatusOK, map[string]string{"message": "password updated"})
}
func (s *Server) regenerateRecoveryKey(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		CurrentPassword string `json:"current_password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	key := auth.GenerateRecoveryKey()
	updated, err := s.store.UpdatePasswordRecovery(user.ID, "", auth.HashRecoveryKey(key), true)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := s.sessions.SetVersionedSession(w, updated.ID, updated.SessionVersion); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"recovery_key": key})
}
func (s *Server) deleteAllProjects(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.verifyCurrentPassword(w, r, user) {
		return
	}
	projects, err := s.store.DeleteAllProjects()
	if err != nil {
		s.internalError(w, err)
		return
	}
	for _, p := range projects {
		s.removeUnusedUploads(p.AllStoredPaths())
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "all projects deleted"})
}
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.verifyCurrentPassword(w, r, user) {
		return
	}
	projects, _ := s.store.DeleteAllProjects()
	for _, p := range projects {
		s.removeUnusedUploads(p.AllStoredPaths())
	}
	if err := s.store.DeleteUser(user.ID); err != nil {
		s.internalError(w, err)
		return
	}
	s.sessions.ClearSession(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "account deleted"})
}
func (s *Server) verifyCurrentPassword(w http.ResponseWriter, r *http.Request, user store.User) bool {
	var input struct {
		CurrentPassword string `json:"current_password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return false
	}
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return false
	}
	return true
}

func (s *Server) saveOptionalImage(form *multipart.Form, field, folder string) (string, error) {
	files := form.File[field]
	if len(files) == 0 || files[0].Size == 0 {
		return "", nil
	}
	path, err := s.saveImage(files[0], folder)
	if err != nil {
		return "", err
	}
	asset, _, err := s.registerProcessedMedia(path, files[0].Filename, "", "")
	if err != nil {
		removeUpload(s.config.DataDir, path)
		return "", err
	}
	return asset.Path, nil
}
func (s *Server) saveProjectImages(form *multipart.Form, metadata []store.ProjectImage) ([]store.ProjectImage, error) {
	files := append([]*multipart.FileHeader(nil), form.File["images"]...)
	files = append(files, form.File["image"]...)
	if len(metadata) != len(files) {
		return nil, errors.New("image metadata does not match the uploaded images")
	}
	images := make([]store.ProjectImage, 0, len(files))
	succeeded := false
	defer func() {
		if !succeeded {
			s.removeUnusedUploads(projectImagePaths(images))
		}
	}()
	for index, file := range files {
		if file.Size == 0 {
			continue
		}
		imagePath, err := s.saveImage(file, "projects")
		if err != nil {
			return nil, err
		}
		image := metadata[index]
		if image.ID == "" {
			image.ID = strings.ToLower(randomFilename())
		}
		asset, _, err := s.registerProcessedMedia(imagePath, file.Filename, image.Title, image.AltText)
		if err != nil {
			removeUpload(s.config.DataDir, imagePath)
			return nil, err
		}
		image.Path = asset.Path
		image.Width, image.Height, image.SizeBytes, image.ProcessingStatus = asset.Width, asset.Height, asset.SizeBytes, asset.ProcessingStatus
		image.SHA256, image.ColorProfile = asset.SHA256, asset.ColorProfile
		image.Animated, image.FrameCount, image.DurationMS, image.PosterPath = asset.Animated, asset.FrameCount, asset.DurationMS, asset.PosterPath
		absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path))
		image.CapturedAt, image.Camera, image.Lens, image.Exposure, image.ISO = identifyEXIF(magickBinary(), absolute)
		useEXIFDate := strings.EqualFold(strings.TrimSpace(lastFormValue(form, "use_exif_dates")), "true") || strings.TrimSpace(lastFormValue(form, "use_exif_dates")) == "1"
		publishEXIF := strings.EqualFold(strings.TrimSpace(lastFormValue(form, "publish_exif")), "true") || strings.TrimSpace(lastFormValue(form, "publish_exif")) == "1"
		if useEXIFDate && image.Date == "" {
			image.Date = image.CapturedAt
		}
		if !publishEXIF {
			image.Camera = ""
			image.Lens = ""
			image.Exposure = ""
			image.ISO = ""
		}
		image.Derivatives = append([]store.ImageDerivative(nil), asset.Derivatives...)
		images = append(images, image)
	}
	succeeded = true
	return images, nil
}

func (s *Server) saveImage(header *multipart.FileHeader, folder string) (string, error) {
	if header == nil || header.Size <= 0 {
		return "", errors.New("image is empty")
	}
	if header.Size > s.config.MaxImageBytes {
		return "", fmt.Errorf("image exceeds the %s per-file limit", humanByteLimit(s.config.MaxImageBytes))
	}
	if s.config.MaxStorageBytes > 0 {
		used, err := directorySize(filepath.Join(s.config.DataDir, "uploads"))
		if err != nil {
			return "", errors.New("could not inspect available storage")
		}
		if used+header.Size > s.config.MaxStorageBytes {
			return "", errors.New("archive storage limit would be exceeded")
		}
	}
	file, err := header.Open()
	if err != nil {
		return "", errors.New("could not read image")
	}
	defer file.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", errors.New("could not inspect image")
	}
	head = head[:n]
	contentType := http.DetectContentType(head)
	extensions := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}
	ext, ok := extensions[contentType]
	if !ok {
		return "", errors.New("image must be JPEG, PNG, GIF, or WebP")
	}
	name := randomFilename() + ext
	relative := filepath.ToSlash(filepath.Join(folder, name))
	absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(absolute), 0o750); err != nil {
		return "", errors.New("could not create upload directory")
	}
	out, err := os.OpenFile(absolute, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return "", errors.New("could not save image")
	}
	written := int64(0)
	cleanup := func() { _ = out.Close(); _ = os.Remove(absolute) }
	if count, err := out.Write(head); err != nil {
		cleanup()
		return "", errors.New("could not save image")
	} else {
		written += int64(count)
	}
	remaining := s.config.MaxImageBytes - written
	count, err := io.Copy(out, io.LimitReader(file, remaining+1))
	written += count
	if err != nil || written > s.config.MaxImageBytes {
		cleanup()
		if written > s.config.MaxImageBytes {
			return "", fmt.Errorf("image exceeds the %s per-file limit", humanByteLimit(s.config.MaxImageBytes))
		}
		return "", errors.New("could not save image")
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(absolute)
		return "", errors.New("could not save image")
	}
	width, height, _ := inspectImageFile(absolute)
	if width <= 0 || height <= 0 {
		_ = os.Remove(absolute)
		return "", errors.New("uploaded file could not be decoded as an image")
	}
	pixels := int64(width) * int64(height)
	if pixels <= 0 || pixels > s.config.MaxImagePixels {
		_ = os.Remove(absolute)
		return "", fmt.Errorf("image dimensions exceed the %d megapixel limit", s.config.MaxImagePixels/1_000_000)
	}
	return relative, nil
}

func (s *Server) parseMultipart(w http.ResponseWriter, r *http.Request, maximum, memory int64, message string) bool {
	if maximum <= 0 {
		maximum = s.config.MaxUploadRequestBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maximum)
	if err := r.ParseMultipartForm(memory); err != nil {
		var maxError *http.MaxBytesError
		if errors.As(err, &maxError) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request exceeds the %s upload limit", humanByteLimit(maximum)))
		} else {
			writeError(w, http.StatusBadRequest, message)
		}
		return false
	}
	return true
}

func directorySize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	return total, err
}

func humanByteLimit(value int64) string {
	const megabyte = int64(1024 * 1024)
	if value%megabyte == 0 {
		return fmt.Sprintf("%d MB", value/megabyte)
	}
	return fmt.Sprintf("%d bytes", value)
}

func randomFilename() string {
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
func removeUpload(dataDir, relative string) {
	if relative == "" {
		return
	}
	_ = os.Remove(filepath.Join(dataDir, "uploads", filepath.FromSlash(relative)))
}
func (s *Server) removeUnusedUploads(paths []string) {
	for _, path := range paths {
		if s.store.IsMediaPathUsed(path) || s.store.IsProjectAssetPathUsed(path) {
			continue
		}
		asset, _ := s.store.MediaAssetByPath(path)
		removeUpload(s.config.DataDir, path)
		if deleted, err := s.store.DeleteMediaAsset(path); err == nil {
			s.removeDerivatives(deleted.Derivatives)
		} else {
			s.removeDerivatives(asset.Derivatives)
		}
	}
}

func removeUploads(dataDir string, paths []string) {
	for _, p := range paths {
		removeUpload(dataDir, p)
	}
}
func publicUploadURL(relative string) string {
	relative = filepath.ToSlash(strings.TrimSpace(relative))
	relative = strings.TrimPrefix(relative, "/")
	if relative == "" {
		return ""
	}
	return "/uploads/" + relative
}

type userHandler func(http.ResponseWriter, *http.Request, store.User)

func (s *Server) requireUser(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := s.currentUser(r)
		if !ok {
			s.sessions.ClearSession(w)
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r, user)
	}
}
func (s *Server) requireCSRF(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.sessions.ValidCSRF(r) {
			writeError(w, http.StatusForbidden, "invalid CSRF token")
			return
		}
		next(w, r)
	}
}
func (s *Server) csrfCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.sessions.EnsureCSRF(w, r); next.ServeHTTP(w, r) })
}
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		if s.config.AppEnv == "production" {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.config.Logger.Info("request", "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(start).Milliseconds())
	})
}
func (s *Server) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.config.Logger.Error("panic", "value", recovered)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
func decodeJSON(r *http.Request, target any) error {
	contents, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
	if err != nil || len(contents) > 1<<20 {
		return errors.New("invalid JSON body")
	}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("invalid JSON body")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func (s *Server) internalError(w http.ResponseWriter, err error) {
	s.config.Logger.Error("internal error", "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func ParseBoolEnv(name string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
