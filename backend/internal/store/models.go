package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
)

type User struct {
	ID              int64     `json:"id"`
	Username        string    `json:"username"`
	PasswordHash    string    `json:"password_hash"`
	RecoveryKeyHash string    `json:"recovery_key_hash,omitempty"`
	SessionVersion  int64     `json:"session_version,omitempty"`
	AvatarPath      string    `json:"avatar_path,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type PublicUser struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	AvatarURL string    `json:"avatar_url,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (u User) Public() PublicUser {
	return PublicUser{ID: u.ID, Username: u.Username, AvatarURL: publicUploadURL(u.AvatarPath), CreatedAt: u.CreatedAt}
}

type ImageDerivative struct {
	Width     int    `json:"width"`
	Height    int    `json:"height,omitempty"`
	Path      string `json:"path"`
	URL       string `json:"url,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
}

type ProjectImage struct {
	ID               string            `json:"id,omitempty"`
	MediaID          int64             `json:"media_id,omitempty"`
	Path             string            `json:"path"`
	Title            string            `json:"title,omitempty"`
	Description      string            `json:"description,omitempty"`
	Date             string            `json:"date,omitempty"`
	AltText          string            `json:"alt_text,omitempty"`
	FocalX           float64           `json:"focal_x,omitempty"`
	FocalY           float64           `json:"focal_y,omitempty"`
	ArticleLayout    string            `json:"article_layout,omitempty"`
	Width            int               `json:"width,omitempty"`
	Height           int               `json:"height,omitempty"`
	SizeBytes        int64             `json:"size_bytes,omitempty"`
	ProcessingStatus string            `json:"processing_status,omitempty"`
	SHA256           string            `json:"sha256,omitempty"`
	ColorProfile     string            `json:"color_profile,omitempty"`
	CapturedAt       string            `json:"captured_at,omitempty"`
	Camera           string            `json:"camera,omitempty"`
	Lens             string            `json:"lens,omitempty"`
	Exposure         string            `json:"exposure,omitempty"`
	ISO              string            `json:"iso,omitempty"`
	Derivatives      []ImageDerivative `json:"derivatives,omitempty"`
	Animated         bool              `json:"animated,omitempty"`
	FrameCount       int               `json:"frame_count,omitempty"`
	DurationMS       int               `json:"duration_ms,omitempty"`
	PosterPath       string            `json:"poster_path,omitempty"`
}

type PublicProjectImage struct {
	ID               string            `json:"id"`
	URL              string            `json:"url"`
	Title            string            `json:"title,omitempty"`
	Description      string            `json:"description,omitempty"`
	Date             string            `json:"date,omitempty"`
	AltText          string            `json:"alt_text,omitempty"`
	FocalX           float64           `json:"focal_x,omitempty"`
	FocalY           float64           `json:"focal_y,omitempty"`
	ArticleLayout    string            `json:"article_layout,omitempty"`
	Width            int               `json:"width,omitempty"`
	Height           int               `json:"height,omitempty"`
	SizeBytes        int64             `json:"size_bytes,omitempty"`
	ProcessingStatus string            `json:"processing_status,omitempty"`
	SHA256           string            `json:"sha256,omitempty"`
	ColorProfile     string            `json:"color_profile,omitempty"`
	CapturedAt       string            `json:"captured_at,omitempty"`
	Camera           string            `json:"camera,omitempty"`
	Lens             string            `json:"lens,omitempty"`
	Exposure         string            `json:"exposure,omitempty"`
	ISO              string            `json:"iso,omitempty"`
	Sources          []ImageDerivative `json:"sources,omitempty"`
	SrcSet           string            `json:"srcset,omitempty"`
	DeepLink         string            `json:"deep_link,omitempty"`
	Animated         bool              `json:"animated,omitempty"`
	FrameCount       int               `json:"frame_count,omitempty"`
	DurationMS       int               `json:"duration_ms,omitempty"`
	PosterURL        string            `json:"poster_url,omitempty"`
}

type Project struct {
	ID                      int64               `json:"id"`
	ResourceID              string              `json:"resource_id,omitempty"`
	ResourceName            string              `json:"resource_name,omitempty"`
	Slug                    string              `json:"slug,omitempty"`
	SlugHistory             []string            `json:"slug_history,omitempty"`
	Title                   string              `json:"title"`
	DateYear                string              `json:"date_year"`
	Description             string              `json:"description"`
	Text                    string              `json:"text"`
	Type                    string              `json:"type,omitempty"`
	Publication             PublicationState    `json:"publication,omitempty"`
	SortOrder               int                 `json:"sort_order,omitempty"`
	PresentationProfile     string              `json:"presentation_profile,omitempty"`
	AlternatePresentations  []string            `json:"alternate_presentations,omitempty"`
	PhotographicGridColumns int                 `json:"photographic_grid_columns,omitempty"`
	ReadingMode             string              `json:"reading_mode,omitempty"`
	ArtifactLayout          string              `json:"artifact_layout,omitempty"`
	ArtifactSubtype         string              `json:"artifact_subtype,omitempty"`
	ApplicationID           string              `json:"application_id,omitempty"`
	ApplicationURL          string              `json:"application_url,omitempty"`
	ApplicationStatus       string              `json:"application_status,omitempty"`
	HideArtifactImageInfo   bool                `json:"hide_artifact_image_info,omitempty"`
	HideBacklinks           bool                `json:"hide_backlinks,omitempty"`
	Discovery               DiscoveryMetadata   `json:"discovery,omitempty"`
	ParentProjectID         int64               `json:"parent_project_id,omitempty"`
	PreviousProjectID       int64               `json:"previous_project_id,omitempty"`
	NextProjectID           int64               `json:"next_project_id,omitempty"`
	RelatedProjectIDs       []int64             `json:"related_project_ids,omitempty"`
	Images                  []ProjectImage      `json:"images,omitempty"`
	Assets                  []ProjectAsset      `json:"assets,omitempty"`
	PublishedVersion        *ProjectPublication `json:"published_version,omitempty"`
	WorkingCopy             bool                `json:"working_copy,omitempty"`
	ThumbnailPath           string              `json:"thumbnail_path,omitempty"`
	ThumbnailImageID        string              `json:"thumbnail_image_id,omitempty"`
	PasswordHash            string              `json:"password_hash,omitempty"`
	PasswordHint            string              `json:"password_hint,omitempty"`
	CreatedAt               time.Time           `json:"created_at"`
	UpdatedAt               time.Time           `json:"updated_at"`
}

type PublicProject struct {
	ID                      int64                `json:"id"`
	ResourceID              string               `json:"resource_id"`
	ResourceName            string               `json:"resource_name"`
	Slug                    string               `json:"slug,omitempty"`
	SlugHistory             []string             `json:"slug_history,omitempty"`
	Title                   string               `json:"title"`
	DateYear                string               `json:"date_year"`
	Description             string               `json:"description"`
	Text                    string               `json:"text"`
	Type                    string               `json:"type"`
	Publication             PublicationState     `json:"publication"`
	SortOrder               int                  `json:"sort_order,omitempty"`
	PresentationProfile     string               `json:"presentation_profile"`
	AlternatePresentations  []string             `json:"alternate_presentations,omitempty"`
	PhotographicGridColumns int                  `json:"photographic_grid_columns,omitempty"`
	ReadingMode             string               `json:"reading_mode"`
	ArtifactLayout          string               `json:"artifact_layout"`
	ArtifactSubtype         string               `json:"artifact_subtype"`
	ApplicationID           string               `json:"application_id,omitempty"`
	ApplicationURL          string               `json:"application_url,omitempty"`
	ApplicationStatus       string               `json:"application_status,omitempty"`
	ShowArtifactImageInfo   bool                 `json:"show_artifact_image_info"`
	ShowBacklinks           bool                 `json:"show_backlinks"`
	Discovery               DiscoveryMetadata    `json:"discovery,omitempty"`
	ParentProjectID         int64                `json:"parent_project_id,omitempty"`
	PreviousProjectID       int64                `json:"previous_project_id,omitempty"`
	NextProjectID           int64                `json:"next_project_id,omitempty"`
	RelatedProjectIDs       []int64              `json:"related_project_ids,omitempty"`
	URLHistory              []string             `json:"url_history,omitempty"`
	PasswordProtected       bool                 `json:"password_protected,omitempty"`
	PasswordHint            string               `json:"password_hint,omitempty"`
	LinkURL                 string               `json:"link_url"`
	EditURL                 string               `json:"edit_url"`
	ImageURL                string               `json:"image_url"`
	ThumbnailURL            string               `json:"thumbnail_url"`
	ThumbnailImage          *PublicProjectImage  `json:"thumbnail_image,omitempty"`
	ImageURLs               []string             `json:"image_urls"`
	Images                  []PublicProjectImage `json:"images"`
	Assets                  []PublicProjectAsset `json:"assets,omitempty"`
	WorkingChanges          bool                 `json:"working_changes,omitempty"`
	CreatedAt               time.Time            `json:"created_at"`
	UpdatedAt               time.Time            `json:"updated_at"`
}

func (p Project) ResourceKey() string {
	if strings.TrimSpace(p.Slug) != "" {
		return p.Slug
	}
	return strings.TrimSpace(p.ResourceName)
}

func (p Project) AllImagePaths() []string {
	p.normalize()
	out := imageStoragePaths(p.Images, p.ThumbnailPath)
	if p.PublishedVersion != nil {
		out = append(out, imageStoragePaths(p.PublishedVersion.Images, p.PublishedVersion.ThumbnailPath)...)
	}
	return uniqueStoragePaths(out)
}

// AllAssetPaths returns every original and generated playback file retained by
// the current working record and, when present, its published snapshot. The
// published snapshot is included so an unpublished edit cannot garbage-collect
// a file that is still visible to visitors.
func (p Project) AllAssetPaths() []string {
	p.normalize()
	out := assetStoragePaths(p.Assets)
	if p.PublishedVersion != nil {
		out = append(out, assetStoragePaths(p.PublishedVersion.Assets)...)
	}
	return uniqueStoragePaths(out)
}

func (p Project) AllStoredPaths() []string {
	return uniqueStoragePaths(append(p.AllImagePaths(), p.AllAssetPaths()...))
}

func imageStoragePaths(images []ProjectImage, thumbnail string) []string {
	out := make([]string, 0, len(images)+1)
	for _, image := range images {
		if path := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(image.Path), "/")); path != "" {
			out = append(out, path)
		}
		if path := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(image.PosterPath), "/")); path != "" {
			out = append(out, path)
		}
		for _, derivative := range image.Derivatives {
			if path := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(derivative.Path), "/")); path != "" {
				out = append(out, path)
			}
		}
	}
	if path := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(thumbnail), "/")); path != "" {
		out = append(out, path)
	}
	return out
}

func assetStoragePaths(assets []ProjectAsset) []string {
	out := make([]string, 0, len(assets)*2)
	for _, asset := range assets {
		asset.Normalize()
		if asset.Path != "" {
			out = append(out, asset.Path)
		}
		if asset.PlaybackPath != "" {
			out = append(out, asset.PlaybackPath)
		}
		if asset.WaveformPath != "" {
			out = append(out, asset.WaveformPath)
		}
		for _, version := range asset.Versions {
			if version.Path != "" {
				out = append(out, version.Path)
			}
			if version.PlaybackPath != "" {
				out = append(out, version.PlaybackPath)
			}
			if version.WaveformPath != "" {
				out = append(out, version.WaveformPath)
			}
		}
	}
	return out
}

func uniqueStoragePaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(path), "/"))
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	return out
}

func publicDerivatives(items []ImageDerivative) ([]ImageDerivative, string) {
	out := make([]ImageDerivative, 0, len(items))
	for _, item := range items {
		item.Path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(item.Path), "/"))
		if item.Path == "" || item.Width <= 0 {
			continue
		}
		item.URL = publicUploadURL(item.Path)
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Width < out[j].Width })
	parts := make([]string, 0, len(out))
	for _, item := range out {
		parts = append(parts, fmt.Sprintf("%s %dw", item.URL, item.Width))
	}
	return out, strings.Join(parts, ", ")
}

func (p Project) Public() PublicProject {
	p.normalize()
	key := p.ResourceKey()
	publicBase := "/projects/"
	if p.Type == ProjectTypeArticle {
		publicBase = "/articles/"
	}
	images := make([]PublicProjectImage, 0, len(p.Images))
	imageURLs := make([]string, 0, len(p.Images))
	for _, image := range p.Images {
		url := publicUploadURL(image.Path)
		if url == "" {
			continue
		}
		sources, srcset := publicDerivatives(image.Derivatives)
		images = append(images, PublicProjectImage{
			ID: image.ID, URL: url, Title: image.Title, Description: image.Description, Date: image.Date,
			AltText: image.AltText, FocalX: image.FocalX, FocalY: image.FocalY, ArticleLayout: image.ArticleLayout, Width: image.Width, Height: image.Height,
			SizeBytes: image.SizeBytes, ProcessingStatus: image.ProcessingStatus, SHA256: image.SHA256,
			ColorProfile: image.ColorProfile, CapturedAt: image.CapturedAt, Camera: image.Camera, Lens: image.Lens, Exposure: image.Exposure, ISO: image.ISO, Sources: sources, SrcSet: srcset,
			DeepLink: publicBase + key + "#image-" + image.ID, Animated: image.Animated, FrameCount: image.FrameCount, DurationMS: image.DurationMS, PosterURL: publicUploadURL(image.PosterPath),
		})
		imageURLs = append(imageURLs, url)
	}
	thumbnailURL := publicUploadURL(p.ThumbnailPath)
	if thumbnailURL == "" && len(imageURLs) > 0 {
		thumbnailURL = imageURLs[0]
	}
	var thumbnailImage *PublicProjectImage
	if thumbnailURL != "" {
		thumbnailImage = &PublicProjectImage{URL: thumbnailURL, ID: "thumbnail", DeepLink: publicBase + key}
		for index := range images {
			if (p.ThumbnailImageID != "" && images[index].ID == p.ThumbnailImageID) || (p.ThumbnailImageID == "" && images[index].URL == thumbnailURL) {
				copy := images[index]
				thumbnailImage = &copy
				break
			}
		}
	}
	assets := make([]PublicProjectAsset, 0, len(p.Assets))
	for _, asset := range p.Assets {
		assets = append(assets, asset.Public(p.ResourceKey()))
	}
	return PublicProject{
		ID: p.ID, ResourceID: p.ResourceID, ResourceName: p.ResourceName, Slug: p.Slug, SlugHistory: append([]string(nil), p.SlugHistory...), Title: p.Title,
		DateYear: p.DateYear, Description: p.Description, Text: p.Text,
		Type: p.Type, Publication: p.Publication, SortOrder: p.SortOrder,
		PresentationProfile: p.PresentationProfile, AlternatePresentations: append([]string(nil), p.AlternatePresentations...), PhotographicGridColumns: p.PhotographicGridColumns, ReadingMode: p.ReadingMode, ArtifactLayout: p.ArtifactLayout, ArtifactSubtype: p.ArtifactSubtype, ApplicationID: p.ApplicationID, ApplicationURL: p.ApplicationURL, ApplicationStatus: p.ApplicationStatus, ShowArtifactImageInfo: !p.HideArtifactImageInfo, ShowBacklinks: !p.HideBacklinks, Discovery: p.Discovery, ParentProjectID: p.ParentProjectID, PreviousProjectID: p.PreviousProjectID,
		NextProjectID: p.NextProjectID, RelatedProjectIDs: append([]int64(nil), p.RelatedProjectIDs...),
		URLHistory: append([]string(nil), p.SlugHistory...), PasswordProtected: strings.TrimSpace(p.PasswordHash) != "",
		PasswordHint: p.PasswordHint,
		LinkURL:      publicBase + key, EditURL: publicBase + key + "/edit", ImageURL: thumbnailURL,
		ThumbnailURL: thumbnailURL, ThumbnailImage: thumbnailImage, ImageURLs: imageURLs, Images: images, Assets: assets,
		WorkingChanges: p.WorkingCopy && p.PublishedVersion != nil,
		CreatedAt:      p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func imageIDForPath(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	base = Slugify(base)
	if base == "" {
		return "image"
	}
	return base
}

func (p *Project) normalize() bool {
	changed := false
	if canonical, ok := CanonicalProjectType(p.Type); ok {
		if p.Type != canonical {
			p.Type = canonical
			changed = true
		}
	} else {
		p.Type = ProjectTypeArticle
		changed = true
	}
	if !publicationStatePresent(p.Publication) && p.WorkingCopy && p.PublishedVersion != nil && publicationStatePresent(p.PublishedVersion.Publication) {
		p.Publication = normalizePublicationState(p.PublishedVersion.Publication)
		changed = true
	} else if !publicationStatePresent(p.Publication) {
		p.Publication = PublicationState{Lifecycle: LifecycleDraft, Visibility: VisibilityPrivate}
		changed = true
	} else {
		normalized := normalizePublicationState(p.Publication)
		if !reflect.DeepEqual(normalized, p.Publication) {
			p.Publication = normalized
			changed = true
		}
	}
	if canonical, ok := CanonicalPresentationProfile(p.PresentationProfile); ok && PresentationProfileAllowed(p.Type, canonical) {
		if p.PresentationProfile != canonical {
			p.PresentationProfile = canonical
			changed = true
		}
	} else {
		p.PresentationProfile = defaultPresentationProfile(*p)
		changed = true
	}
	alternates := make([]string, 0, len(p.AlternatePresentations))
	seenPresentations := map[string]struct{}{p.PresentationProfile: {}}
	for _, value := range p.AlternatePresentations {
		canonical, ok := CanonicalPresentationProfile(value)
		if !ok || !PresentationProfileAllowed(p.Type, canonical) {
			changed = true
			continue
		}
		if _, duplicate := seenPresentations[canonical]; duplicate {
			changed = true
			continue
		}
		seenPresentations[canonical] = struct{}{}
		alternates = append(alternates, canonical)
	}
	if !reflect.DeepEqual(alternates, p.AlternatePresentations) {
		p.AlternatePresentations = alternates
		changed = true
	}
	if p.Type == ProjectTypePhotographic && (p.PhotographicGridColumns < 2 || p.PhotographicGridColumns > 4) {
		p.PhotographicGridColumns = 2
		changed = true
	}
	if p.ReadingMode != ReadingModePaged && p.ReadingMode != ReadingModeContinuous {
		p.ReadingMode = ReadingModePaged
		changed = true
	}
	if p.ArtifactLayout != ArtifactLayoutSideBySide && p.ArtifactLayout != ArtifactLayoutStacked {
		p.ArtifactLayout = ArtifactLayoutSideBySide
		changed = true
	}
	if p.ArtifactSubtype != ArtifactSubtypeImage && p.ArtifactSubtype != ArtifactSubtypeAudio && p.ArtifactSubtype != ArtifactSubtypeFile {
		p.ArtifactSubtype = ArtifactSubtypeImage
		if len(p.Assets) > 0 {
			if p.Assets[0].Kind == AssetKindAudio {
				p.ArtifactSubtype = ArtifactSubtypeAudio
			} else {
				p.ArtifactSubtype = ArtifactSubtypeFile
			}
		}
		changed = true
	}
	if p.Type == ProjectTypeArtifact && strings.TrimSpace(p.Title) == "" {
		p.Title = "untitled"
		changed = true
	}
	p.ApplicationID = strings.TrimSpace(p.ApplicationID)
	p.ApplicationURL = strings.TrimSpace(p.ApplicationURL)
	p.ApplicationStatus = strings.ToLower(strings.TrimSpace(p.ApplicationStatus))
	if p.Type == ProjectTypeApplication {
		if canonical, ok := CanonicalApplicationStatus(p.ApplicationStatus); ok {
			if p.ApplicationStatus != canonical {
				p.ApplicationStatus = canonical
				changed = true
			}
		} else {
			p.ApplicationStatus = ApplicationStatusOffline
			changed = true
		}
	} else if p.ApplicationID != "" || p.ApplicationURL != "" || p.ApplicationStatus != "" {
		p.ApplicationID = ""
		p.ApplicationURL = ""
		p.ApplicationStatus = ""
		changed = true
	}
	availability := ""
	if p.Type == ProjectTypeApplication {
		switch p.ApplicationStatus {
		case ApplicationStatusOnline, ApplicationStatusStarting:
			availability = AvailabilityOnline
		default:
			availability = AvailabilityOffline
		}
	}
	if p.Publication.Availability != availability {
		p.Publication.Availability = availability
		changed = true
	}

	seenIDs := make(map[string]struct{}, len(p.Images)+1)
	images := make([]ProjectImage, 0, len(p.Images)+1)
	appendImage := func(image ProjectImage) {
		image.Path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(image.Path), "/"))
		image.Title = strings.TrimSpace(image.Title)
		if image.Title == "" {
			image.Title = "untitled"
			changed = true
		}
		image.Description = strings.TrimSpace(image.Description)
		image.Date = strings.TrimSpace(image.Date)
		image.AltText = strings.TrimSpace(image.AltText)
		image.CapturedAt = strings.TrimSpace(image.CapturedAt)
		image.Camera = strings.TrimSpace(image.Camera)
		image.Lens = strings.TrimSpace(image.Lens)
		image.Exposure = strings.TrimSpace(image.Exposure)
		image.ISO = strings.TrimSpace(image.ISO)
		image.PosterPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(image.PosterPath), "/"))
		if image.Path == "" {
			return
		}
		if image.ID == "" {
			image.ID = imageIDForPath(image.Path)
		}
		baseID := image.ID
		for suffix := 2; ; suffix++ {
			if _, exists := seenIDs[image.ID]; !exists {
				break
			}
			image.ID = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		seenIDs[image.ID] = struct{}{}
		if image.FocalX <= 0 || image.FocalX > 100 {
			image.FocalX = 50
		}
		if image.FocalY <= 0 || image.FocalY > 100 {
			image.FocalY = 50
		}
		image.ArticleLayout = strings.ToLower(strings.TrimSpace(image.ArticleLayout))
		switch image.ArticleLayout {
		case "left", "right", "wide", "full", "center":
		default:
			image.ArticleLayout = "center"
		}
		if image.ProcessingStatus == "" {
			image.ProcessingStatus = "ready"
		}
		for derivativeIndex := range image.Derivatives {
			image.Derivatives[derivativeIndex].Path = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(image.Derivatives[derivativeIndex].Path), "/"))
		}
		images = append(images, image)
	}
	for _, image := range p.Images {
		appendImage(image)
	}
	if !equalProjectImages(images, p.Images) {
		p.Images = images
		changed = true
	}
	first := ""
	if len(images) > 0 {
		first = images[0].Path
	}
	p.ThumbnailPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(p.ThumbnailPath), "/"))
	if p.ThumbnailPath == "" && first != "" {
		p.ThumbnailPath = first
		changed = true
	}
	p.ThumbnailImageID = strings.TrimSpace(p.ThumbnailImageID)
	thumbnailIDValid := false
	for _, image := range images {
		if p.ThumbnailImageID != "" && image.ID == p.ThumbnailImageID {
			p.ThumbnailPath = image.Path
			thumbnailIDValid = true
			break
		}
	}
	if !thumbnailIDValid {
		p.ThumbnailImageID = ""
		for _, image := range images {
			if image.Path == p.ThumbnailPath {
				p.ThumbnailImageID = image.ID
				break
			}
		}
	}
	assets := make([]ProjectAsset, 0, len(p.Assets))
	seenAssetIDs := map[string]struct{}{}
	for _, asset := range p.Assets {
		asset.Normalize()
		if asset.Path == "" {
			continue
		}
		if asset.ID == "" {
			asset.ID = strings.ToLower(imageIDForPath(asset.Path))
		}
		baseID := asset.ID
		for suffix := 2; ; suffix++ {
			if _, exists := seenAssetIDs[asset.ID]; !exists {
				break
			}
			asset.ID = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		seenAssetIDs[asset.ID] = struct{}{}
		assets = append(assets, asset)
	}
	if !reflect.DeepEqual(assets, p.Assets) {
		p.Assets = assets
		changed = true
	}
	p.RelatedProjectIDs = uniqueInt64s(p.RelatedProjectIDs, p.ID)
	return changed
}

func uniqueInt64s(items []int64, excluded int64) []int64 {
	seen := map[int64]struct{}{}
	out := make([]int64, 0, len(items))
	for _, item := range items {
		if item <= 0 || item == excluded {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func equalProjectImages(a, b []ProjectImage) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func Slugify(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastHyphen := false
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastHyphen = false
		} else if b.Len() > 0 && !lastHyphen {
			b.WriteByte('-')
			lastHyphen = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func ValidateSlug(slug string) error {
	if slug == "" {
		return nil
	}
	if len(slug) > 100 || !slugPattern.MatchString(slug) {
		return errors.New("slug must contain lowercase letters, numbers, and hyphens only")
	}
	if !slugLetterPattern.MatchString(slug) {
		return errors.New("slug must include at least one letter")
	}
	if _, reserved := reservedSlugs[slug]; reserved {
		return errors.New("slug is reserved")
	}
	return nil
}

type ContactLink struct {
	Label  string `json:"label"`
	URL    string `json:"url"`
	NewTab bool   `json:"new_tab,omitempty"`
}

type AboutImageMetadata struct {
	Title       string `json:"title,omitempty"`
	Date        string `json:"date,omitempty"`
	Description string `json:"description,omitempty"`
	AltText     string `json:"alt_text,omitempty"`
}

const (
	AboutImageSizeSmall  = "small"
	AboutImageSizeMedium = "medium"
	AboutImageSizeLarge  = "large"
	AboutImageSizeFull   = "full"
)

func NormalizeAboutImageDisplaySize(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case AboutImageSizeSmall:
		return AboutImageSizeSmall
	case AboutImageSizeMedium:
		return AboutImageSizeMedium
	case AboutImageSizeFull:
		return AboutImageSizeFull
	default:
		return AboutImageSizeLarge
	}
}

type AboutPage struct {
	Text                  string             `json:"text"`
	Visibility            string             `json:"visibility,omitempty"`
	ImagePath             string             `json:"image_path,omitempty"`
	ImageMetadata         AboutImageMetadata `json:"image_metadata,omitempty"`
	ImageDisplaySize      string             `json:"image_display_size,omitempty"`
	ContactLinks          []ContactLink      `json:"contact_links,omitempty"`
	DraftText             string             `json:"draft_text,omitempty"`
	DraftVisibility       string             `json:"draft_visibility,omitempty"`
	DraftImagePath        string             `json:"draft_image_path,omitempty"`
	DraftImageMetadata    AboutImageMetadata `json:"draft_image_metadata,omitempty"`
	DraftImageDisplaySize string             `json:"draft_image_display_size,omitempty"`
	DraftLinks            []ContactLink      `json:"draft_links,omitempty"`
	PublishedAt           time.Time          `json:"published_at,omitempty"`
	UpdatedAt             time.Time          `json:"updated_at,omitempty"`
}

type PublicAboutPage struct {
	Text             string              `json:"text"`
	Visibility       string              `json:"visibility"`
	ImageURL         string              `json:"image_url,omitempty"`
	Image            *PublicProjectImage `json:"image,omitempty"`
	ImageDisplaySize string              `json:"image_display_size"`
	ContactLinks     []ContactLink       `json:"contact_links,omitempty"`
	PublishedAt      time.Time           `json:"published_at,omitempty"`
	UpdatedAt        time.Time           `json:"updated_at,omitempty"`
}

func NormalizeAboutVisibility(value string) string {
	return normalizeVisibility(value)
}

func (a AboutPage) Public() PublicAboutPage {
	imageURL := publicUploadURL(a.ImagePath)
	var image *PublicProjectImage
	if imageURL != "" {
		alt := strings.TrimSpace(a.ImageMetadata.AltText)
		if alt == "" {
			alt = strings.TrimSpace(a.ImageMetadata.Title)
		}
		if alt == "" {
			alt = "About image"
		}
		title := strings.TrimSpace(a.ImageMetadata.Title)
		if title == "" {
			title = "untitled"
		}
		image = &PublicProjectImage{
			ID: "about", URL: imageURL, Title: title,
			Date: strings.TrimSpace(a.ImageMetadata.Date), Description: strings.TrimSpace(a.ImageMetadata.Description),
			AltText: alt, FocalX: 50, FocalY: 50, DeepLink: "/about/#image-about",
		}
	}
	return PublicAboutPage{
		Text: a.Text, Visibility: NormalizeAboutVisibility(a.Visibility), ImageURL: imageURL, Image: image, ImageDisplaySize: NormalizeAboutImageDisplaySize(a.ImageDisplaySize),
		ContactLinks: append([]ContactLink(nil), a.ContactLinks...), PublishedAt: a.PublishedAt, UpdatedAt: a.UpdatedAt,
	}
}
