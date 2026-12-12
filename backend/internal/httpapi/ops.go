package httpapi

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"neworigami/internal/backup"
	"neworigami/internal/store"
)

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.cfg.Version, "commit": s.cfg.Commit})
}

// readyz checks the database and writable storage; it fails while
// restoring or draining.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	fail := func(reason string) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "reason": reason})
	}
	switch {
	case s.draining.Load():
		fail("shutting down")
	case s.restore.Load():
		fail("restoring")
	case s.store.Ping() != nil:
		fail("database")
	default:
		probe, err := os.CreateTemp(s.cfg.DataDir, ".ready-*")
		if err != nil {
			fail("storage")
			return
		}
		probe.Close()
		os.Remove(probe.Name())
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "version": s.cfg.Version, "commit": s.cfg.Commit})
	}
}

func (s *Server) backupDir() string { return filepath.Join(s.cfg.DataDir, "backups") }

func (s *Server) createBackup(w http.ResponseWriter, r *http.Request) (any, error) {
	b, err := backup.Create(s.store, s.lib, s.backupDir(), 0)
	if err != nil {
		return nil, err
	}
	s.store.Audit("backup.create", b.Name, "", s.clientIP(r))
	return created{b}, nil
}

func (s *Server) listBackups(w http.ResponseWriter, r *http.Request) (any, error) {
	list, err := backup.List(s.backupDir())
	if err != nil {
		return nil, err
	}
	return map[string]any{"backups": list}, nil
}

// export streams a ZIP of the database and every original: everything
// needed to rebuild the archive (renditions are regenerated).
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	if !s.isOwner(r) {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	tmp, err := os.MkdirTemp(s.cfg.DataDir, ".export-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not prepare the export")
		return
	}
	defer os.RemoveAll(tmp)
	db := filepath.Join(tmp, "flowerpress.db")
	if err := s.store.DB().Backup(db); err != nil {
		writeError(w, http.StatusInternalServerError, "could not copy the database")
		return
	}
	name := fmt.Sprintf("flowerpress-%s.zip", s.store.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	add := func(name, path string, method uint16) error {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		info, _ := f.Stat()
		hdr := &zip.FileHeader{Name: name, Method: method, Modified: info.ModTime()}
		out, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, f)
		return err
	}
	if err := add("flowerpress.db", db, zip.Deflate); err != nil {
		s.log.Error("export", "error", err)
		return
	}
	objects, _ := s.lib.Objects()
	for _, sha := range objects {
		f, err := s.lib.Open(sha)
		if err != nil {
			continue
		}
		path := f.Name()
		f.Close()
		if err := add("objects/"+sha[:2]+"/"+sha[2:], path, zip.Store); err != nil {
			s.log.Error("export", "error", err)
			return
		}
	}
	_ = zw.Close()
	s.store.Audit("archive.export", name, "", s.clientIP(r))
}

