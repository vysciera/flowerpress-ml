package store

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"neworigami/internal/sqlite"
)

// Owner is the single account.
type Owner struct {
	Username       string    `json:"username"`
	PasswordHash   string    `json:"-"`
	RecoveryHash   string    `json:"-"`
	SessionVersion int64     `json:"-"`
	Avatar         string    `json:"avatar,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// GetOwner returns the owner, or ErrNotFound before setup.
func (s *Store) GetOwner() (Owner, error) {
	row, err := s.db.QueryRow(`SELECT username, password_hash, recovery_hash, session_version, COALESCE(avatar,''), created_at, updated_at FROM owner WHERE id = 1`)
	if errors.Is(err, sqlite.ErrNoRows) {
		return Owner{}, ErrNotFound
	}
	if err != nil {
		return Owner{}, err
	}
	var o Owner
	return o, sqlite.Scan(row, &o.Username, &o.PasswordHash, &o.RecoveryHash, &o.SessionVersion, &o.Avatar, &o.CreatedAt, &o.UpdatedAt)
}

// HasOwner reports whether setup has happened.
func (s *Store) HasOwner() bool {
	_, err := s.GetOwner()
	return err == nil
}

// CreateOwner stores the account once; a second call is a conflict.
func (s *Store) CreateOwner(username, passwordHash, recoveryHash string) (Owner, error) {
	username = strings.TrimSpace(username)
	if !validUsername(username) {
		return Owner{}, invalid("a username is 1-40 letters, digits, dots, dashes or underscores")
	}
	now := s.Now()
	err := s.db.Exec(`INSERT INTO owner(id, username, password_hash, recovery_hash, session_version, created_at, updated_at) VALUES (1, ?, ?, ?, 1, ?, ?)`,
		username, passwordHash, recoveryHash, now, now)
	if sqlite.IsConstraint(err) {
		return Owner{}, ErrConflict
	}
	if err != nil {
		return Owner{}, err
	}
	return s.GetOwner()
}

// OwnerChange edits the account; nil fields stay as they are. Revoke bumps
// the session version, signing every browser out.
type OwnerChange struct {
	Username     *string
	PasswordHash *string
	RecoveryHash *string
	Avatar       *string
	Revoke       bool
}

// UpdateOwner applies a change.
func (s *Store) UpdateOwner(c OwnerChange) (Owner, error) {
	err := s.db.Tx(func(tx *sqlite.Tx) error {
		if c.Username != nil {
			name := strings.TrimSpace(*c.Username)
			if !validUsername(name) {
				return invalid("a username is 1-40 letters, digits, dots, dashes or underscores")
			}
			if err := tx.Exec(`UPDATE owner SET username = ? WHERE id = 1`, name); err != nil {
				return err
			}
		}
		if c.PasswordHash != nil {
			if err := tx.Exec(`UPDATE owner SET password_hash = ? WHERE id = 1`, *c.PasswordHash); err != nil {
				return err
			}
		}
		if c.RecoveryHash != nil {
			if err := tx.Exec(`UPDATE owner SET recovery_hash = ? WHERE id = 1`, *c.RecoveryHash); err != nil {
				return err
			}
		}
		if c.Avatar != nil {
			var avatar any
			if *c.Avatar != "" {
				avatar = *c.Avatar
			}
			if err := tx.Exec(`UPDATE owner SET avatar = ? WHERE id = 1`, avatar); err != nil {
				return err
			}
		}
		if c.Revoke {
			if err := tx.Exec(`UPDATE owner SET session_version = session_version + 1 WHERE id = 1`); err != nil {
				return err
			}
		}
		return tx.Exec(`UPDATE owner SET updated_at = ? WHERE id = 1`, s.Now())
	})
	if err != nil {
		return Owner{}, err
	}
	return s.GetOwner()
}

func validUsername(name string) bool {
	if name == "" || len(name) > 40 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// GetSetting decodes a settings row into v; a missing row leaves v as is.
func (s *Store) GetSetting(key string, v any) error {
	row, err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key)
	if errors.Is(err, sqlite.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(row[0].(string)), v)
}

// PutSetting stores v as a settings row.
func (s *Store) PutSetting(key string, v any) error {
	return s.db.Exec(`INSERT INTO settings(key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, key, mustJSON(v), s.Now())
}

// AuditEntry is one recorded owner action.
type AuditEntry struct {
	ID      int64     `json:"id"`
	At      time.Time `json:"at"`
	Action  string    `json:"action"`
	Subject string    `json:"subject,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	IP      string    `json:"ip,omitempty"`
}

// Audit records an action; failures are ignored (the audit log never blocks work).
func (s *Store) Audit(action, subject, detail, ip string) {
	_ = s.db.Exec(`INSERT INTO audit(at, action, subject, detail, ip) VALUES (?, ?, ?, ?, ?)`, s.Now(), action, subject, detail, ip)
	_ = s.db.Exec(`DELETE FROM audit WHERE id <= (SELECT id FROM audit ORDER BY id DESC LIMIT 1 OFFSET 5000)`)
}

// AuditLog returns the newest entries first.
func (s *Store) AuditLog(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT id, at, action, subject, detail, ip FROM audit ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]AuditEntry, 0, len(rows.Values))
	for _, row := range rows.Values {
		var e AuditEntry
		if err := sqlite.Scan(row, &e.ID, &e.At, &e.Action, &e.Subject, &e.Detail, &e.IP); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// ListeningPublication is one published track, kept as history.
type ListeningPublication struct {
	ID          int64           `json:"id"`
	Kind        string          `json:"kind"`
	Payload     json.RawMessage `json:"payload"`
	PublishedAt time.Time       `json:"published_at"`
}

// AddListeningPublication records a publication and keeps the newest 200.
func (s *Store) AddListeningPublication(kind string, payload any) error {
	if err := s.db.Exec(`INSERT INTO listening_publications(kind, payload, published_at) VALUES (?, ?, ?)`, kind, mustJSON(payload), s.Now()); err != nil {
		return err
	}
	return s.db.Exec(`DELETE FROM listening_publications WHERE id <= (SELECT id FROM listening_publications ORDER BY id DESC LIMIT 1 OFFSET 200)`)
}

// ListeningHistory returns publications, newest first.
func (s *Store) ListeningHistory(limit int) ([]ListeningPublication, error) {
	rows, err := s.db.Query(`SELECT id, kind, payload, published_at FROM listening_publications ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ListeningPublication, 0, len(rows.Values))
	for _, row := range rows.Values {
		var p ListeningPublication
		var payload string
		if err := sqlite.Scan(row, &p.ID, &p.Kind, &payload, &p.PublishedAt); err != nil {
			return nil, err
		}
		p.Payload = json.RawMessage(payload)
		out = append(out, p)
	}
	return out, nil
}

// DeleteListeningPublication removes one history entry.
func (s *Store) DeleteListeningPublication(id int64) error {
	return s.db.Exec(`DELETE FROM listening_publications WHERE id = ?`, id)
}
