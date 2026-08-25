package store

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
)

// StorageReconcileReport describes destructive repairs performed when database
// records reference upload files that no longer exist. Missing originals are
// detached; missing generated files are cleared so they can be regenerated.
type StorageReconcileReport struct {
	MissingPaths         []string `json:"missing_paths,omitempty"`
	RemovedProjectImages int      `json:"removed_project_images"`
	RemovedProjectAssets int      `json:"removed_project_assets"`
	RemovedAssetVersions int      `json:"removed_asset_versions"`
	RemovedMediaAssets   int      `json:"removed_media_assets"`
	RemovedPhotographs   int      `json:"removed_photographs"`
	ClearedGenerated     int      `json:"cleared_generated"`
	ClearedAboutImages   int      `json:"cleared_about_images"`
	ClearedAvatars       int      `json:"cleared_avatars"`
}

func normalizeMissingPaths(paths []string) (map[string]struct{}, []string) {
	set := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		path := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(raw), "/"))
		if path == "" {
			continue
		}
		if _, exists := set[path]; exists {
			continue
		}
		set[path] = struct{}{}
		out = append(out, path)
	}
	return set, out
}

func pathMissing(path string, missing map[string]struct{}) bool {
	path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(path), "/"))
	if path == "" {
		return false
	}
	_, ok := missing[path]
	return ok
}

func reconcileImages(images []ProjectImage, missing map[string]struct{}, report *StorageReconcileReport) []ProjectImage {
	out := make([]ProjectImage, 0, len(images))
	for _, image := range images {
		if pathMissing(image.Path, missing) {
			report.RemovedProjectImages++
			continue
		}
		if pathMissing(image.PosterPath, missing) {
			image.PosterPath = ""
			report.ClearedGenerated++
		}
		derivatives := image.Derivatives[:0]
		for _, derivative := range image.Derivatives {
			if pathMissing(derivative.Path, missing) {
				report.ClearedGenerated++
				continue
			}
			derivatives = append(derivatives, derivative)
		}
		image.Derivatives = derivatives
		out = append(out, image)
	}
	return out
}

func reconcileAssets(assets []ProjectAsset, missing map[string]struct{}, report *StorageReconcileReport) []ProjectAsset {
	out := make([]ProjectAsset, 0, len(assets))
	for _, asset := range assets {
		asset.Normalize()
		if pathMissing(asset.Path, missing) {
			report.RemovedProjectAssets++
			continue
		}
		if pathMissing(asset.PlaybackPath, missing) {
			asset.PlaybackPath = ""
			asset.PlaybackMIME = ""
			report.ClearedGenerated++
		}
		if pathMissing(asset.WaveformPath, missing) {
			asset.WaveformPath = ""
			report.ClearedGenerated++
		}
		versions := asset.Versions[:0]
		for _, version := range asset.Versions {
			if pathMissing(version.Path, missing) {
				report.RemovedAssetVersions++
				continue
			}
			if pathMissing(version.PlaybackPath, missing) {
				version.PlaybackPath = ""
				version.PlaybackMIME = ""
				report.ClearedGenerated++
			}
			if pathMissing(version.WaveformPath, missing) {
				version.WaveformPath = ""
				report.ClearedGenerated++
			}
			versions = append(versions, version)
		}
		asset.Versions = versions
		out = append(out, asset)
	}
	return out
}

func reconcilePublicationStorage(publication *ProjectPublication, missing map[string]struct{}, report *StorageReconcileReport) {
	if publication == nil {
		return
	}
	publication.Images = reconcileImages(publication.Images, missing, report)
	publication.Assets = reconcileAssets(publication.Assets, missing, report)
	if pathMissing(publication.ThumbnailPath, missing) {
		publication.ThumbnailPath = ""
		publication.ThumbnailImageID = ""
	}
	if publication.ThumbnailPath == "" && len(publication.Images) > 0 {
		publication.ThumbnailPath = publication.Images[0].Path
		publication.ThumbnailImageID = publication.Images[0].ID
	}
	if publication.ThumbnailImageID != "" {
		valid := false
		for _, image := range publication.Images {
			if image.ID == publication.ThumbnailImageID {
				publication.ThumbnailPath = image.Path
				valid = true
				break
			}
		}
		if !valid {
			publication.ThumbnailImageID = ""
		}
	}
}