// archiveHealth reports missing originals, stray objects, renditions that
// aren't ready and the database's own check.
func (s *Server) archiveHealth(w http.ResponseWriter, r *http.Request) (any, error) {
	materials, err := s.store.ListMaterials()
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	var missing, unrendered []string
	var bytes int64
	for _, m := range materials {
		known[m.SHA] = true
		bytes += m.Size
		if !s.lib.Has(m.SHA) {
			missing = append(missing, m.SHA)
		}
		for _, rd := range m.Renditions {
			if rd.Status == "failed" || rd.Status == "pending" {
				unrendered = append(unrendered, m.SHA)
				break
			}
		}
	}
	objects, err := s.lib.Objects()
	if err != nil {
		return nil, err
	}
	var stray []string
	for _, sha := range objects {
		if !known[sha] {
			stray = append(stray, sha)
		}
	}
	unused, err := s.store.UnusedMaterials()
	if err != nil {
		return nil, err
	}
	jobs, _ := s.store.PendingJobs()
	integrity := "ok"
	if err := s.store.IntegrityCheck(); err != nil {
		integrity = err.Error()
	}
	return map[string]any{
		"database": integrity, "schema": s.store.SchemaVersion(), "materials": len(materials), "bytes": bytes,
		"missing_originals": nonNil(missing), "stray_objects": nonNil(stray), "unused_materials": nonNil(unused),
		"unrendered": nonNil(unrendered), "pending_jobs": jobs,
		"tools": map[string]bool{"imagemagick": s.tools.ImageMagick != "", "ffmpeg": s.tools.FFmpeg != ""},
	}, nil
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// collectGarbage removes unused materials (and their files) and stray objects.
func (s *Server) collectGarbage(w http.ResponseWriter, r *http.Request) (any, error) {
	unused, err := s.store.UnusedMaterials()
	if err != nil {
		return nil, err
	}
	removed := 0
	for _, sha := range unused {
		if err := s.store.DeleteMaterial(sha); err != nil {
			continue
		}
		_ = s.lib.Remove(sha)
		removed++
	}
	objects, _ := s.lib.Objects()
	stray := 0
	for _, sha := range objects {
		if _, err := s.store.GetMaterial(sha); err == store.ErrNotFound {
			_ = s.lib.Remove(sha)
			stray++
		}
	}
	s.store.Audit("media.gc", "", fmt.Sprintf("%d unused, %d stray", removed, stray), s.clientIP(r))
	return map[string]int{"removed": removed, "stray_removed": stray}, nil
}

func (s *Server) auditLog(w http.ResponseWriter, r *http.Request) (any, error) {
	entries, err := s.store.AuditLog(500)
	if err != nil {
		return nil, err
	}
	return map[string]any{"entries": entries}, nil
}

// --- background work ---------------------------------------------------------

func (s *Server) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run does background work until ctx ends: renditions, due schedules, and
// periodic backups when interval > 0.
func (s *Server) Run(ctx context.Context, backupInterval time.Duration, backupRetention int) {
	s.lib.CleanTemp()
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	lastBackup := time.Now()
	for {
		s.drainJobs(ctx)
		if changed, err := s.store.ApplySchedules(); err != nil {
			s.log.Error("schedules", "error", err)
		} else if len(changed) > 0 {
			s.log.Info("schedules applied", "nodes", len(changed))
		}
		if backupInterval > 0 && time.Since(lastBackup) >= backupInterval {
			lastBackup = time.Now()
			if b, err := backup.Create(s.store, s.lib, s.backupDir(), backupRetention); err != nil {
				s.log.Error("automatic backup", "error", err)
			} else {
				s.log.Info("automatic backup", "name", b.Name)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.wake:
		}
	}
}

func (s *Server) drainJobs(ctx context.Context) {
	for ctx.Err() == nil {
		job, ok, err := s.store.NextJob(3)
		if err != nil || !ok {
			return
		}
		err = s.runJob(ctx, job)
		if err != nil {
			s.log.Warn("job failed", "kind", job.Kind, "subject", job.Subject, "attempt", job.Attempts+1, "error", err)
		}
		_ = s.store.FinishJob(job.ID, err)
	}
}

func (s *Server) runJob(ctx context.Context, job store.Job) error {
	if job.Kind != "render" {
		return fmt.Errorf("unknown job kind %q", job.Kind)
	}
	m, err := s.store.GetMaterial(job.Subject)
	if err == store.ErrNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	results, err := s.lib.Render(ctx, s.tools, m.SHA, m.MIME, m.Orientation, m.Frames)
	for _, res := range results {
		_ = s.store.PutRendition(m.SHA, store.Rendition{Name: res.Name, Status: res.Status, MIME: res.MIME, Ext: res.Ext,
			Width: res.Width, Height: res.Height, Size: res.Size, Error: res.Error})
	}
	if err != nil && job.Attempts+1 >= 3 {
		_ = s.store.PutRendition(m.SHA, store.Rendition{Name: "full", Status: "failed", Error: err.Error()})
	}
	return err
}

// RenderNow processes queued jobs synchronously (tests and the CLI).
func (s *Server) RenderNow(ctx context.Context) { s.drainJobs(ctx) }
