package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"neworigami/internal/archive"
	"neworigami/internal/auth"
	"neworigami/internal/backup"
	"neworigami/internal/store"
)

// scratchDir is on the data volume, so unpacked originals reach the library
// by hard link.
func (s *Server) scratchDir() (string, error) {
	dir := filepath.Join(s.cfg.DataDir, "tmp")
	return dir, os.MkdirAll(dir, 0o700)
}

// receiveZip streams the first file part of a multipart request to a
// scratch file, so an export of any size never sits in memory.
func (s *Server) receiveZip(r *http.Request) (path, name string, err error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return "", "", fail(http.StatusBadRequest, "send the export as a multipart file")
	}
	dir, err := s.scratchDir()
	if err != nil {
		return "", "", err
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return "", "", fail(http.StatusBadRequest, "no file was sent")
		}
		if err != nil {
			return "", "", fail(http.StatusBadRequest, "the upload was interrupted")
		}
		if part.FileName() == "" {
			part.Close()
			continue
		}
		f, err := os.CreateTemp(dir, "upload-export-*.zip")
		if err != nil {
			return "", "", err
		}
		_, err = io.Copy(f, part)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(f.Name())
			return "", "", fail(http.StatusBadRequest, "the upload was interrupted")
		}
		return f.Name(), filepath.Base(part.FileName()), nil
	}
}

// --- import at registration ----------------------------------------------------

func (s *Server) setupTokenOK(r *http.Request) bool {
	return s.cfg.SetupToken != "" && auth.EqualToken(strings.TrimSpace(r.Header.Get("X-Setup-Token")), s.cfg.SetupToken)
}

// startImport fills a new archive from an export ZIP. Instead of a username
// and password it takes the setup token (in X-Setup-Token); the owner and
// their password come from the export.
func (s *Server) startImport(w http.ResponseWriter, r *http.Request) (any, error) {
	if !s.allow("setup", s.clientIP(r), 5, 15*time.Minute) {
		return nil, fail(http.StatusTooManyRequests, "too many attempts; try again later")
	}
	if s.store.HasOwner() {
		return nil, fail(http.StatusConflict, "this archive already has an owner")
	}
	if !s.setupTokenOK(r) {
		return nil, fail(http.StatusForbidden, "the setup token is wrong")
	}
	path, name, err := s.receiveZip(r)
	if err != nil {
		return nil, err
	}
	scratch, err := s.scratchDir()
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	ip := s.clientIP(r)
	op, err := s.startOperation("import", name, ip, func(ctx context.Context, step func(string)) (any, bool, error) {
		rep, err := archive.Import(s.store, s.lib, path, name, scratch, step)
		if err == nil {
			s.nudge()
			s.store.Audit("archive.import", name, rep.Summary.Owner, ip)
		}
		return rep, false, err
	}, func() { os.Remove(path) })
	if err != nil {
		return nil, err
	}
	return accepted(op), nil
}

// importStatus reports the running or last import to whoever holds the
// setup token, while the archive is new or the import has just finished.
func (s *Server) importStatus(w http.ResponseWriter, r *http.Request) (any, error) {
	if !s.setupTokenOK(r) {
		return nil, fail(http.StatusForbidden, "the setup token is wrong")
	}
	s.ops.mu.Lock()
	defer s.ops.mu.Unlock()
	if c := s.ops.current; c != nil && c.Kind == "import" {
		return map[string]any{"operation": *c, "owner_exists": false}, nil
	}
	return map[string]any{"operation": s.ops.lastImport, "owner_exists": s.store.HasOwner()}, nil
}

// --- restore rehearsals ----------------------------------------------------------

// startRehearsal rehearses restoring a snapshot (by name; the newest when
// none is named) in an isolated directory.
func (s *Server) startRehearsal(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Backup string `json:"backup"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	list, err := backup.List(s.backupDir())
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fail(http.StatusUnprocessableEntity, "there are no snapshots to rehearse; make one first")
	}
	name := list[0].Name
	if in.Backup != "" {
		name = ""
		for _, b := range list {
			if b.Name == in.Backup {
				name = b.Name
			}
		}
		if name == "" {
			return nil, store.ErrNotFound
		}
	}
	scratch, err := s.scratchDir()
	if err != nil {
		return nil, err
	}
	op, err := s.startOperation("rehearsal", name, s.clientIP(r), func(ctx context.Context, step func(string)) (any, bool, error) {
		rep, _ := archive.RehearseSnapshot(filepath.Join(s.backupDir(), name), scratch, step)
		return rep, !rep.Restorable, nil
	}, nil)
	if err != nil {
		return nil, err
	}
	return accepted(op), nil
}

// startExportRehearsal rehearses importing an uploaded export ZIP: the
// off-host copy is the one that matters when the disk is lost.
func (s *Server) startExportRehearsal(w http.ResponseWriter, r *http.Request) (any, error) {
	path, name, err := s.receiveZip(r)
	if err != nil {
		return nil, err
	}
	scratch, err := s.scratchDir()
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	op, err := s.startOperation("rehearsal", name, s.clientIP(r), func(ctx context.Context, step func(string)) (any, bool, error) {
		rep, _ := archive.RehearseExport(path, name, scratch, step)
		return rep, !rep.Restorable, nil
	}, func() { os.Remove(path) })
	if err != nil {
		return nil, err
	}
	return accepted(op), nil
}
