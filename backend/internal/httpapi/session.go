package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

type sessionView struct {
	Authenticated bool         `json:"authenticated"`
	SetupRequired bool         `json:"setup_required"`
	Owner         *ownerView   `json:"owner,omitempty"`
	Site          siteSettings `json:"site"`
	Version       string       `json:"version"`
}

type ownerView struct {
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

func (s *Server) ownerView(o store.Owner) *ownerView {
	v := &ownerView{Username: o.Username}
	if o.Avatar != "" {
		v.AvatarURL = s.renditionURL(o.Avatar, "w640")
	}
	return v
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) (any, error) {
	v := sessionView{SetupRequired: !s.store.HasOwner(), Version: s.cfg.Version}
	v.Site = s.siteSettings()
	if s.isOwner(r) {
		o, err := s.store.GetOwner()
		if err != nil {
			return nil, err
		}
		v.Authenticated, v.Owner = true, s.ownerView(o)
	}
	return v, nil
}

type setupRequest struct {
	Username             string `json:"username"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	SetupToken           string `json:"setup_token"`
	SiteTitle            string `json:"site_title"`
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) (any, error) {
	if !s.allow("setup", s.clientIP(r), 5, 15*time.Minute) {
		return nil, fail(http.StatusTooManyRequests, "too many attempts; try again later")
	}
	var in setupRequest
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if s.store.HasOwner() {
		return nil, fail(http.StatusConflict, "this archive already has an owner")
	}
	if s.cfg.SetupToken == "" || !auth.EqualToken(strings.TrimSpace(in.SetupToken), s.cfg.SetupToken) {
		return nil, fail(http.StatusForbidden, "the setup token is wrong")
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		return nil, fail(http.StatusUnprocessableEntity, err.Error())
	}
	if in.Password != in.PasswordConfirmation {
		return nil, fail(http.StatusUnprocessableEntity, "the passwords don't match")
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	key, recoveryHash, err := auth.NewRecoveryKey()
	if err != nil {
		return nil, err
	}
	o, err := s.store.CreateOwner(in.Username, hash, recoveryHash)
	if errors.Is(err, store.ErrConflict) {
		return nil, fail(http.StatusConflict, "this archive already has an owner")
	}
	if err != nil {
		return nil, err
	}
	if title := strings.TrimSpace(in.SiteTitle); title != "" {
		site := s.siteSettings()
		site.Title = title
		_ = s.store.PutSetting("site", site)
	}
	s.cookies.SetSession(w, o.SessionVersion)
	s.store.Audit("owner.setup", o.Username, "", s.clientIP(r))
	return created{map[string]any{"owner": s.ownerView(o), "recovery_key": key}}, nil
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) (any, error) {
	var in loginRequest
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ip := s.clientIP(r)
	if !s.allow("login-ip", ip, 8, 15*time.Minute) || !s.allow("login-name", strings.ToLower(in.Username), 20, 15*time.Minute) {
		return nil, fail(http.StatusTooManyRequests, "too many attempts; try again later")
	}
	o, err := s.store.GetOwner()
	if err != nil || !strings.EqualFold(o.Username, strings.TrimSpace(in.Username)) || !auth.CheckPassword(o.PasswordHash, in.Password) {
		s.store.Audit("owner.login-failed", in.Username, "", ip)
		return nil, fail(http.StatusUnauthorized, "wrong username or password")
	}
	if auth.NeedsRehash(o.PasswordHash) {
		if hash, err := auth.HashPassword(in.Password); err == nil {
			o, _ = s.store.UpdateOwner(store.OwnerChange{PasswordHash: &hash})
		}
	}
	s.cookies.SetSession(w, o.SessionVersion)
	s.store.Audit("owner.login", o.Username, "", ip)
	return map[string]any{"owner": s.ownerView(o)}, nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) (any, error) {
	s.cookies.ClearSession(w)
	return nil, nil
}

type recoverRequest struct {
	Username             string `json:"username"`
	RecoveryKey          string `json:"recovery_key"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

// recoverAccount resets the password with the recovery key, rotates the key
// and signs every browser out.
func (s *Server) recoverAccount(w http.ResponseWriter, r *http.Request) (any, error) {
	if !s.allow("recover", s.clientIP(r), 5, 15*time.Minute) {
		return nil, fail(http.StatusTooManyRequests, "too many attempts; try again later")
	}
	var in recoverRequest
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	o, err := s.store.GetOwner()
	if err != nil || !strings.EqualFold(o.Username, strings.TrimSpace(in.Username)) || !auth.CheckRecoveryKey(o.RecoveryHash, in.RecoveryKey) {
		s.store.Audit("owner.recover-failed", in.Username, "", s.clientIP(r))
		return nil, fail(http.StatusUnauthorized, "the username or recovery key is wrong")
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		return nil, fail(http.StatusUnprocessableEntity, err.Error())
	}
	if in.Password != in.PasswordConfirmation {
		return nil, fail(http.StatusUnprocessableEntity, "the passwords don't match")
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	key, recoveryHash, err := auth.NewRecoveryKey()
	if err != nil {
		return nil, err
	}
	o, err = s.store.UpdateOwner(store.OwnerChange{PasswordHash: &hash, RecoveryHash: &recoveryHash, Revoke: true})
	if err != nil {
		return nil, err
	}
	s.cookies.SetSession(w, o.SessionVersion)
	s.store.Audit("owner.recovered", o.Username, "", s.clientIP(r))
	return map[string]any{"owner": s.ownerView(o), "recovery_key": key}, nil
}

type accountRequest struct {
	Username        *string `json:"username"`
	CurrentPassword string  `json:"current_password"`
	NewPassword     string  `json:"new_password"`
	Avatar          *string `json:"avatar"` // material sha, "" clears
	RotateRecovery  bool    `json:"rotate_recovery_key"`
	SignOutOthers   bool    `json:"sign_out_everywhere"`
}

func (s *Server) updateAccount(w http.ResponseWriter, r *http.Request) (any, error) {
	var in accountRequest
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	o, err := s.store.GetOwner()
	if err != nil {
		return nil, err
	}
	change := store.OwnerChange{Username: in.Username, Avatar: in.Avatar, Revoke: in.SignOutOthers}
	sensitive := in.NewPassword != "" || in.RotateRecovery || in.Username != nil
	if sensitive && !auth.CheckPassword(o.PasswordHash, in.CurrentPassword) {
		return nil, fail(http.StatusForbidden, "your current password is wrong")
	}
	if in.Avatar != nil && *in.Avatar != "" {
		m, err := s.store.GetMaterial(*in.Avatar)
		if err != nil || !strings.HasPrefix(m.MIME, "image/") {
			return nil, fail(http.StatusUnprocessableEntity, "the avatar must be an uploaded image")
		}
	}
	if in.NewPassword != "" {
		if err := auth.ValidatePassword(in.NewPassword); err != nil {
			return nil, fail(http.StatusUnprocessableEntity, err.Error())
		}
		hash, err := auth.HashPassword(in.NewPassword)
		if err != nil {
			return nil, err
		}
		change.PasswordHash, change.Revoke = &hash, true
	}
	var key string
	if in.RotateRecovery {
		var hash string
		if key, hash, err = auth.NewRecoveryKey(); err != nil {
			return nil, err
		}
		change.RecoveryHash = &hash
	}
	o, err = s.store.UpdateOwner(change)
	if err != nil {
		return nil, err
	}
	if change.Revoke {
		s.cookies.SetSession(w, o.SessionVersion) // keep this browser signed in
	}
	s.store.Audit("owner.account", o.Username, "", s.clientIP(r))
	out := map[string]any{"owner": s.ownerView(o)}
	if key != "" {
		out["recovery_key"] = key
	}
	return out, nil
}
