package store

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	AssetKindAudio        = "audio"
	AssetKindArchive      = "archive"
	AssetKindDocument     = "document"
	AssetKindText         = "text"
	AssetDisplayInline    = "inline"
	AssetDisplayViewer    = "viewer"
	AssetDisplayDownloads = "downloads"
	AssetDisplayHidden    = "hidden"
)

type ProjectAsset struct {
	ID              string                `json:"id"`
	Kind            string                `json:"kind"`
	Format          string                `json:"format"`
	Title           string                `json:"title,omitempty"`
	Date            string                `json:"date,omitempty"`
	Description     string                `json:"description,omitempty"`
	Creator         string                `json:"creator,omitempty"`
	OriginalName    string                `json:"original_name"`
	Path            string                `json:"path"`
	MIMEType        string                `json:"mime_type"`
	SizeBytes       int64                 `json:"size_bytes"`
	SHA256          string                `json:"sha256,omitempty"`
	DisplayMode     string                `json:"display_mode"`
	DownloadEnabled bool                  `json:"download_enabled"`
	PlaybackPath    string                `json:"playback_path,omitempty"`
	PlaybackMIME    string                `json:"playback_mime,omitempty"`
	WaveformPath    string                `json:"waveform_path,omitempty"`
	DurationSeconds float64               `json:"duration_seconds,omitempty"`
	PageCount       int                   `json:"page_count,omitempty"`
	TextPreview     string                `json:"text_preview,omitempty"`
	ProcessingState string                `json:"processing_state,omitempty"`
	Versions        []ProjectAssetVersion `json:"versions,omitempty"`
	ReplacementFor  string                `json:"-"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

type ProjectAssetVersion struct {
	OriginalName    string    `json:"original_name"`
	Path            string    `json:"path"`
	MIMEType        string    `json:"mime_type"`
	SizeBytes       int64     `json:"size_bytes"`
	SHA256          string    `json:"sha256,omitempty"`
	PlaybackPath    string    `json:"playback_path,omitempty"`
	PlaybackMIME    string    `json:"playback_mime,omitempty"`
	WaveformPath    string    `json:"waveform_path,omitempty"`
	DurationSeconds float64   `json:"duration_seconds,omitempty"`
	PageCount       int       `json:"page_count,omitempty"`
	TextPreview     string    `json:"text_preview,omitempty"`
	ProcessingState string    `json:"processing_state,omitempty"`
	ReplacedAt      time.Time `json:"replaced_at"`
}

func (a ProjectAsset) Version() ProjectAssetVersion {
	a.Normalize()
	return ProjectAssetVersion{OriginalName: a.OriginalName, Path: a.Path, MIMEType: a.MIMEType, SizeBytes: a.SizeBytes, SHA256: a.SHA256, PlaybackPath: a.PlaybackPath, PlaybackMIME: a.PlaybackMIME, WaveformPath: a.WaveformPath, DurationSeconds: a.DurationSeconds, PageCount: a.PageCount, TextPreview: a.TextPreview, ProcessingState: a.ProcessingState, ReplacedAt: time.Now().UTC()}
}

func (a *ProjectAsset) Normalize() {
	a.ID = strings.TrimSpace(a.ID)
	a.Kind = strings.ToLower(strings.TrimSpace(a.Kind))
	a.Format = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(a.Format), "."))
	a.Title = strings.TrimSpace(a.Title)
	if a.Title == "" {
		a.Title = "untitled"
	}
	a.Date = strings.TrimSpace(a.Date)
	a.Description = strings.TrimSpace(a.Description)
	a.Creator = strings.TrimSpace(a.Creator)
	a.OriginalName = filepath.Base(strings.TrimSpace(a.OriginalName))
	a.Path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(a.Path), "/"))
	a.PlaybackPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(a.PlaybackPath), "/"))
	a.WaveformPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(a.WaveformPath), "/"))
	a.MIMEType = strings.TrimSpace(a.MIMEType)
	a.PlaybackMIME = strings.TrimSpace(a.PlaybackMIME)
	a.ReplacementFor = strings.TrimSpace(a.ReplacementFor)
	versions := make([]ProjectAssetVersion, 0, len(a.Versions))
	for _, version := range a.Versions {
		version.OriginalName = filepath.Base(strings.TrimSpace(version.OriginalName))
		version.Path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(version.Path), "/"))
		version.PlaybackPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(version.PlaybackPath), "/"))
		version.WaveformPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(version.WaveformPath), "/"))
		version.MIMEType = strings.TrimSpace(version.MIMEType)
		version.PlaybackMIME = strings.TrimSpace(version.PlaybackMIME)
		if version.Path != "" {
			versions = append(versions, version)
		}
	}
	a.Versions = versions
	switch a.Kind {
	case AssetKindAudio, AssetKindArchive, AssetKindDocument, AssetKindText:
	default:
		a.Kind = AssetKindDocument
	}
	// Audio never uses the document viewer. Existing viewer values migrate to
	// the inline player; download-only and hidden modes remain available.
	if a.Kind == AssetKindAudio && a.DisplayMode == AssetDisplayViewer {
		a.DisplayMode = AssetDisplayInline
	}
	switch a.DisplayMode {
	case AssetDisplayInline, AssetDisplayViewer, AssetDisplayDownloads, AssetDisplayHidden:
	default:
		if a.Kind == AssetKindAudio || a.Kind == AssetKindText {
			a.DisplayMode = AssetDisplayInline
		} else {
			a.DisplayMode = AssetDisplayDownloads
		}
	}
	if a.ProcessingState == "" {
		a.ProcessingState = "ready"
	}
}

type PublicProjectAsset struct {
	ID              string  `json:"id"`
	Kind            string  `json:"kind"`
	Format          string  `json:"format"`
	SHA256          string  `json:"sha256,omitempty"`
	Title           string  `json:"title"`
	Date            string  `json:"date,omitempty"`
	Description     string  `json:"description,omitempty"`
	Creator         string  `json:"creator,omitempty"`
	OriginalName    string  `json:"original_name"`
	MIMEType        string  `json:"mime_type"`
	SizeBytes       int64   `json:"size_bytes"`
	DisplayMode     string  `json:"display_mode"`
	DownloadEnabled bool    `json:"download_enabled"`
	DurationSeconds float64 `json:"duration_seconds,omitempty"`
	PageCount       int     `json:"page_count,omitempty"`
	TextPreview     string  `json:"text_preview,omitempty"`
	ProcessingState string  `json:"processing_state,omitempty"`
	VersionCount    int     `json:"version_count,omitempty"`
	ContentURL      string  `json:"content_url"`
	DownloadURL     string  `json:"download_url,omitempty"`
	PlaybackURL     string  `json:"playback_url,omitempty"`
	WaveformURL     string  `json:"waveform_url,omitempty"`
}

func (a ProjectAsset) Public(projectKey string) PublicProjectAsset {
	a.Normalize()
	base := "/api/projects/" + projectKey + "/assets/" + a.ID
	out := PublicProjectAsset{ID: a.ID, Kind: a.Kind, Format: a.Format, SHA256: a.SHA256, Title: a.Title, Date: a.Date, Description: a.Description, Creator: a.Creator, OriginalName: a.OriginalName, MIMEType: a.MIMEType, SizeBytes: a.SizeBytes, DisplayMode: a.DisplayMode, DownloadEnabled: a.DownloadEnabled, DurationSeconds: a.DurationSeconds, PageCount: a.PageCount, TextPreview: a.TextPreview, ProcessingState: a.ProcessingState, VersionCount: len(a.Versions), ContentURL: base + "/content"}
	if a.DownloadEnabled {
		out.DownloadURL = base + "/download"
	}
	if a.Kind == AssetKindAudio && strings.TrimSpace(a.PlaybackPath) != "" {
		out.PlaybackURL = base + "/play"
	}
	if a.Kind == AssetKindAudio && strings.TrimSpace(a.WaveformPath) != "" {
		out.WaveformURL = base + "/waveform"
	}
	return out
}

type ProjectPublication struct {
	RouteCaptured           bool                 `json:"route_captured,omitempty"`
	AccessCaptured          bool                 `json:"access_captured,omitempty"`
	ResourceName            string               `json:"resource_name"`
	Slug                    string               `json:"slug,omitempty"`
	SlugHistory             []string             `json:"slug_history,omitempty"`
	Title                   string               `json:"title"`
	DateYear                string               `json:"date_year"`
	Description             string               `json:"description"`
	Text                    string               `json:"text"`
	Type                    string               `json:"type"`
	SortOrder               int                  `json:"sort_order,omitempty"`
	PresentationProfile     string               `json:"presentation_profile,omitempty"`
	AlternatePresentations  []string             `json:"alternate_presentations,omitempty"`
	PhotographicGridColumns int                  `json:"photographic_grid_columns,omitempty"`
	ReadingMode             string               `json:"reading_mode"`
	ArtifactLayout          string               `json:"artifact_layout,omitempty"`
	ArtifactSubtype         string               `json:"artifact_subtype,omitempty"`
	ApplicationID           string               `json:"application_id,omitempty"`
	ApplicationURL          string               `json:"application_url,omitempty"`
	ApplicationStatus       string               `json:"application_status,omitempty"`
	HideArtifactImageInfo   bool                 `json:"hide_artifact_image_info,omitempty"`
	HideBacklinks           bool                 `json:"hide_backlinks,omitempty"`
	Discovery               DiscoveryMetadata    `json:"discovery,omitempty"`
	ParentProjectID         int64                `json:"parent_project_id,omitempty"`
	PreviousProjectID       int64                `json:"previous_project_id,omitempty"`
	NextProjectID           int64                `json:"next_project_id,omitempty"`
	RelatedProjectIDs       []int64              `json:"related_project_ids,omitempty"`
	ContentMemberships      []ResourceMembership `json:"content_memberships,omitempty"`
	Images                  []ProjectImage       `json:"images,omitempty"`
	Assets                  []ProjectAsset       `json:"assets,omitempty"`
	ThumbnailPath           string               `json:"thumbnail_path,omitempty"`
	ThumbnailImageID        string               `json:"thumbnail_image_id,omitempty"`
	PasswordHash            string               `json:"password_hash,omitempty"`
	PasswordHint            string               `json:"password_hint,omitempty"`
	Publication             PublicationState     `json:"publication,omitempty"`
	PublishedAt             time.Time            `json:"published_at"`
}

func PublicationFromProject(p Project) *ProjectPublication {
	return PublicationFromProjectWithContents(p, nil)
}

func PublicationFromProjectWithContents(p Project, memberships []ResourceMembership) *ProjectPublication {
	contents := make([]ResourceMembership, 0, len(memberships))
	for _, membership := range memberships {
		contents = append(contents, cloneMembership(membership))
	}
	return &ProjectPublication{RouteCaptured: true, AccessCaptured: true, ResourceName: p.ResourceName, Slug: p.Slug, SlugHistory: append([]string(nil), p.SlugHistory...), Title: p.Title, DateYear: p.DateYear, Description: p.Description, Text: p.Text, Type: p.Type, SortOrder: p.SortOrder, PresentationProfile: p.PresentationProfile, AlternatePresentations: append([]string(nil), p.AlternatePresentations...), PhotographicGridColumns: p.PhotographicGridColumns, ReadingMode: p.ReadingMode, ArtifactLayout: p.ArtifactLayout, ArtifactSubtype: p.ArtifactSubtype, ApplicationID: p.ApplicationID, ApplicationURL: p.ApplicationURL, ApplicationStatus: p.ApplicationStatus, HideArtifactImageInfo: p.HideArtifactImageInfo, HideBacklinks: p.HideBacklinks, Discovery: p.Discovery, ParentProjectID: p.ParentProjectID, PreviousProjectID: p.PreviousProjectID, NextProjectID: p.NextProjectID, RelatedProjectIDs: append([]int64(nil), p.RelatedProjectIDs...), ContentMemberships: contents, Images: append([]ProjectImage(nil), p.Images...), Assets: append([]ProjectAsset(nil), p.Assets...), ThumbnailPath: p.ThumbnailPath, ThumbnailImageID: p.ThumbnailImageID, PasswordHash: p.PasswordHash, PasswordHint: p.PasswordHint, Publication: p.Publication, PublishedAt: time.Now().UTC()}
}

func (p Project) PublishedCopy() Project {
	if !p.WorkingCopy || p.PublishedVersion == nil {
		return p
	}
	v := p.PublishedVersion
	if v.RouteCaptured || v.ResourceName != "" || v.Slug != "" {
		p.ResourceName = v.ResourceName
		p.Slug = v.Slug
		p.SlugHistory = append([]string(nil), v.SlugHistory...)
	}
	p.Title = v.Title
	p.DateYear = v.DateYear
	p.Description = v.Description
	p.Text = v.Text
	p.Type = v.Type
	p.SortOrder = v.SortOrder
	p.PresentationProfile = v.PresentationProfile
	p.AlternatePresentations = append([]string(nil), v.AlternatePresentations...)
	p.PhotographicGridColumns = v.PhotographicGridColumns
	p.ReadingMode = v.ReadingMode
	p.ArtifactLayout = v.ArtifactLayout
	p.ArtifactSubtype = v.ArtifactSubtype
	p.ApplicationID = v.ApplicationID
	p.ApplicationURL = v.ApplicationURL
	p.ApplicationStatus = v.ApplicationStatus
	p.HideArtifactImageInfo = v.HideArtifactImageInfo
	p.HideBacklinks = v.HideBacklinks
	p.Discovery = v.Discovery
	p.ParentProjectID = v.ParentProjectID
	p.PreviousProjectID = v.PreviousProjectID
	p.NextProjectID = v.NextProjectID
	p.RelatedProjectIDs = append([]int64(nil), v.RelatedProjectIDs...)
	p.Images = append([]ProjectImage(nil), v.Images...)
	p.Assets = append([]ProjectAsset(nil), v.Assets...)
	p.ThumbnailPath = v.ThumbnailPath
	p.ThumbnailImageID = v.ThumbnailImageID
	if v.AccessCaptured {
		p.PasswordHash = v.PasswordHash
		p.PasswordHint = v.PasswordHint
	}
	if publicationStatePresent(v.Publication) {
		p.Publication = v.Publication
	}
	p.normalize()
	return p
}

func (p Project) PublicPublished() PublicProject { return p.PublishedCopy().Public() }

// SiteSettings controls optional project/article showcases plus site-level display metadata.
type SiteSettings struct {
	SiteTitle            string    `json:"site_title,omitempty"`
	SiteDescription      string    `json:"site_description,omitempty"`
	SearchVisibility     string    `json:"search_visibility,omitempty"`
	RobotsExtra          string    `json:"robots_extra,omitempty"`
	DefaultShareImageURL string    `json:"default_share_image_url,omitempty"`
	FeedMode             string    `json:"feed_mode,omitempty"`
	Intro                string    `json:"intro,omitempty"`
	ArticleIntro         string    `json:"article_intro,omitempty"`
	FeaturedProjectIDs   []int64   `json:"featured_project_ids,omitempty"`
	FeaturedArticleIDs   []int64   `json:"featured_article_ids,omitempty"`
	ProjectIndexLayout   string    `json:"project_index_layout,omitempty"`
	UpdatedAt            time.Time `json:"updated_at,omitempty"`
}

// ContactSheetPreset stores an owner-defined workstation setup. Options is kept
// as JSON so the frontend can evolve workstation controls without a database migration.
type ContactSheetPreset struct {
	Name    string          `json:"name"`
	SavedAt time.Time       `json:"saved_at"`
	Options json.RawMessage `json:"options"`
}

func (s *Store) ContactSheetPresets() []ContactSheetPreset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ContactSheetPreset, len(s.database.ContactSheetPresets))
	copy(out, s.database.ContactSheetPresets)
	for i := range out {
		out[i].Options = append(json.RawMessage(nil), out[i].Options...)
	}
	return out
}

func (s *Store) SaveContactSheetPresets(presets []ContactSheetPreset) ([]ContactSheetPreset, error) {
	if len(presets) > 12 {
		presets = presets[:12]
	}
	cleaned := make([]ContactSheetPreset, 0, len(presets))
	seen := map[string]bool{}
	for _, preset := range presets {
		preset.Name = strings.TrimSpace(preset.Name)
		if preset.Name == "" || len(preset.Name) > 80 || seen[preset.Name] {
			continue
		}
		if len(preset.Options) == 0 || len(preset.Options) > 64<<10 || !json.Valid(preset.Options) {
			return nil, errors.New("contact sheet preset options are invalid")
		}
		if preset.SavedAt.IsZero() {
			preset.SavedAt = time.Now().UTC()
		}
		preset.Options = append(json.RawMessage(nil), preset.Options...)
		cleaned = append(cleaned, preset)
		seen[preset.Name] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.ContactSheetPresets = cleaned
	if err := s.persistContactSheetPresetsLocked(); err != nil {
		return nil, err
	}
	out := make([]ContactSheetPreset, len(cleaned))
	copy(out, cleaned)
	return out, nil
}

type RestoreRehearsal struct {
	RanAt            time.Time `json:"ran_at,omitempty"`
	Status           string    `json:"status,omitempty"`
	Message          string    `json:"message,omitempty"`
	DurationMS       int64     `json:"duration_ms,omitempty"`
	DatabaseOK       bool      `json:"database_ok,omitempty"`
	FilesChecked     int       `json:"files_checked,omitempty"`
	BytesChecked     int64     `json:"bytes_checked,omitempty"`
	MissingFiles     []string  `json:"missing_files,omitempty"`
	ChecksumFailures []string  `json:"checksum_failures,omitempty"`
}

func (s *Store) Settings() SiteSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.database.SiteSettings
	if strings.TrimSpace(out.SiteTitle) == "" {
		out.SiteTitle = "new origami."
	}
	out.SearchVisibility = NormalizeSearchVisibility(out.SearchVisibility)
	out.FeedMode = NormalizeFeedMode(out.FeedMode)
	out.ProjectIndexLayout = normalizeProjectIndexLayout(out.ProjectIndexLayout)
	out.FeaturedProjectIDs = append([]int64(nil), out.FeaturedProjectIDs...)
	out.FeaturedArticleIDs = append([]int64(nil), out.FeaturedArticleIDs...)
	return out
}
func (s *Store) SaveSettings(settings SiteSettings) (SiteSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	settings.SiteTitle = strings.TrimSpace(settings.SiteTitle)
	if settings.SiteTitle == "" {
		settings.SiteTitle = "new origami."
	}
	settings.SiteDescription = strings.TrimSpace(settings.SiteDescription)
	settings.SearchVisibility = NormalizeSearchVisibility(settings.SearchVisibility)
	settings.RobotsExtra = strings.TrimSpace(settings.RobotsExtra)
	settings.DefaultShareImageURL = strings.TrimSpace(settings.DefaultShareImageURL)
	settings.FeedMode = NormalizeFeedMode(settings.FeedMode)
	if len(settings.SiteDescription) > 1000 || len(settings.RobotsExtra) > 8000 {
		return SiteSettings{}, errors.New("site discovery settings are too long")
	}
	if settings.DefaultShareImageURL != "" && !validDiscoveryURL(settings.DefaultShareImageURL) {
		return SiteSettings{}, errors.New("default share image URL must be an absolute HTTP(S) URL or site-relative path")
	}
	settings.Intro = strings.TrimSpace(settings.Intro)
	settings.ArticleIntro = strings.TrimSpace(settings.ArticleIntro)
	settings.ProjectIndexLayout = normalizeProjectIndexLayout(settings.ProjectIndexLayout)
	settings.FeaturedProjectIDs = uniqueInt64s(settings.FeaturedProjectIDs, 0)
	settings.FeaturedArticleIDs = uniqueInt64s(settings.FeaturedArticleIDs, 0)
	settings.UpdatedAt = time.Now().UTC()
	s.database.SiteSettings = settings
	if err := s.persistNamedSettingLocked("site_settings", settings); err != nil {
		return SiteSettings{}, err
	}
	return settings, nil
}

func normalizeProjectIndexLayout(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "visual", "classic", "contact-sheet", "ledger", "field", "catalogue", "shelves":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "classic"
	}
}

func (s *Store) SaveProjectIndexLayout(layout string) (SiteSettings, error) {
	settings := s.Settings()
	settings.ProjectIndexLayout = normalizeProjectIndexLayout(layout)
	return s.SaveSettings(settings)
}

func (s *Store) LastRehearsal() RestoreRehearsal {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.database.LastRestoreRehearsal
}
func (s *Store) SaveRehearsal(r RestoreRehearsal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.database.LastRestoreRehearsal = r
	return s.persistNamedSettingLocked("last_restore_rehearsal", r)
}

func (s *Store) featuredResources(ids []int64, kind string) []PublicProject {
	all := s.Projects(true)
	by := map[int64]Project{}
	for _, p := range all {
		by[p.ID] = p
	}
	out := make([]PublicProject, 0, len(ids))
	now := time.Now().UTC()
	for _, id := range ids {
		p, ok := by[id]
		if !ok || !p.IsListed(now) {
			continue
		}
		if kind == ProjectTypeArticle && p.Type != ProjectTypeArticle {
			continue
		}
		if kind != ProjectTypeArticle && p.Type == ProjectTypeArticle {
			continue
		}
		out = append(out, p.PublicPublished())
	}
	return out
}

func (s *Store) FeaturedProjects() []PublicProject {
	settings := s.Settings()
	return s.featuredResources(settings.FeaturedProjectIDs, ProjectTypeDocument)
}

func (s *Store) FeaturedArticles() []PublicProject {
	settings := s.Settings()
	return s.featuredResources(settings.FeaturedArticleIDs, ProjectTypeArticle)
}

func sortAssets(items []ProjectAsset) {
	sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
}

func (s *Store) ProjectAssetByID(projectID int64, assetID string) (ProjectAsset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.database.Projects {
		if p.ID == projectID {
			for _, a := range p.Assets {
				if a.ID == assetID {
					a.Normalize()
					return a, nil
				}
			}
			break
		}
	}
	return ProjectAsset{}, ErrNotFound
}

func (s *Store) ProjectAssetByHash(hash string) (ProjectAsset, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	hash = strings.TrimSpace(hash)
	for _, p := range s.database.Projects {
		assets := append([]ProjectAsset(nil), p.Assets...)
		if p.PublishedVersion != nil {
			assets = append(assets, p.PublishedVersion.Assets...)
		}
		for _, a := range assets {
			if hash != "" && a.SHA256 == hash {
				a.Normalize()
				return a, true
			}
			for _, version := range a.Versions {
				if hash != "" && version.SHA256 == hash {
					return ProjectAsset{Path: version.Path, PlaybackPath: version.PlaybackPath, PlaybackMIME: version.PlaybackMIME, WaveformPath: version.WaveformPath, MIMEType: version.MIMEType, OriginalName: version.OriginalName, SizeBytes: version.SizeBytes, SHA256: version.SHA256, DurationSeconds: version.DurationSeconds, PageCount: version.PageCount, TextPreview: version.TextPreview, ProcessingState: version.ProcessingState}, true
				}
			}
		}
	}
	return ProjectAsset{}, false
}

func (s *Store) IsProjectAssetPathUsed(path string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(path), "/"))
	for _, p := range s.database.Projects {
		for _, candidate := range p.AllAssetPaths() {
			if candidate == path {
				return true
			}
		}
	}
	return false
}

// UpdateProjectAssetDerivatives records regenerated browser-facing audio derivatives
// without rewriting the preserved original asset.
func (s *Store) UpdateProjectAssetDerivatives(projectID int64, assetID, playbackPath, playbackMIME, waveformPath string, duration float64, processingState string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := false
	update := func(items []ProjectAsset) {
		for index := range items {
			if items[index].ID != assetID {
				continue
			}
			items[index].PlaybackPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(playbackPath), "/"))
			items[index].PlaybackMIME = strings.TrimSpace(playbackMIME)
			items[index].WaveformPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(waveformPath), "/"))
			if duration > 0 {
				items[index].DurationSeconds = duration
			}
			if strings.TrimSpace(processingState) != "" {
				items[index].ProcessingState = strings.TrimSpace(processingState)
			}
			items[index].UpdatedAt = time.Now().UTC()
			items[index].Normalize()
			updated = true
		}
	}
	for projectIndex := range s.database.Projects {
		project := &s.database.Projects[projectIndex]
		if project.ID != projectID {
			continue
		}
		update(project.Assets)
		if project.PublishedVersion != nil {
			update(project.PublishedVersion.Assets)
		}
		project.UpdatedAt = time.Now().UTC()
		break
	}
	if !updated {
		return ErrNotFound
	}
	return s.persistProjectLocked(projectID, false)
}
