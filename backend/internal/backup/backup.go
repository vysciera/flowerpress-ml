// Package backup makes, verifies and restores consistent snapshots: an
// online copy of the database plus every original. Originals are immutable
// and content-addressed, so a snapshot hard-links them when it can.
package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"neworigami/internal/media"
	"neworigami/internal/sqlite"
	"neworigami/internal/store"
)

// Manifest describes a snapshot.
type Manifest struct {
	Format    int       `json:"format"`
	CreatedAt time.Time `json:"created_at"`
	Schema    int       `json:"schema"`
	Database  string    `json:"database_sha256"`
	Objects   []string  `json:"objects"`
}

// Info is a snapshot on disk.
type Info struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	Objects   int       `json:"objects"`
	Bytes     int64     `json:"bytes"`
}

const prefix = "flowerpress-"

// Create writes a snapshot into dir and keeps the newest `keep` (0 keeps all).
func Create(st *store.Store, lib *media.Library, dir string, keep int) (Info, error) {
	if err := st.IntegrityCheck(); err != nil {
		return Info{}, err
	}
	now := time.Now().UTC()
	name := prefix + now.Format("20060102-150405.000")
	name = strings.Replace(name, ".", "-", 1)
	final := filepath.Join(dir, name)
	tmp := filepath.Join(dir, "."+name+".partial")
	if err := os.MkdirAll(filepath.Join(tmp, "objects"), 0o700); err != nil {
		return Info{}, err
	}
	fail := func(err error) (Info, error) {
		os.RemoveAll(tmp)
		return Info{}, err
	}
	db := filepath.Join(tmp, "flowerpress.db")
	if err := st.DB().Backup(db); err != nil {
		return fail(err)
	}
	sum, size, err := hashFile(db)
	if err != nil {
		return fail(err)
	}
	objects, err := lib.Objects()
	if err != nil {
		return fail(err)
	}
	sort.Strings(objects)
	var total int64 = size
	for _, sha := range objects {
		f, err := lib.Open(sha)
		if err != nil {
			return fail(err)
		}
		src := f.Name()
		info, _ := f.Stat()
		f.Close()
		dst := filepath.Join(tmp, "objects", sha[:2], sha[2:])
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return fail(err)
		}
		if err := os.Link(src, dst); err != nil {
			if err := copyFile(src, dst); err != nil {
				return fail(err)
			}
		}
		total += info.Size()
	}
	m := Manifest{Format: 1, CreatedAt: now, Schema: st.SchemaVersion(), Database: sum, Objects: objects}
	raw, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), raw, 0o600); err != nil {
		return fail(err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return fail(err)
	}
	if keep > 0 {
		prune(dir, keep)
	}
	return Info{Name: name, CreatedAt: now, Objects: len(objects), Bytes: total}, nil
}

func prune(dir string, keep int) {
	list, err := List(dir)
	if err != nil {
		return
	}
	for i := keep; i < len(list); i++ {
		os.RemoveAll(filepath.Join(dir, list[i].Name))
	}
}

// List returns snapshots, newest first.
func List(dir string) ([]Info, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Info{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Info{}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		m, err := readManifest(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		out = append(out, Info{Name: e.Name(), CreatedAt: m.CreatedAt, Objects: len(m.Objects)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func readManifest(path string) (Manifest, error) {
	var m Manifest
	raw, err := os.ReadFile(filepath.Join(path, "manifest.json"))
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(raw, &m)
}

// Verify checks a snapshot: database hash and integrity, and every object
// present with the content its name promises.
func Verify(path string) (Manifest, error) {
	m, err := readManifest(path)
	if err != nil {
		return m, fmt.Errorf("manifest: %w", err)
	}
	db := filepath.Join(path, "flowerpress.db")
	sum, _, err := hashFile(db)
	if err != nil {
		return m, err
	}
	if sum != m.Database {
		return m, errors.New("the database copy doesn't match its checksum")
	}
	conn, err := sqlite.Open(db)
	if err != nil {
		return m, err
	}
	row, err := conn.QueryRow(`PRAGMA integrity_check`)
	conn.Close()
	if err != nil || row[0] != "ok" {
		return m, fmt.Errorf("the database copy fails its integrity check: %v %v", row, err)
	}
	for _, sha := range m.Objects {
		got, _, err := hashFile(filepath.Join(path, "objects", sha[:2], sha[2:]))
		if err != nil {
			return m, fmt.Errorf("object %s: %w", sha[:12], err)
		}
		if got != sha {
			return m, fmt.Errorf("object %s is damaged", sha[:12])
		}
	}
	return m, nil
}

// Restore replaces dataDir's database and objects with a verified snapshot.
// The server must be stopped. The current state is kept as a snapshot first.
func Restore(path, dataDir string) error {
	if _, err := Verify(path); err != nil {
		return fmt.Errorf("verify: %w", err)
	}
	dbPath := filepath.Join(dataDir, "flowerpress.db")
	lib := &media.Library{Root: dataDir}
	if _, err := os.Stat(dbPath); err == nil {
		current, err := store.Open(dbPath)
		if err != nil {
			return fmt.Errorf("open the current database: %w", err)
		}
		_, err = Create(current, lib, filepath.Join(dataDir, "backups"), 0)
		current.Close()
		if err != nil {
			return fmt.Errorf("snapshot the current state first: %w", err)
		}
	}
	staging := filepath.Join(dataDir, ".restore")
	os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := copyFile(filepath.Join(path, "flowerpress.db"), filepath.Join(staging, "flowerpress.db")); err != nil {
		return err
	}
	if err := filepath.WalkDir(filepath.Join(path, "objects"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(path, p)
		dst := filepath.Join(staging, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := os.Link(p, dst); err != nil {
			return copyFile(p, dst)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		os.Remove(dbPath + suffix)
	}
	old := filepath.Join(dataDir, ".objects-old")
	os.RemoveAll(old)
	if err := os.Rename(filepath.Join(dataDir, "objects"), old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(filepath.Join(staging, "objects"), filepath.Join(dataDir, "objects")); err != nil {
		_ = os.Rename(old, filepath.Join(dataDir, "objects"))
		return err
	}
	if err := os.Rename(filepath.Join(staging, "flowerpress.db"), dbPath); err != nil {
		return err
	}
	os.RemoveAll(old)
	// Renditions are regenerated from the restored originals.
	os.RemoveAll(filepath.Join(dataDir, "renditions"))
	restored, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer restored.Close()
	return restored.DB().Exec(`DELETE FROM renditions; DELETE FROM jobs; INSERT INTO jobs(kind, subject, created_at) SELECT 'render', sha, 0 FROM materials WHERE mime LIKE 'image/%' OR mime LIKE 'audio/%';`)
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
