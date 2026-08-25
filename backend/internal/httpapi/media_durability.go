package httpapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"neworigami/internal/store"
)

type quarantinedUpload struct {
	original   string
	quarantine string
}

type uploadQuarantine struct {
	root  string
	moves []quarantinedUpload
}

func cleanUploadRelative(relative string) (string, error) {
	relative = filepath.ToSlash(strings.TrimSpace(relative))
	relative = strings.TrimPrefix(relative, "/")
	if relative == "" {
		return "", nil
	}
	clean := filepath.Clean(filepath.FromSlash(relative))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("invalid upload path")
	}
	return filepath.ToSlash(clean), nil
}

func (s *Server) newUploadQuarantine() (*uploadQuarantine, error) {
	root := filepath.Join(s.config.DataDir, "quarantine")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create media quarantine: %w", err)
	}
	path, err := os.MkdirTemp(root, "media-*")
	if err != nil {
		return nil, fmt.Errorf("create media quarantine: %w", err)
	}
	return &uploadQuarantine{root: path}, nil
}

func (s *Server) quarantineUploadPaths(paths ...string) (*uploadQuarantine, error) {
	q, err := s.newUploadQuarantine()
	if err != nil {
		return nil, err
	}
	seen := map[string]struct{}{}
	for _, raw := range paths {
		relative, err := cleanUploadRelative(raw)
		if err != nil {
			q.rollback()
			return nil, err
		}
		if relative == "" {
			continue
		}
		if _, ok := seen[relative]; ok {
			continue
		}
		seen[relative] = struct{}{}
		original := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
		info, statErr := os.Stat(original)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			q.rollback()
			return nil, fmt.Errorf("inspect media file %s: %w", relative, statErr)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		target := filepath.Join(q.root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			q.rollback()
			return nil, err
		}
		if err := os.Rename(original, target); err != nil {
			q.rollback()
			return nil, fmt.Errorf("quarantine media file %s: %w", relative, err)
		}
		q.moves = append(q.moves, quarantinedUpload{original: original, quarantine: target})
	}
	return q, nil
}

func (q *uploadQuarantine) rollback() {
	if q == nil {
		return
	}
	for index := len(q.moves) - 1; index >= 0; index-- {
		move := q.moves[index]
		_ = os.MkdirAll(filepath.Dir(move.original), 0o750)
		_ = os.Remove(move.original)
		_ = os.Rename(move.quarantine, move.original)
	}
	_ = os.RemoveAll(q.root)
}

func (q *uploadQuarantine) commit() error {
	if q == nil {
		return nil
	}
	if err := os.RemoveAll(q.root); err != nil {
		return fmt.Errorf("purge media quarantine: %w", err)
	}
	return nil
}

func storedPathsForMedia(asset store.MediaAsset) []string {
	paths := []string{asset.Path, asset.PosterPath}
	for _, derivative := range asset.Derivatives {
		paths = append(paths, derivative.Path)
	}
	return paths
}
