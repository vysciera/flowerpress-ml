package store

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ProjectRevision stores a complete project snapshot before a saved change.
type ProjectRevision struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Label     string    `json:"label"`
	Snapshot  Project   `json:"snapshot"`
	CreatedAt time.Time `json:"created_at"`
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
	ID               int64             `json:"id"`
	Path             string            `json:"path"`
	URL              string            `json:"url"`
	OriginalName     string            `json:"original_name,omitempty"`
	Title            string            `json:"title,omitempty"`
	AltText          string            `json:"alt_text,omitempty"`
	Width            int               `json:"width,omitempty"`
	Height           int               `json:"height,omitempty"`
	SizeBytes        int64             `json:"size_bytes,omitempty"`
	ProcessingStatus string            `json:"processing_status"`
	SHA256           string            `json:"sha256,omitempty"`
	ColorProfile     string            `json:"color_profile,omitempty"`
	Sources          []ImageDerivative `json:"sources,omitempty"`
	SrcSet           string            `json:"srcset,omitempty"`
	UsageCount       int               `json:"usage_count"`
	ProjectIDs       []int64           `json:"project_ids,omitempty"`
	Animated         bool              `json:"animated,omitempty"`
	FrameCount       int               `json:"frame_count,omitempty"`
	DurationMS       int               `json:"duration_ms,omitempty"`
	PosterURL        string            `json:"poster_url,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type ContentExport struct {
	Version               int                      `json:"version"`
	OwnerAvatarPath       string                   `json:"owner_avatar_path,omitempty"`
	ExportedAt            time.Time                `json:"exported_at"`
	Projects              []Project                `json:"projects"`
	About                 AboutPage                `json:"about"`
	MediaAssets           []MediaAsset             `json:"media_assets"`
	Exhibitions           []Exhibition             `json:"exhibitions,omitempty"`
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
	switch p.Status {
	case ProjectStatusPublished:
		return true
	case ProjectStatusScheduled:
		return !p.PublishAt.IsZero() && !p.PublishAt.After(now)
	default:
		return false
	}
}

func (p Project) IsPubliclyReadable(now time.Time) bool {
	if p.WorkingCopy && p.PublishedVersion != nil {
		return true
	}
	switch p.Status {
	case ProjectStatusPublished, ProjectStatusUnlisted, ProjectStatusArchived:
		return true
	case ProjectStatusScheduled:
		return !p.PublishAt.IsZero() && !p.PublishAt.After(now)
	default:
		return false
	}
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
	if err := s.saveLocked(); err != nil {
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
		Snapshot: project, CreatedAt: time.Now().UTC(),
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
	found := false
	for _, revision := range s.database.ProjectRevisions {
		if revision.ID == revisionID && revision.ProjectID == projectID {
			snapshot = revision.Snapshot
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
	snapshot.CreatedAt = current.CreatedAt
	snapshot.UpdatedAt = time.Now().UTC()
	snapshot.normalize()
	s.database.Projects[projectIndex] = snapshot
	if err := s.saveLocked(); err != nil {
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
	if err := s.saveLocked(); err != nil {
		return AboutPage{}, err
	}
	return snapshot, nil
}

func (s *Store) mediaUsageLocked(path string) (int, []int64) {
	count := 0
	projects := make([]int64, 0)
	seenProjects := map[int64]struct{}{}
	for _, project := range s.database.Projects {
		used := false
		for _, imagePath := range project.AllImagePaths() {
			if imagePath == path {
				count++
				used = true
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
	return count, projects
}

func (s *Store) ensureMediaAssetsLocked() bool {
	changed := false
	known := make(map[string]int, len(s.database.MediaAssets))
	for index := range s.database.MediaAssets {
		asset := &s.database.MediaAssets[index]
		asset.Path = strings.TrimPrefix(strings.TrimSpace(asset.Path), "/")
		if asset.ProcessingStatus == "" {
			asset.ProcessingStatus = "ready"
			changed = true
		}
		known[asset.Path] = index
	}
	ensure := func(path string, image *ProjectImage) {
		path = strings.TrimPrefix(strings.TrimSpace(path), "/")
		if path == "" {
			return
		}
		if _, ok := known[path]; ok {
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
		}
		s.database.NextMediaID++
		s.database.MediaAssets = append(s.database.MediaAssets, asset)
		known[path] = len(s.database.MediaAssets) - 1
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
			if err := s.saveLocked(); err != nil {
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
	if err := s.saveLocked(); err != nil {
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
		_ = s.saveLocked()
	}
	out := make([]PublicMediaAsset, 0, len(s.database.MediaAssets))
	for _, asset := range s.database.MediaAssets {
		usage, projects := s.mediaUsageLocked(asset.Path)
		public := asset.Public()
		public.UsageCount = usage
		public.ProjectIDs = projects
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
	s.mu.Lock()
	defer s.mu.Unlock()
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	usage, _ := s.mediaUsageLocked(path)
	if usage > 0 {
		return MediaAsset{}, errors.New("media asset is still in use")
	}
	for index, asset := range s.database.MediaAssets {
		if asset.Path == path {
			s.database.MediaAssets = append(s.database.MediaAssets[:index], s.database.MediaAssets[index+1:]...)
			if err := s.saveLocked(); err != nil {
				return MediaAsset{}, err
			}
			return asset, nil
		}
	}
	return MediaAsset{}, ErrNotFound
}

func (s *Store) ContentExport() ContentExport {
	s.mu.RLock()
	defer s.mu.RUnlock()
	export := ContentExport{
		Version: 7, ExportedAt: time.Now().UTC(), Projects: append([]Project(nil), s.database.Projects...),
		About: s.database.About, MediaAssets: append([]MediaAsset(nil), s.database.MediaAssets...),
		Exhibitions: append([]Exhibition(nil), s.database.Exhibitions...), AuditLog: append([]AuditEntry(nil), s.database.AuditLog...),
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
	return export
}

func (s *Store) RestoreContent(content ContentExport) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if content.Version < 1 {
		return errors.New("unsupported export version")
	}
	s.database.Projects = append([]Project(nil), content.Projects...)
	s.database.About = content.About
	s.database.MediaAssets = append([]MediaAsset(nil), content.MediaAssets...)
	s.database.Exhibitions = append([]Exhibition(nil), content.Exhibitions...)
	s.database.AuditLog = append([]AuditEntry(nil), content.AuditLog...)
	if content.Version >= 4 {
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
	}
	if content.Version >= 5 {
		s.database.TransmissionMode = content.TransmissionMode
		s.database.WeeklyShowcase = append([]ListeningTrack(nil), content.WeeklyShowcase...)
		s.database.WeeklyShowcaseFrom = content.WeeklyShowcaseFrom
		s.database.WeeklyShowcaseTo = content.WeeklyShowcaseTo
		s.database.WeeklyShowcaseSavedAt = content.WeeklyShowcaseSavedAt
		s.database.TransmissionMOTDs = append([]TransmissionMOTD(nil), content.TransmissionMOTDs...)
		s.database.ScrollLaboratory = content.ScrollLaboratory
	}
	if content.Version >= 6 {
		s.database.HouseNodeSettings = append([]HouseNodeSetting(nil), content.HouseNodeSettings...)
		s.database.HouseEdgeSettings = append([]HouseEdgeSetting(nil), content.HouseEdgeSettings...)
		s.database.HouseOrbitGlobals = normalizeHouseOrbitGlobals(content.HouseOrbitGlobals)
		s.database.HouseOrbitSettings = append([]HouseOrbitSetting(nil), content.HouseOrbitSettings...)
	}
	if content.Version >= 6 {
		s.database.RevisionRetentionDays = content.RevisionRetentionDays
		s.database.ContactSheetPresets = append([]ContactSheetPreset(nil), content.ContactSheetPresets...)
	}
	if content.Version >= 7 {
		s.database.SiteSettings.ProjectIndexLayout = normalizeProjectIndexLayout(content.ProjectIndexLayout)
	} else if content.Version >= 4 {
		s.database.SiteSettings.ProjectIndexLayout = normalizeProjectIndexLayout(s.database.SiteSettings.ProjectIndexLayout)
	}
	if len(s.database.Users) > 0 && strings.TrimSpace(content.OwnerAvatarPath) != "" {
		s.database.Users[0].AvatarPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(content.OwnerAvatarPath), "/"))
	}
	s.database.ReviewLinks = nil
	s.database.ProjectRevisions = nil
	s.database.AboutRevisions = nil
	s.database.NextProjectID = 1
	s.database.NextRevisionID = 1
	s.database.NextAboutRevisionID = 1
	s.database.NextMediaID = 1
	s.database.NextExhibitionID = 1
	s.database.NextReviewLinkID = 1
	s.database.NextAuditID = 1
	s.database.NextListeningPublicationID = 1
	s.repairAndNormalize()
	return s.saveLocked()
}

func (s *Store) Diagnostics() Diagnostics {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ensureMediaAssetsLocked() {
		_ = s.saveLocked()
	}
	var result Diagnostics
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
		switch project.Status {
		case ProjectStatusScheduled:
			result.ScheduledProjects++
		case ProjectStatusUnlisted:
			result.UnlistedProjects++
		case ProjectStatusArchived:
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
	for _, asset := range s.database.MediaAssets {
		if asset.Path == path {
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
				if image.Path != asset.Path {
					continue
				}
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
		if err := s.saveLocked(); err != nil {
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
		if err := s.saveLocked(); err != nil {
			return MediaAsset{}, err
		}
		return s.database.MediaAssets[index], nil
	}
	return MediaAsset{}, ErrNotFound
}