// ReconcileMissingStorage makes a restored or damaged archive internally
// usable when referenced upload paths are absent. It is intentionally a repair
// boundary: missing originals are removed from authored state, while missing
// derivatives/playback artifacts are cleared for later regeneration.
func (s *Store) ReconcileMissingStorage(paths []string) (StorageReconcileReport, error) {
	missing, normalized := normalizeMissingPaths(paths)
	report := StorageReconcileReport{MissingPaths: normalized}
	if len(missing) == 0 {
		return report, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	previous, err := json.Marshal(s.database)
	if err != nil {
		return report, errors.New("could not snapshot database before storage reconciliation")
	}
	rollback := func() {
		var restored database
		if json.Unmarshal(previous, &restored) == nil {
			s.database = restored
			_ = s.rebuildDatabaseLocked()
		}
	}

	for index := range s.database.Projects {
		project := &s.database.Projects[index]
		project.Images = reconcileImages(project.Images, missing, &report)
		project.Assets = reconcileAssets(project.Assets, missing, &report)
		if pathMissing(project.ThumbnailPath, missing) {
			project.ThumbnailPath = ""
			project.ThumbnailImageID = ""
		}
		reconcilePublicationStorage(project.PublishedVersion, missing, &report)
		project.normalize()
	}

	for index := range s.database.ProjectRevisions {
		revision := &s.database.ProjectRevisions[index]
		revision.Snapshot.Images = reconcileImages(revision.Snapshot.Images, missing, &report)
		revision.Snapshot.Assets = reconcileAssets(revision.Snapshot.Assets, missing, &report)
		if pathMissing(revision.Snapshot.ThumbnailPath, missing) {
			revision.Snapshot.ThumbnailPath = ""
			revision.Snapshot.ThumbnailImageID = ""
		}
		reconcilePublicationStorage(revision.Snapshot.PublishedVersion, missing, &report)
		revision.Snapshot.normalize()
	}

	if pathMissing(s.database.About.ImagePath, missing) {
		s.database.About.ImagePath = ""
		s.database.About.ImageMetadata = AboutImageMetadata{}
		report.ClearedAboutImages++
	}
	if pathMissing(s.database.About.DraftImagePath, missing) {
		s.database.About.DraftImagePath = ""
		s.database.About.DraftImageMetadata = AboutImageMetadata{}
		report.ClearedAboutImages++
	}
	for index := range s.database.AboutRevisions {
		revision := &s.database.AboutRevisions[index]
		if pathMissing(revision.Snapshot.ImagePath, missing) {
			revision.Snapshot.ImagePath = ""
			revision.Snapshot.ImageMetadata = AboutImageMetadata{}
			report.ClearedAboutImages++
		}
		if pathMissing(revision.Snapshot.DraftImagePath, missing) {
			revision.Snapshot.DraftImagePath = ""
			revision.Snapshot.DraftImageMetadata = AboutImageMetadata{}
			report.ClearedAboutImages++
		}
	}
	for index := range s.database.Users {
		if pathMissing(s.database.Users[index].AvatarPath, missing) {
			s.database.Users[index].AvatarPath = ""
			report.ClearedAvatars++
		}
	}

	removedMediaIDs := map[int64]struct{}{}
	media := s.database.MediaAssets[:0]
	for _, asset := range s.database.MediaAssets {
		if pathMissing(asset.Path, missing) {
			removedMediaIDs[asset.ID] = struct{}{}
			report.RemovedMediaAssets++
			continue
		}
		if pathMissing(asset.PosterPath, missing) {
			asset.PosterPath = ""
			report.ClearedGenerated++
		}
		derivatives := asset.Derivatives[:0]
		for _, derivative := range asset.Derivatives {
			if pathMissing(derivative.Path, missing) {
				report.ClearedGenerated++
				continue
			}
			derivatives = append(derivatives, derivative)
		}
		asset.Derivatives = derivatives
		media = append(media, asset)
	}
	s.database.MediaAssets = media

	removedResourceIDs := map[string]struct{}{}
	photographs := s.database.Photographs[:0]
	for _, photograph := range s.database.Photographs {
		if _, removed := removedMediaIDs[photograph.MediaID]; removed {
			removedResourceIDs[photograph.ResourceID] = struct{}{}
			report.RemovedPhotographs++
			continue
		}
		photographs = append(photographs, photograph)
	}
	s.database.Photographs = photographs
	for resourceID := range removedResourceIDs {
		s.cleanupResourceLocked(resourceID)
	}
	if len(removedResourceIDs) > 0 {
		filterMemberships := func(items []ResourceMembership) []ResourceMembership {
			out := items[:0]
			for _, membership := range items {
				if _, removed := removedResourceIDs[membership.MemberResourceID]; removed {
					continue
				}
				out = append(out, membership)
			}
			return out
		}
		for index := range s.database.Projects {
			publication := s.database.Projects[index].PublishedVersion
			if publication != nil {
				publication.ContentMemberships = filterMemberships(publication.ContentMemberships)
			}
		}
		for index := range s.database.ProjectRevisions {
			revision := &s.database.ProjectRevisions[index]
			revision.ContentMemberships = filterMemberships(revision.ContentMemberships)
			if revision.Snapshot.PublishedVersion != nil {
				revision.Snapshot.PublishedVersion.ContentMemberships = filterMemberships(revision.Snapshot.PublishedVersion.ContentMemberships)
			}
		}
	}

	if s.ensureMediaAssetsLocked() {
		// ensureMediaAssetsLocked may reconstruct metadata rows for valid project
		// images that were never represented in MediaAssets.
	}
	if s.ensureOntologyLocked() {
		// Rebuild canonical identities after destructive pruning.
	}
	if err := validateCanonicalDatabase(s.database); err != nil {
		rollback()
		return report, err
	}
	if err := s.rebuildDatabaseLocked(); err != nil {
		rollback()
		return report, err
	}
	return report, nil
}
