package httpapi

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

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
		s.store.AppendAudit(input.Username, "failure", "login", "", map[string]any{"remote_address": s.clientAddress(r)})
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
