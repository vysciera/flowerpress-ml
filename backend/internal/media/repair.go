package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// HashFile returns a file's SHA-256 and size.
func HashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// Verify reports whether an original's bytes still hash to its name.
func (l *Library) Verify(sha string) (bool, error) {
	if !validSHA(sha) {
		return false, os.ErrNotExist
	}
	got, _, err := HashFile(l.objectPath(sha))
	if err != nil {
		return false, err
	}
	return got == sha, nil
}

// Adopt installs the file at src as the original sha, after checking its
// content: a hard link when the file system allows it, otherwise a copy.
// An existing original is left alone.
func (l *Library) Adopt(src, sha string) error { return l.adopt(src, sha, true) }

// AdoptChecked is Adopt for a file whose content the caller has just
// verified: it isn't hashed again unless it has to be copied.
func (l *Library) AdoptChecked(src, sha string) error { return l.adopt(src, sha, false) }

func (l *Library) adopt(src, sha string, verify bool) error {
	if !validSHA(sha) {
		return os.ErrNotExist
	}
	dest := l.objectPath(sha)
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	if verify {
		if got, _, err := HashFile(src); err != nil {
			return err
		} else if got != sha {
			return errors.New("the copy doesn't match its checksum")
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	if err := os.Link(src, dest); err == nil {
		_ = os.Chmod(dest, 0o400)
		return nil
	}
	tmpDir := filepath.Join(l.Root, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(tmpDir, "adopt-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	in, err := os.Open(src)
	if err != nil {
		tmp.Close()
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), in)
	in.Close()
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		return errors.New("the copy changed while it was read")
	}
	if err := os.Chmod(tmp.Name(), 0o400); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

// SetAside moves a damaged original out of the library into
// <root>/damaged/, keeping the bytes for inspection. It returns the new path.
func (l *Library) SetAside(sha string) (string, error) {
	if !validSHA(sha) {
		return "", os.ErrNotExist
	}
	dir := filepath.Join(l.Root, "damaged")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, sha+"-"+time.Now().UTC().Format("20060102T150405"))
	if err := os.Rename(l.objectPath(sha), dest); err != nil {
		return "", err
	}
	return dest, nil
}

// HasRendition reports whether a rendition's file exists.
func (l *Library) HasRendition(sha, name, ext string) bool {
	_, err := os.Stat(l.RenditionPath(sha, name, ext))
	return err == nil
}

// CleanStaleTemp removes upload and quarantine leftovers older than age
// while the server runs (CleanTemp empties the directory only at start).
func (l *Library) CleanStaleTemp(age time.Duration) int {
	dir := filepath.Join(l.Root, "tmp")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "upload-") && !strings.HasPrefix(name, "quarantine-") && !strings.HasPrefix(name, "adopt-") {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < age {
			continue
		}
		if os.RemoveAll(filepath.Join(dir, name)) == nil {
			removed++
		}
	}
	return removed
}
