package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
)

// ProjectRevision stores a complete project snapshot before a saved change.
type ProjectRevision struct {
	ID                 int64                `json:"id"`
	ProjectID          int64                `json:"project_id"`
	Label              string               `json:"label"`
	Snapshot           Project              `json:"snapshot"`
	ContentsCaptured   bool                 `json:"contents_captured,omitempty"`
	ContentMemberships []ResourceMembership `json:"content_memberships,omitempty"`
	CreatedAt          time.Time            `json:"created_at"`
}

type AboutRevision struct {
	ID        int64     `json:"id"`
	Label     string    `json:"label"`
	Snapshot  AboutPage `json:"snapshot"`
	CreatedAt time.Time `json:"created_at"`
}

type MediaAsset struct {
	ID               int64             `json:"id"`
	Path             string            `json:"path"`
	OriginalName     string            `json:"original_name,omitempty"`
	Title            string            `json:"title,omitempty"`
	AltText          string            `json:"alt_text,omitempty"`
	Width            int               `json:"width,omitempty"`
	Height           int               `json:"height,omitempty"`
	SizeBytes        int64             `json:"size_bytes,omitempty"`
	ProcessingStatus string            `json:"processing_status,omitempty"`
	SHA256           string            `json:"sha256,omitempty"`
	ColorProfile     string            `json:"color_profile,omitempty"`
	Derivatives      []ImageDerivative `json:"derivatives,omitempty"`
	Animated         bool              `json:"animated,omitempty"`
	FrameCount       int               `json:"frame_count,omitempty"`
	DurationMS       int               `json:"duration_ms,omitempty"`
	PosterPath       string            `json:"poster_path,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type PublicMediaAsset struct {
	ID                   int64             `json:"id"`
	Path                 string            `json:"path"`
	URL                  string            `json:"url"`
	OriginalName         string            `json:"original_name,omitempty"`
	Title                string            `json:"title,omitempty"`
	AltText              string            `json:"alt_text,omitempty"`
	Width                int               `json:"width,omitempty"`
	Height               int               `json:"height,omitempty"`
	SizeBytes            int64             `json:"size_bytes,omitempty"`
	ProcessingStatus     string            `json:"processing_status"`
	SHA256               string            `json:"sha256,omitempty"`
	ColorProfile         string            `json:"color_profile,omitempty"`
	Sources              []ImageDerivative `json:"sources,omitempty"`
	SrcSet               string            `json:"srcset,omitempty"`
	UsageCount           int               `json:"usage_count"`
	ProjectIDs           []int64           `json:"project_ids,omitempty"`
	PhotographID         int64             `json:"photograph_id,omitempty"`
	PhotographResourceID string            `json:"photograph_resource_id,omitempty"`
	Animated             bool              `json:"animated,omitempty"`
	FrameCount           int               `json:"frame_count,omitempty"`
	DurationMS           int               `json:"duration_ms,omitempty"`
	PosterURL            string            `json:"poster_url,omitempty"`
	CreatedAt            time.Time         `json:"created_at"`
	UpdatedAt            time.Time         `json:"updated_at"`
}

type ContentExport struct {
	Version               int                      `json:"version"`
	OwnerAvatarPath       string                   `json:"owner_avatar_path,omitempty"`
	ExportedAt            time.Time                `json:"exported_at"`
	Integrity             ArchiveIntegrity         `json:"integrity,omitempty"`
	Projects              []Project                `json:"projects"`
	About                 AboutPage                `json:"about"`
	MediaAssets           []MediaAsset             `json:"media_assets"`
	Exhibitions           []Exhibition             `json:"exhibitions,omitempty"`
	Photographs           []Photograph             `json:"photographs,omitempty"`
	Collections           []Collection             `json:"collections,omitempty"`
	Resources             []Resource               `json:"resources,omitempty"`
	ResourceRelationships []ResourceRelationship   `json:"resource_relationships,omitempty"`
	ResourceMemberships   []ResourceMembership     `json:"resource_memberships,omitempty"`
	AuditLog              []AuditEntry             `json:"audit_log,omitempty"`
	SiteSettings          SiteSettings             `json:"site_settings,omitempty"`
	HouseNodeSettings     []HouseNodeSetting       `json:"house_node_settings,omitempty"`
	HouseEdgeSettings     []HouseEdgeSetting       `json:"house_edge_settings,omitempty"`
	HouseOrbitGlobals     HouseOrbitGlobalSettings `json:"house_orbit_globals,omitempty"`
	HouseOrbitSettings    []HouseOrbitSetting      `json:"house_orbit_settings,omitempty"`
	LastFMSettings        LastFMSettings           `json:"lastfm_settings,omitempty"`
	ListeningPublished    *ListeningPublication    `json:"listening_published,omitempty"`
	ListeningVisible      bool                     `json:"listening_visible,omitempty"`
	ListeningHistory      []ListeningPublication   `json:"listening_history,omitempty"`
	TransmissionMode      string                   `json:"transmission_mode,omitempty"`
	WeeklyShowcase        []ListeningTrack         `json:"weekly_showcase,omitempty"`
	WeeklyShowcaseFrom    time.Time                `json:"weekly_showcase_from,omitempty"`
	WeeklyShowcaseTo      time.Time                `json:"weekly_showcase_to,omitempty"`
	WeeklyShowcaseSavedAt time.Time                `json:"weekly_showcase_saved_at,omitempty"`
	TransmissionMOTDs     []TransmissionMOTD       `json:"transmission_motds,omitempty"`
	ScrollLaboratory      ScrollLaboratorySettings `json:"scroll_laboratory,omitempty"`
	RevisionRetentionDays int                      `json:"revision_retention_days,omitempty"`
	ProjectIndexLayout    string                   `json:"project_index_layout,omitempty"`
	ContactSheetPresets   []ContactSheetPreset     `json:"contact_sheet_presets,omitempty"`
}

type Diagnostics struct {
	MissingThumbnails int `json:"missing_thumbnails"`
	MissingAltText    int `json:"missing_alt_text"`
	UnusedMedia       int `json:"unused_media"`
	ProcessingMedia   int `json:"processing_media"`
	ScheduledProjects int `json:"scheduled_projects"`
	UnlistedProjects  int `json:"unlisted_projects"`
	ArchivedProjects  int `json:"archived_projects"`
	SlugConflicts     int `json:"slug_conflicts"`
}

func (p Project) IsListed(now time.Time) bool {
	if p.WorkingCopy && p.PublishedVersion != nil {
		return true
	}
	return CanDiscoverPublication(p.Publication, now, AccessContext{})
}

func (p Project) IsPubliclyReadable(now time.Time) bool {
	if p.WorkingCopy && p.PublishedVersion != nil {
		return true
	}
	return CanViewPublication(p.Publication, now, AccessContext{})
}

const maxRevisionsPerResource = 50
const maxRevisionRetentionDays = 3650

// RevisionRetentionDays returns the maximum age of saved revisions. A value of
// zero disables age-based expiry; the per-resource snapshot cap still applies.
func (s *Store) RevisionRetentionDays() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.database.RevisionRetentionDays
}

// SaveRevisionRetentionDays updates revision retention and immediately removes
// snapshots that are already older than the selected window.
func (s *Store) SaveRevisionRetentionDays(days int) (int, error) {
	if days < 0 || days > maxRevisionRetentionDays {
		return 0, errors.New("revision retention must be between 0 and 3650 days")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.RevisionRetentionDays = days
	s.pruneExpiredRevisionsLocked(time.Now().UTC())
	if err := s.persistRevisionStateLocked(); err != nil {
		return 0, err
	}
	return days, nil
}

func (s *Store) pruneExpiredRevisionsLocked(now time.Time) bool {
	days := s.database.RevisionRetentionDays
	if days <= 0 {
		return false
	}
	cutoff := now.Add(-time.Duration(days) * 24 * time.Hour)
	changed := false
	projects := s.database.ProjectRevisions[:0]
	for _, revision := range s.database.ProjectRevisions {
		if revision.CreatedAt.IsZero() || !revision.CreatedAt.Before(cutoff) {
			projects = append(projects, revision)
		} else {
			changed = true
		}
	}
	s.database.ProjectRevisions = projects
	about := s.database.AboutRevisions[:0]
	for _, revision := range s.database.AboutRevisions {
		if revision.CreatedAt.IsZero() || !revision.CreatedAt.Before(cutoff) {
			about = append(about, revision)
		} else {
			changed = true
		}
	}
	s.database.AboutRevisions = about
	return changed
}

func (s *Store) appendProjectRevisionLocked(project Project, label string) {
	project.normalize()
	revision := ProjectRevision{
		ID: s.database.NextRevisionID, ProjectID: project.ID, Label: strings.TrimSpace(label),
		Snapshot: project, ContentsCaptured: true, ContentMemberships: s.projectContentMembershipsLocked(project.ResourceID), CreatedAt: time.Now().UTC(),
	}
	if revision.Label == "" {
		revision.Label = "saved"
	}
	s.database.NextRevisionID++
	s.database.ProjectRevisions = append(s.database.ProjectRevisions, revision)
	s.pruneExpiredRevisionsLocked(revision.CreatedAt)

	// Keep the most recent snapshots per project even when age-based expiry is disabled.
	indices := make([]int, 0, 64)
	for index, item := range s.database.ProjectRevisions {
		if item.ProjectID == project.ID {
			indices = append(indices, index)
		}
	}
	if len(indices) <= maxRevisionsPerResource {
		return
	}
	remove := map[int]struct{}{}
	for _, index := range indices[:len(indices)-maxRevisionsPerResource] {
		remove[index] = struct{}{}
	}
	filtered := s.database.ProjectRevisions[:0]
	for index, item := range s.database.ProjectRevisions {
		if _, drop := remove[index]; !drop {
			filtered = append(filtered, item)
		}
	}
	s.database.ProjectRevisions = filtered
}

func (s *Store) ProjectRevisions(projectID int64) []ProjectRevision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ProjectRevision, 0)
	for _, revision := range s.database.ProjectRevisions {
		if revision.ProjectID == projectID {
			out = append(out, revision)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) RestoreProjectRevision(projectID, revisionID int64) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	projectIndex := -1
	for index := range s.database.Projects {
		if s.database.Projects[index].ID == projectID {
			projectIndex = index
			break
		}
	}
	if projectIndex < 0 {
		return Project{}, ErrNotFound
	}
	var snapshot Project
	var contentMemberships []ResourceMembership
	contentsCaptured := false
	found := false
	for _, revision := range s.database.ProjectRevisions {
		if revision.ID == revisionID && revision.ProjectID == projectID {
			snapshot = revision.Snapshot
			contentsCaptured = revision.ContentsCaptured
			for _, item := range revision.ContentMemberships {
				contentMemberships = append(contentMemberships, cloneMembership(item))
			}
			found = true
			break
		}
	}
	if !found {
		return Project{}, ErrNotFound
	}
	current := s.database.Projects[projectIndex]
	s.appendProjectRevisionLocked(current, "before restore")
	snapshot.ID = current.ID
	snapshot.ResourceID = current.ResourceID
	snapshot.CreatedAt = current.CreatedAt
	snapshot.UpdatedAt = time.Now().UTC()
	snapshot.normalize()
	s.database.Projects[projectIndex] = snapshot
	s.ensureProjectResourceLocked(&s.database.Projects[projectIndex])
	s.syncProjectRelationshipsLocked(s.database.Projects[projectIndex])
	if contentsCaptured {
		prepared := make([]ResourceMembership, 0, len(contentMemberships))
		for index, item := range contentMemberships {
			item.ContainerResourceID = snapshot.ResourceID
			item.MemberResourceID = strings.TrimSpace(item.MemberResourceID)
			item.Role = MembershipProjectContent
			item.Position = index + 1
			item.ManagedBy = ManagedByProjectContents
			if item.MemberResourceID != "" && item.MemberResourceID != snapshot.ResourceID && s.resourceExistsLocked(item.MemberResourceID) {
				prepared = append(prepared, item)
			}
		}
		s.syncManagedMembershipsLocked(ManagedByProjectContents, snapshot.ResourceID, prepared)
		if snapshot.Publication.Lifecycle == LifecyclePublished && !snapshot.WorkingCopy && snapshot.PublishedVersion != nil {
			snapshot.PublishedVersion.ContentMemberships = s.projectContentMembershipsLocked(snapshot.ResourceID)
			s.database.Projects[projectIndex] = snapshot
		}
	}
	if err := s.persistProjectLocked(projectID, true); err != nil {
		return Project{}, err
	}
	return snapshot, nil
}

func (s *Store) appendAboutRevisionLocked(about AboutPage, label string) {
	if about.UpdatedAt.IsZero() && about.Text == "" && about.DraftText == "" {
		return
	}
	revision := AboutRevision{ID: s.database.NextAboutRevisionID, Label: strings.TrimSpace(label), Snapshot: about, CreatedAt: time.Now().UTC()}
	if revision.Label == "" {
		revision.Label = "saved"
	}
	s.database.NextAboutRevisionID++
	s.database.AboutRevisions = append(s.database.AboutRevisions, revision)
	s.pruneExpiredRevisionsLocked(revision.CreatedAt)
	if len(s.database.AboutRevisions) > maxRevisionsPerResource {
		s.database.AboutRevisions = append([]AboutRevision(nil), s.database.AboutRevisions[len(s.database.AboutRevisions)-maxRevisionsPerResource:]...)
	}
}

func (s *Store) AboutRevisions() []AboutRevision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]AboutRevision(nil), s.database.AboutRevisions...)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) RestoreAboutRevision(revisionID int64) (AboutPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var snapshot AboutPage
	found := false
	for _, revision := range s.database.AboutRevisions {
		if revision.ID == revisionID {
			snapshot = revision.Snapshot
			found = true
			break
		}
	}
	if !found {
		return AboutPage{}, ErrNotFound
	}
	s.appendAboutRevisionLocked(s.database.About, "before restore")
	snapshot.UpdatedAt = time.Now().UTC()
	s.database.About = snapshot
	if err := s.persistAboutLocked(); err != nil {
		return AboutPage{}, err
	}
	return snapshot, nil
}

func (s *Store) mediaUsageLocked(path string) (int, []int64) {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	count := 0
	projects := make([]int64, 0)
	seenProjects := map[int64]struct{}{}
	mediaID := int64(0)
	for _, asset := range s.database.MediaAssets {
		if asset.Path == path {
			mediaID = asset.ID
			break
		}
	}
	for _, project := range s.database.Projects {
		used := false
		for _, image := range project.Images {
			matches := mediaID > 0 && image.MediaID == mediaID
			if !matches && image.MediaID == 0 {
				matches = strings.TrimPrefix(strings.TrimSpace(image.Path), "/") == path
			}
			if matches {
				count++
				used = true
			}
		}
		// Thumbnails and protected ProjectAssets are not placements yet, so they
		// remain path-backed until their own canonical relationship step.
		if project.ThumbnailPath == path {
			foundAsImage := false
			for _, image := range project.Images {
				if image.ID == project.ThumbnailImageID || (project.ThumbnailImageID == "" && image.Path == path) {
					foundAsImage = true
					break
				}
			}
			if !foundAsImage {
				count++
				used = true
			}
		}
		for _, asset := range project.Assets {
			if asset.Path == path {
				count++
				used = true
			}
		}
		if project.PublishedVersion != nil {
			for _, image := range project.PublishedVersion.Images {
				matches := mediaID > 0 && image.MediaID == mediaID
				if !matches && image.MediaID == 0 {
					matches = strings.TrimPrefix(strings.TrimSpace(image.Path), "/") == path
				}
				if matches {
					count++
					used = true
				}
			}
		}
		if used {
			if _, ok := seenProjects[project.ID]; !ok {
				seenProjects[project.ID] = struct{}{}
				projects = append(projects, project.ID)
			}
		}
	}
	if s.database.About.ImagePath == path || s.database.About.DraftImagePath == path {
		count++
	}
	if mediaID > 0 {
		for _, photograph := range s.database.Photographs {
			if photograph.MediaID == mediaID {
				count++
			}
		}
	}
	return count, projects
}

func (s *Store) ensureMediaAssetsLocked() bool {
	changed := false
	knownByPath := make(map[string]int, len(s.database.MediaAssets))
	knownByID := make(map[int64]int, len(s.database.MediaAssets))
	for index := range s.database.MediaAssets {
		asset := &s.database.MediaAssets[index]
		asset.Path = strings.TrimPrefix(strings.TrimSpace(asset.Path), "/")
		if asset.ProcessingStatus == "" {
			asset.ProcessingStatus = "ready"
			changed = true
		}
		knownByPath[asset.Path] = index
		knownByID[asset.ID] = index
	}
	ensure := func(path string, image *ProjectImage) {
		path = strings.TrimPrefix(strings.TrimSpace(path), "/")
		if image != nil && image.MediaID > 0 {
			if index, ok := knownByID[image.MediaID]; ok {
				asset := s.database.MediaAssets[index]
				before := *image
				applyMediaAssetToProjectImage(image, asset)
				if !reflect.DeepEqual(before, *image) {
					changed = true
				}
				return
			}
			// A stale MediaID can be repaired only by the historical path bridge.
			image.MediaID = 0
			changed = true
		}
		if path == "" {
			return
		}
		if index, ok := knownByPath[path]; ok {
			if image != nil {
				asset := s.database.MediaAssets[index]
				before := *image
				applyMediaAssetToProjectImage(image, asset)
				if !reflect.DeepEqual(before, *image) {
					changed = true
				}
			}
			return
		}
		now := time.Now().UTC()
		asset := MediaAsset{ID: s.database.NextMediaID, Path: path, ProcessingStatus: "ready", CreatedAt: now, UpdatedAt: now}
		if image != nil {
			asset.Title = image.Title
			asset.AltText = image.AltText
			asset.Width = image.Width
			asset.Height = image.Height
			asset.SizeBytes = image.SizeBytes
			asset.ProcessingStatus = image.ProcessingStatus
			asset.SHA256 = image.SHA256
			asset.ColorProfile = image.ColorProfile
			asset.Derivatives = append([]ImageDerivative(nil), image.Derivatives...)
			asset.Animated = image.Animated
			asset.FrameCount = image.FrameCount
			asset.DurationMS = image.DurationMS
			asset.PosterPath = image.PosterPath
			if asset.ProcessingStatus == "" {
				asset.ProcessingStatus = "ready"
			}
		}
		s.database.NextMediaID++
		s.database.MediaAssets = append(s.database.MediaAssets, asset)
		knownByPath[path] = len(s.database.MediaAssets) - 1
		knownByID[asset.ID] = len(s.database.MediaAssets) - 1
		if image != nil {
			applyMediaAssetToProjectImage(image, asset)
		}
		changed = true
	}
	for index := range s.database.Projects {
		project := &s.database.Projects[index]
		project.normalize()
		for imageIndex := range project.Images {
			ensure(project.Images[imageIndex].Path, &project.Images[imageIndex])
		}
		ensure(project.ThumbnailPath, nil)
	}
	ensure(s.database.About.ImagePath, nil)
	ensure(s.database.About.DraftImagePath, nil)
	return changed
}

func (s *Store) UpsertMediaAsset(asset MediaAsset) (MediaAsset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	asset.Path = strings.TrimPrefix(strings.TrimSpace(asset.Path), "/")
	if asset.Path == "" {
		return MediaAsset{}, errors.New("media path is required")
	}
	now := time.Now().UTC()
	for index := range s.database.MediaAssets {
		if s.database.MediaAssets[index].Path == asset.Path {
			current := s.database.MediaAssets[index]
			asset.ID = current.ID
			asset.CreatedAt = current.CreatedAt
			asset.UpdatedAt = now
			if asset.ProcessingStatus == "" {
				asset.ProcessingStatus = "ready"
			}
			s.database.MediaAssets[index] = asset
			if err := s.persistMediaAssetLocked(asset.ID); err != nil {
				return MediaAsset{}, err
			}
			return asset, nil
		}
	}
	asset.ID = s.database.NextMediaID
	s.database.NextMediaID++
	asset.CreatedAt = now
	asset.UpdatedAt = now
	if asset.ProcessingStatus == "" {
		asset.ProcessingStatus = "ready"
	}
	s.database.MediaAssets = append(s.database.MediaAssets, asset)
	if err := s.persistMediaAssetLocked(asset.ID); err != nil {
		return MediaAsset{}, err
	}
	return asset, nil
}

func (asset MediaAsset) Public() PublicMediaAsset {
	sources, srcset := publicDerivatives(asset.Derivatives)
	status := strings.TrimSpace(asset.ProcessingStatus)
	if status == "" {
		status = "ready"
	}
	return PublicMediaAsset{
		ID: asset.ID, Path: asset.Path, URL: publicUploadURL(asset.Path), OriginalName: asset.OriginalName,
		Title: asset.Title, AltText: asset.AltText, Width: asset.Width, Height: asset.Height, SizeBytes: asset.SizeBytes,
		ProcessingStatus: status, SHA256: asset.SHA256, ColorProfile: asset.ColorProfile,
		Sources: sources, SrcSet: srcset, Animated: asset.Animated, FrameCount: asset.FrameCount,
		DurationMS: asset.DurationMS, PosterURL: publicUploadURL(asset.PosterPath), CreatedAt: asset.CreatedAt, UpdatedAt: asset.UpdatedAt,
	}
}

func (s *Store) MediaAssets() []PublicMediaAsset {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ensureMediaAssetsLocked() {
		_ = s.persistAllMediaAssetsLocked()
	}
	out := make([]PublicMediaAsset, 0, len(s.database.MediaAssets))
	for _, asset := range s.database.MediaAssets {
		usage, projects := s.mediaUsageLocked(asset.Path)
		public := asset.Public()
		public.UsageCount = usage
		public.ProjectIDs = projects
		for _, photograph := range s.database.Photographs {
			if photograph.MediaID == asset.ID {
				public.PhotographID = photograph.ID
				public.PhotographResourceID = photograph.ResourceID
				break
			}
		}
		out = append(out, public)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) IsMediaPathUsed(path string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count, _ := s.mediaUsageLocked(strings.TrimPrefix(strings.TrimSpace(path), "/"))
	return count > 0
}

func (s *Store) DeleteMediaAsset(path string) (MediaAsset, error) {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, asset := range s.database.MediaAssets {
		if asset.Path != path {
			continue
		}
		deleted, err := s.deleteMediaAssetsLocked([]int64{asset.ID})
		if err != nil {
			return MediaAsset{}, err
		}
		if len(deleted) == 1 {
			return deleted[0], nil
		}
		break
	}
	return MediaAsset{}, ErrNotFound
}

// DeleteMediaAssets removes a set of unused MediaAssets in one SQLite
// transaction. Callers that also remove physical files can quarantine those
// files first, invoke this method, and restore the quarantine on failure.
func (s *Store) DeleteMediaAssets(ids []int64) ([]MediaAsset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deleteMediaAssetsLocked(ids)
}

func (s *Store) deleteMediaAssetsLocked(ids []int64) ([]MediaAsset, error) {
	ids = uniquePositiveIDs(ids)
	if len(ids) == 0 {
		return nil, nil
	}
	wanted := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	deleted := make([]MediaAsset, 0, len(ids))
	for _, asset := range s.database.MediaAssets {
		if _, ok := wanted[asset.ID]; !ok {
			continue
		}
		usage, _ := s.mediaUsageLocked(asset.Path)
		if usage > 0 {
			return nil, fmt.Errorf("media asset %d is still in use", asset.ID)
		}
		deleted = append(deleted, asset)
	}
	if len(deleted) != len(ids) {
		return nil, ErrNotFound
	}
	kept := s.database.MediaAssets[:0]
	for _, asset := range s.database.MediaAssets {
		if _, ok := wanted[asset.ID]; ok {
			continue
		}
		kept = append(kept, asset)
	}
	s.database.MediaAssets = kept
	if err := s.persistMediaAssetsLocked(ids); err != nil {
		return nil, err
	}
	return deleted, nil
}

func (s *Store) ContentExport() ContentExport {
	s.mu.RLock()
	defer s.mu.RUnlock()
	export := ContentExport{
		Version: ContentExportVersion, ExportedAt: time.Now().UTC(), Projects: append([]Project(nil), s.database.Projects...),
		About: s.database.About, MediaAssets: append([]MediaAsset(nil), s.database.MediaAssets...),
		Exhibitions: append([]Exhibition(nil), s.database.Exhibitions...), Photographs: append([]Photograph(nil), s.database.Photographs...), Collections: append([]Collection(nil), s.database.Collections...), Resources: append([]Resource(nil), s.database.Resources...), ResourceRelationships: append([]ResourceRelationship(nil), s.database.ResourceRelationships...), ResourceMemberships: append([]ResourceMembership(nil), s.database.ResourceMemberships...), AuditLog: append([]AuditEntry(nil), s.database.AuditLog...),
		SiteSettings:       s.database.SiteSettings,
		HouseNodeSettings:  append([]HouseNodeSetting(nil), s.database.HouseNodeSettings...),
		HouseEdgeSettings:  append([]HouseEdgeSetting(nil), s.database.HouseEdgeSettings...),
		HouseOrbitGlobals:  normalizeHouseOrbitGlobals(s.database.HouseOrbitGlobals),
		HouseOrbitSettings: append([]HouseOrbitSetting(nil), s.database.HouseOrbitSettings...),
		LastFMSettings:     s.database.LastFMSettings,
		ListeningVisible:   s.database.ListeningVisible, ListeningHistory: append([]ListeningPublication(nil), s.database.ListeningHistory...),
		TransmissionMode: s.database.TransmissionMode, WeeklyShowcase: append([]ListeningTrack(nil), s.database.WeeklyShowcase...), WeeklyShowcaseFrom: s.database.WeeklyShowcaseFrom, WeeklyShowcaseTo: s.database.WeeklyShowcaseTo, WeeklyShowcaseSavedAt: s.database.WeeklyShowcaseSavedAt, TransmissionMOTDs: append([]TransmissionMOTD(nil), s.database.TransmissionMOTDs...), ScrollLaboratory: s.database.ScrollLaboratory,
		RevisionRetentionDays: s.database.RevisionRetentionDays,
		ProjectIndexLayout:    normalizeProjectIndexLayout(s.database.SiteSettings.ProjectIndexLayout),
		ContactSheetPresets:   append([]ContactSheetPreset(nil), s.database.ContactSheetPresets...),
	}
	if s.database.ListeningPublished != nil {
		published := *s.database.ListeningPublished
		export.ListeningPublished = &published
	}
	if len(s.database.Users) > 0 {
		export.OwnerAvatarPath = s.database.Users[0].AvatarPath
	}
	if integrity, err := archiveIntegrity(exportOntologySnapshot(export)); err == nil {
		export.Integrity = integrity
	}
	return export
}

func (s *Store) RestoreContent(content ContentExport) error {
	if err := ValidateContentExport(content); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, err := json.Marshal(s.database)
	if err != nil {
		return errors.New("could not snapshot current database before restore")
	}
	rollbackMemory := func() {
		var restored database
		if json.Unmarshal(previous, &restored) == nil {
			s.database = restored
		}
	}

	s.database.Projects = append([]Project(nil), content.Projects...)
	s.database.About = content.About
	s.database.MediaAssets = append([]MediaAsset(nil), content.MediaAssets...)
	s.database.Exhibitions = append([]Exhibition(nil), content.Exhibitions...)
	s.database.Photographs = append([]Photograph(nil), content.Photographs...)
	s.database.Collections = append([]Collection(nil), content.Collections...)
	s.database.Resources = append([]Resource(nil), content.Resources...)
	s.database.ResourceRelationships = append([]ResourceRelationship(nil), content.ResourceRelationships...)
	s.database.ResourceMemberships = append([]ResourceMembership(nil), content.ResourceMemberships...)
	s.database.AuditLog = append([]AuditEntry(nil), content.AuditLog...)
	s.database.SiteSettings = content.SiteSettings
	s.database.LastFMSettings = content.LastFMSettings
	s.database.ListeningVisible = content.ListeningVisible
	s.database.ListeningHistory = append([]ListeningPublication(nil), content.ListeningHistory...)
	if content.ListeningPublished != nil {
		published := *content.ListeningPublished
		s.database.ListeningPublished = &published
	} else {
		s.database.ListeningPublished = nil
	}
	s.database.TransmissionMode = content.TransmissionMode
	s.database.WeeklyShowcase = append([]ListeningTrack(nil), content.WeeklyShowcase...)
	s.database.WeeklyShowcaseFrom = content.WeeklyShowcaseFrom
	s.database.WeeklyShowcaseTo = content.WeeklyShowcaseTo
	s.database.WeeklyShowcaseSavedAt = content.WeeklyShowcaseSavedAt
	s.database.TransmissionMOTDs = append([]TransmissionMOTD(nil), content.TransmissionMOTDs...)
	s.database.ScrollLaboratory = content.ScrollLaboratory
	s.database.HouseNodeSettings = append([]HouseNodeSetting(nil), content.HouseNodeSettings...)
	s.database.HouseEdgeSettings = append([]HouseEdgeSetting(nil), content.HouseEdgeSettings...)
	s.database.HouseOrbitGlobals = content.HouseOrbitGlobals
	s.database.HouseOrbitSettings = append([]HouseOrbitSetting(nil), content.HouseOrbitSettings...)
	s.database.RevisionRetentionDays = content.RevisionRetentionDays
	s.database.ContactSheetPresets = append([]ContactSheetPreset(nil), content.ContactSheetPresets...)
	s.database.SiteSettings.ProjectIndexLayout = content.ProjectIndexLayout
	if len(s.database.Users) > 0 {
		// Content archives replace public owner presentation state. An empty
		// avatar path is meaningful: without this assignment a restore onto a
		// site that previously had an avatar could retain a database reference
		// to a file that the exact upload-tree restore intentionally removed.
		s.database.Users[0].AvatarPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(content.OwnerAvatarPath), "/"))
	}

	// Security capabilities and local edit history are deliberately not restored
	// from a content archive.
	s.database.ReviewLinks = nil
	s.database.ExhibitionReviewLinks = nil
	s.database.ProjectRevisions = nil
	s.database.AboutRevisions = nil
	resetDatabaseCounters(&s.database)
	// Content archives remain backwards-compatible at the JSON boundary: older
	// canonical exports may not carry ProjectImage.MediaID yet. Resolve the
	// relationship from the archived MediaAsset path once before v8 validation.
	s.ensureMediaAssetsLocked()
	if err := bindProjectImageMediaIDs(&s.database); err != nil {
		rollbackMemory()
		return errors.New("restored content failed media placement binding: " + err.Error())
	}
	if err := validateCanonicalDatabase(s.database); err != nil {
		rollbackMemory()
		return errors.New("restored content failed canonical validation: " + err.Error())
	}
	if err := s.rebuildDatabaseLocked(); err != nil {
		rollbackMemory()
		return err
	}
	if err := s.sqlite.quickCheck(); err != nil {
		rollbackMemory()
		_ = s.rebuildDatabaseLocked()
		return errors.New("restored content failed sqlite verification: " + err.Error())
	}
	if violations, err := s.sqlite.foreignKeyViolations(); err != nil || len(violations) > 0 {
		rollbackMemory()
		_ = s.rebuildDatabaseLocked()
		if err != nil {
			return errors.New("restored content failed foreign-key verification: " + err.Error())
		}
		return errors.New("restored content failed foreign-key verification")
	}
	return nil
}

func (s *Store) Diagnostics() Diagnostics {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ensureMediaAssetsLocked() {
		_ = s.persistAllMediaAssetsLocked()
	}
	var result Diagnostics
	now := time.Now().UTC()
	routes := map[string]int64{}
	for _, project := range s.database.Projects {
		project.normalize()
		if project.ThumbnailPath == "" {
			result.MissingThumbnails++
		}
		for _, image := range project.Images {
			if strings.TrimSpace(image.AltText) == "" {
				result.MissingAltText++
			}
		}
		switch PublicationBucket(project.Publication, now) {
		case "scheduled":
			result.ScheduledProjects++
		case "unlisted":
			result.UnlistedProjects++
		case "archived":
			result.ArchivedProjects++
		}
		for _, route := range []string{project.ResourceName, project.Slug} {
			if route == "" {
				continue
			}
			if owner, exists := routes[route]; exists && owner != project.ID {
				result.SlugConflicts++
			}
			routes[route] = project.ID
		}
	}
	for _, asset := range s.database.MediaAssets {
		usage, _ := s.mediaUsageLocked(asset.Path)
		if usage == 0 {
			result.UnusedMedia++
		}
		if asset.ProcessingStatus != "" && asset.ProcessingStatus != "ready" {
			result.ProcessingMedia++
		}
	}
	return result
}

func (s *Store) MediaAssetByPath(path string) (MediaAsset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	rows, err := s.sqlite.queryTextRows(`SELECT id FROM media_assets WHERE path = ? LIMIT 1`, path)
	if err != nil {
		return MediaAsset{}, err
	}
	if len(rows) != 1 || len(rows[0]) == 0 {
		return MediaAsset{}, ErrNotFound
	}
	id := sqliteInt64(rows[0][0])
	for _, asset := range s.database.MediaAssets {
		if asset.ID == id {
			return asset, nil
		}
	}
	return MediaAsset{}, ErrNotFound
}

func (s *Store) MediaAssetByID(id int64) (MediaAsset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, asset := range s.database.MediaAssets {
		if asset.ID == id {
			return asset, nil
		}
	}
	return MediaAsset{}, ErrNotFound
}

func (s *Store) ReplaceMediaAssetFile(id int64, originalName string, width, height int, sizeBytes int64, processingStatus, sha256, colorProfile string, derivatives []ImageDerivative, animated bool, frameCount, durationMS int, posterPath string) (MediaAsset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.MediaAssets {
		asset := &s.database.MediaAssets[index]
		if asset.ID != id {
			continue
		}
		asset.OriginalName = strings.TrimSpace(originalName)
		asset.Width = width
		asset.Height = height
		asset.SizeBytes = sizeBytes
		asset.ProcessingStatus = strings.TrimSpace(processingStatus)
		asset.SHA256 = strings.TrimSpace(sha256)
		asset.ColorProfile = strings.TrimSpace(colorProfile)
		asset.Derivatives = append([]ImageDerivative(nil), derivatives...)
		asset.Animated = animated
		asset.FrameCount = frameCount
		asset.DurationMS = durationMS
		asset.PosterPath = strings.TrimPrefix(strings.TrimSpace(posterPath), "/")
		if asset.ProcessingStatus == "" {
			asset.ProcessingStatus = "ready"
		}
		asset.UpdatedAt = time.Now().UTC()
		for projectIndex := range s.database.Projects {
			project := &s.database.Projects[projectIndex]
			for imageIndex := range project.Images {
				image := &project.Images[imageIndex]
				if image.MediaID != asset.ID && !(image.MediaID == 0 && image.Path == asset.Path) {
					continue
				}
				image.MediaID = asset.ID
				image.Path = asset.Path
				image.Width = width
				image.Height = height
				image.SizeBytes = sizeBytes
				image.ProcessingStatus = asset.ProcessingStatus
				image.SHA256 = asset.SHA256
				image.ColorProfile = asset.ColorProfile
				image.Derivatives = append([]ImageDerivative(nil), asset.Derivatives...)
				image.Animated = asset.Animated
				image.FrameCount = asset.FrameCount
				image.DurationMS = asset.DurationMS
				image.PosterPath = asset.PosterPath
			}
		}
		if err := s.persistMediaAssetLocked(asset.ID, projectIDsUsingMediaPath(s.database, asset.Path)...); err != nil {
			return MediaAsset{}, err
		}
		return *asset, nil
	}
	return MediaAsset{}, ErrNotFound
}

func (s *Store) UpdateMediaAsset(id int64, title, altText string) (MediaAsset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.database.MediaAssets {
		if s.database.MediaAssets[index].ID != id {
			continue
		}
		s.database.MediaAssets[index].Title = strings.TrimSpace(title)
		s.database.MediaAssets[index].AltText = strings.TrimSpace(altText)
		s.database.MediaAssets[index].UpdatedAt = time.Now().UTC()
		if err := s.persistMediaAssetLocked(id); err != nil {
			return MediaAsset{}, err
		}
		return s.database.MediaAssets[index], nil
	}
	return MediaAsset{}, ErrNotFound
}
