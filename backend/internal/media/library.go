// Package media stores material bytes content-addressed, derives facts from
// them, and makes renditions. It knows nothing about nodes or visibility.
package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Library is the on-disk store: objects/ab/cdef… for originals and
// renditions/<sha>/<name>.<ext> for derivatives.
type Library struct {
	Root string
}

// ErrTooLarge means an upload passed its size limit.
var ErrTooLarge = errors.New("the file is larger than the upload limit")

// ErrUnsupported means the bytes aren't an accepted type.
var ErrUnsupported = errors.New("this file type isn't accepted")

func (l *Library) objectPath(sha string) string {
	return filepath.Join(l.Root, "objects", sha[:2], sha[2:])
}

// Open opens an original.
func (l *Library) Open(sha string) (*os.File, error) {
	if !validSHA(sha) {
		return nil, os.ErrNotExist
	}
	return os.Open(l.objectPath(sha))
}

// Has reports whether the original exists on disk.
func (l *Library) Has(sha string) bool {
	if !validSHA(sha) {
		return false
	}
	_, err := os.Stat(l.objectPath(sha))
	return err == nil
}

// RenditionPath is where a rendition's bytes live.
func (l *Library) RenditionPath(sha, name, ext string) string {
	return filepath.Join(l.Root, "renditions", sha, name+"."+ext)
}

// Stored is the result of Put.
type Stored struct {
	SHA  string
	MIME string
	Size int64
	Ext  string
}

// Put streams r into the library: to a temp file while hashing, then fsync
// and rename into place unless the object already exists. The type is
// sniffed from the bytes and checked against the allowlist.
func (l *Library) Put(r io.Reader, limit int64, name string) (Stored, error) {
	tmpDir := filepath.Join(l.Root, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return Stored{}, err
	}
	f, err := os.CreateTemp(tmpDir, "upload-*")
	if err != nil {
		return Stored{}, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	head := make([]byte, 4096)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Stored{}, err
	}
	head = head[:n]
	if n == 0 {
		return Stored{}, errors.New("the file is empty")
	}
	mime, ext := Sniff(head, name)
	if mime == "" {
		return Stored{}, ErrUnsupported
	}
	hash := sha256.New()
	w := io.MultiWriter(f, hash)
	if _, err := w.Write(head); err != nil {
		return Stored{}, err
	}
	size, err := io.Copy(w, io.LimitReader(r, limit-int64(n)+1))
	if err != nil {
		return Stored{}, err
	}
	size += int64(n)
	if size > limit {
		return Stored{}, ErrTooLarge
	}
	if err := f.Sync(); err != nil {
		return Stored{}, err
	}
	sha := hex.EncodeToString(hash.Sum(nil))
	dest := l.objectPath(sha)
	if _, err := os.Stat(dest); err == nil {
		return Stored{SHA: sha, MIME: mime, Size: size, Ext: ext}, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return Stored{}, err
	}
	if err := f.Close(); err != nil {
		return Stored{}, err
	}
	if err := os.Chmod(f.Name(), 0o400); err != nil {
		return Stored{}, err
	}
	if err := os.Rename(f.Name(), dest); err != nil {
		return Stored{}, err
	}
	if dir, err := os.Open(filepath.Dir(dest)); err == nil {
		_ = dir.Sync()
		dir.Close()
	}
	return Stored{SHA: sha, MIME: mime, Size: size, Ext: ext}, nil
}

// Remove deletes an original and its renditions. Deletion is quarantine
// first (rename aside) so a crash can't leave half a material.
func (l *Library) Remove(sha string) error {
	if !validSHA(sha) {
		return os.ErrNotExist
	}
	quarantine := filepath.Join(l.Root, "tmp", "quarantine-"+sha)
	_ = os.RemoveAll(quarantine)
	if err := os.MkdirAll(filepath.Join(l.Root, "tmp"), 0o700); err != nil {
		return err
	}
	if err := os.Rename(l.objectPath(sha), quarantine); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.RemoveAll(filepath.Join(l.Root, "renditions", sha)); err != nil {
		return err
	}
	return os.RemoveAll(quarantine)
}

// Objects lists the originals on disk (for integrity checks and GC).
func (l *Library) Objects() ([]string, error) {
	var out []string
	root := filepath.Join(l.Root, "objects")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return filepath.SkipAll
		}
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		sha := strings.ReplaceAll(rel, string(filepath.Separator), "")
		if validSHA(sha) {
			out = append(out, sha)
		}
		return nil
	})
	return out, err
}

// CleanTemp removes leftovers of interrupted uploads.
func (l *Library) CleanTemp() {
	_ = os.RemoveAll(filepath.Join(l.Root, "tmp"))
}

func validSHA(sha string) bool {
	if len(sha) != 64 {
		return false
	}
	for _, r := range sha {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

// Sniff identifies an accepted type from the first bytes (and, for plain
// text, the name). It returns "" for anything else.
func Sniff(head []byte, name string) (mime, ext string) {
	has := func(off int, sig string) bool {
		return len(head) >= off+len(sig) && string(head[off:off+len(sig)]) == sig
	}
	switch {
	case has(0, "\xff\xd8\xff"):
		return "image/jpeg", "jpg"
	case has(0, "\x89PNG\r\n\x1a\n"):
		return "image/png", "png"
	case has(0, "GIF87a"), has(0, "GIF89a"):
		return "image/gif", "gif"
	case has(0, "\x00\x00\x01\x00") && strings.EqualFold(filepath.Ext(name), ".ico"):
		return "image/x-icon", "ico"
	case has(0, "RIFF") && has(8, "WEBP"):
		return "image/webp", "webp"
	case has(0, "RIFF") && has(8, "WAVE"):
		return "audio/wav", "wav"
	case has(0, "fLaC"):
		return "audio/flac", "flac"
	case has(0, "ID3"), len(head) > 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0:
		return "audio/mpeg", "mp3"
	case has(0, "%PDF-"):
		return "application/pdf", "pdf"
	case has(0, "PK\x03\x04"):
		if has(30, "mimetype") && bytes.Contains(head[:min(len(head), 100)], []byte("application/vnd.oasis.opendocument.text")) {
			return "application/vnd.oasis.opendocument.text", "odt"
		}
		return "application/zip", "zip"
	}
	if strings.EqualFold(filepath.Ext(name), ".txt") && utf8.Valid(trimPartialRune(head)) && !bytes.ContainsRune(head, 0) {
		return "text/plain; charset=utf-8", "txt"
	}
	return "", ""
}

func trimPartialRune(b []byte) []byte {
	for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return b
}

// ExtFor returns the file extension for an accepted MIME type.
func ExtFor(mime string) string {
	switch {
	case mime == "image/jpeg":
		return "jpg"
	case strings.HasPrefix(mime, "text/plain"):
		return "txt"
	case mime == "audio/mpeg":
		return "mp3"
	case mime == "application/vnd.oasis.opendocument.text":
		return "odt"
	}
	if i := strings.LastIndexByte(mime, '/'); i >= 0 {
		return mime[i+1:]
	}
	return "bin"
}

func describe(err error, what string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", what, err)
}
