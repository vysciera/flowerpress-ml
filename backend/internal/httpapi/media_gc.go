package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"neworigami/internal/store"
)

type mediaGCAsset struct {
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
}

type mediaGCFile struct {
	Path      string    `json:"path"`
	SizeBytes int64     `json:"size_bytes"`
	Modified  time.Time `json:"modified_at"`
}

type mediaGCReport struct {
	ScannedAt       time.Time      `json:"scanned_at"`
	UnusedAssets    []mediaGCAsset `json:"unused_assets"`
	UntrackedFiles  []mediaGCFile  `json:"untracked_files"`
	UnusedBytes     int64          `json:"unused_bytes"`
	UntrackedBytes  int64          `json:"untracked_bytes"`
	ProtectedRecent int            `json:"protected_recent_files"`
}

func normalizedTrackedPath(raw string) string {
	path, err := cleanUploadRelative(raw)
	if err != nil {
		return ""
	}
	return path
}

func (s *Server) trackedUploadPaths() map[string]struct{} {
	tracked := map[string]struct{}{}
	add := func(raw string) {
		if clean := normalizedTrackedPath(raw); clean != "" {
			tracked[clean] = struct{}{}
		}
	}
	content := s.store.ContentExport()
	add(content.OwnerAvatarPath)
	add(content.About.ImagePath)
	add(content.About.DraftImagePath)
	add("site/favicon.ico")
	for _, asset := range content.MediaAssets {
		add(asset.Path)
		add(asset.PosterPath)
		for _, derivative := range asset.Derivatives {
			add(derivative.Path)
		}
	}
	for _, project := range content.Projects {
		for _, path := range project.AllStoredPaths() {
			add(path)
		}
	}
	return tracked
}

func (s *Server) scanMediaGarbageLocked() (mediaGCReport, error) {
	report := mediaGCReport{ScannedAt: time.Now().UTC(), UnusedAssets: []mediaGCAsset{}, UntrackedFiles: []mediaGCFile{}}
	for _, public := range s.store.MediaAssets() {
		if public.UsageCount != 0 {
			continue
		}
		asset, err := s.store.MediaAssetByID(public.ID)
		if err != nil {
			continue
		}
		report.UnusedAssets = append(report.UnusedAssets, mediaGCAsset{ID: asset.ID, Path: asset.Path, SizeBytes: asset.SizeBytes})
		report.UnusedBytes += asset.SizeBytes
	}
	tracked := s.trackedUploadPaths()
	root := filepath.Join(s.config.DataDir, "uploads")
	// These directories contain generated/registered image content. Project
	// binary assets and audio have separate authorization/lifecycle semantics and
	// are intentionally excluded from automatic media garbage collection.
	folders := []string{"media", "media-replacements", "projects", "about", "derivatives"}
	cutoff := time.Now().Add(-5 * time.Minute)
	for _, folder := range folders {
		base := filepath.Join(root, folder)
		err := filepath.WalkDir(base, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				if errors.Is(walkErr, os.ErrNotExist) {
					return nil
				}
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			relative = filepath.ToSlash(relative)
			if _, ok := tracked[relative]; ok {
				return nil
			}
			// A just-created file may belong to a concurrent Project/About request
			// that has not reached its database registration yet. Never collect it.
			if info.ModTime().After(cutoff) {
				report.ProtectedRecent++
				return nil
			}
			report.UntrackedFiles = append(report.UntrackedFiles, mediaGCFile{Path: relative, SizeBytes: info.Size(), Modified: info.ModTime().UTC()})
			report.UntrackedBytes += info.Size()
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return report, err
		}
	}
	sort.Slice(report.UnusedAssets, func(i, j int) bool { return report.UnusedAssets[i].ID < report.UnusedAssets[j].ID })
	sort.Slice(report.UntrackedFiles, func(i, j int) bool { return report.UntrackedFiles[i].Path < report.UntrackedFiles[j].Path })
	return report, nil
}

func (s *Server) mediaGarbageStatus(w http.ResponseWriter, _ *http.Request, _ store.User) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	report, err := s.scanMediaGarbageLocked()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"media_gc": report})
}

func (s *Server) cleanMediaGarbage(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		UnusedAssets   bool `json:"unused_assets"`
		UntrackedFiles bool `json:"untracked_files"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !input.UnusedAssets && !input.UntrackedFiles {
		writeError(w, http.StatusUnprocessableEntity, "select at least one media cleanup category")
		return
	}
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	report, err := s.scanMediaGarbageLocked()
	if err != nil {
		s.internalError(w, err)
		return
	}
	paths := make([]string, 0)
	ids := make([]int64, 0)
	if input.UnusedAssets {
		for _, candidate := range report.UnusedAssets {
			asset, err := s.store.MediaAssetByID(candidate.ID)
			if err != nil {
				continue
			}
			ids = append(ids, asset.ID)
			paths = append(paths, storedPathsForMedia(asset)...)
		}
	}
	if input.UntrackedFiles {
		for _, candidate := range report.UntrackedFiles {
			paths = append(paths, candidate.Path)
		}
	}
	quarantine, err := s.quarantineUploadPaths(paths...)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if len(ids) > 0 {
		if _, err := s.store.DeleteMediaAssets(ids); err != nil {
			quarantine.rollback()
			s.internalError(w, fmt.Errorf("delete unused media records: %w", err))
			return
		}
	}
	if err := quarantine.commit(); err != nil {
		s.config.Logger.Warn("media garbage cleanup quarantine remains", "error", err)
	}
	s.audit(user, "cleanup", "media-garbage", "", map[string]any{"unused_assets": len(ids), "untracked_files": len(report.UntrackedFiles)})
	fresh, scanErr := s.scanMediaGarbageLocked()
	if scanErr != nil {
		s.internalError(w, scanErr)
		return
	}
	message := fmt.Sprintf("media cleanup complete: %d unused record(s), %d untracked file(s) removed", len(ids), func() int {
		if input.UntrackedFiles {
			return len(report.UntrackedFiles)
		}
		return 0
	}())
	writeJSON(w, http.StatusOK, map[string]any{"message": strings.TrimSpace(message), "media_gc": fresh})
}
