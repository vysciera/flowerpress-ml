// Package store is Flowerpress's persistence: the node graph, media records,
// publication snapshots, settings and the owner, in one SQLite database.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"neworigami/internal/sqlite"
)

// Errors callers map to HTTP statuses.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

// ValidationError is a problem with input, safe to show the owner.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

// IsValidation reports whether err is a ValidationError.
func IsValidation(err error) bool {
	var v *ValidationError
	return errors.As(err, &v)
}

// Store wraps the database connection.
type Store struct {
	db   *sqlite.Conn
	path string
	Now  func() time.Time
}

// Open opens the database at path and brings its schema up to date.
func Open(path string) (*Store, error) {
	db, err := sqlite.Open(path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, path: path, Now: func() time.Time { return time.Now().UTC() }}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the connection for backups and diagnostics.
func (s *Store) DB() *sqlite.Conn { return s.db }

func (s *Store) migrate() error {
	row, err := s.db.QueryRow(`PRAGMA user_version`)
	if err != nil {
		return err
	}
	var version int
	if err := sqlite.Scan(row, &version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("database schema %d is newer than this build (%d)", version, len(migrations))
	}
	for i := version; i < len(migrations); i++ {
		step := migrations[i]
		err := s.db.Tx(func(tx *sqlite.Tx) error {
			if err := tx.Exec(step); err != nil {
				return err
			}
			return tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1))
		})
		if err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
	}
	return nil
}

// SchemaVersion reports the applied migration count.
func (s *Store) SchemaVersion() int { return len(migrations) }

// Ping checks that the database answers.
func (s *Store) Ping() error {
	_, err := s.db.QueryRow(`SELECT 1`)
	return err
}

// IntegrityCheck runs SQLite's quick check.
func (s *Store) IntegrityCheck() error {
	row, err := s.db.QueryRow(`PRAGMA quick_check`)
	if err != nil {
		return err
	}
	if row[0] != "ok" {
		return fmt.Errorf("integrity check: %v", row[0])
	}
	return nil
}

// newID returns a time-ordered identifier: 12 hex digits of milliseconds and
// 12 random hex digits.
func newID(now time.Time) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%012x%s", now.UnixMilli(), hex.EncodeToString(b[:]))
}

func ms(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixMilli()
}

func msPtr(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UnixMilli()
}

func timePtr(v any) *time.Time {
	n, ok := v.(int64)
	if !ok {
		return nil
	}
	t := time.UnixMilli(n).UTC()
	return &t
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
