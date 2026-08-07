package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrUsernameTaken = errors.New("username taken")
	ErrSlugTaken     = errors.New("slug taken")
	ErrSetupClosed   = errors.New("initial setup is closed")
)

const (
	ProjectTypeArticle     = "Article"
	ProjectTypeCollection  = "Collection"
	ProjectTypeArtifact    = "Artifact"
	ProjectStatusDraft     = "Draft"
	ProjectStatusPublished = "Published"
	ProjectStatusUnlisted  = "Unlisted"
	ProjectStatusScheduled = "Scheduled"
	ProjectStatusArchived  = "Archived"

	CollectionViewSlideshow    = "Slideshow"
	CollectionViewVertical     = "Vertical"
	CollectionViewGrid         = "Grid"
	CollectionViewContactSheet = "ContactSheet"
	CollectionViewInterspersed = "Interspersed"

	ReadingModePaged      = "Paged"
	ReadingModeContinuous = "Continuous"

	ArtifactLayoutSideBySide = "SideBySide"
	ArtifactLayoutStacked    = "Stacked"

	ArtifactSubtypeImage = "image"
	ArtifactSubtypeAudio = "audio"
	ArtifactSubtypeFile  = "file"
)

var (
	slugPattern       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	slugLetterPattern = regexp.MustCompile(`[a-z]`)
)

var reservedSlugs = map[string]struct{}{
	"new": {}, "edit": {}, "about": {}, "account": {}, "archive": {}, "projects": {}, "drafts": {}, "flowers": {}, "house": {}, "index": {}, "internal-topology": {}, "project-id": {},
	"login": {}, "register": {}, "reset-password": {}, "user": {}, "api": {}, "uploads": {},
}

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
	Path             string            `json:"path"`
	Title            string            `json:"title,omitempty"`
	Description      string            `json:"description,omitempty"`
	Date             string            `json:"date,omitempty"`
	AltText          string            `json:"alt_text,omitempty"`
	FocalX           float64           `json:"focal_x,omitempty"`
	FocalY           float64           `json:"focal_y,omitempty"`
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
	ID                    int64               `json:"id"`
	ResourceName          string              `json:"resource_name,omitempty"`
	Slug                  string              `json:"slug,omitempty"`
	SlugHistory           []string            `json:"slug_history,omitempty"`
	Title                 string              `json:"title"`
	DateYear              string              `json:"date_year"`
	Description           string              `json:"description"`
	Text                  string              `json:"text"`
	Type                  string              `json:"type,omitempty"`
	Status                string              `json:"status,omitempty"`
	PublishAt             time.Time           `json:"publish_at,omitempty"`
	SortOrder             int                 `json:"sort_order,omitempty"`
	Group                 string              `json:"group,omitempty"`
	CollectionView        string              `json:"collection_view,omitempty"`
	ReadingMode           string              `json:"reading_mode,omitempty"`
	ArtifactLayout        string              `json:"artifact_layout,omitempty"`
	ArtifactSubtype       string              `json:"artifact_subtype,omitempty"`
	HideArtifactImageInfo bool                `json:"hide_artifact_image_info,omitempty"`
	HideBacklinks         bool                `json:"hide_backlinks,omitempty"`
	ParentProjectID       int64               `json:"parent_project_id,omitempty"`
	PreviousProjectID     int64               `json:"previous_project_id,omitempty"`
	NextProjectID         int64               `json:"next_project_id,omitempty"`
	RelatedProjectIDs     []int64             `json:"related_project_ids,omitempty"`
	Images                []ProjectImage      `json:"images,omitempty"`
	Assets                []ProjectAsset      `json:"assets,omitempty"`
	PublishedVersion      *ProjectPublication `json:"published_version,omitempty"`
	WorkingCopy           bool                `json:"working_copy,omitempty"`
	ThumbnailPath         string              `json:"thumbnail_path,omitempty"`
	ThumbnailImageID      string              `json:"thumbnail_image_id,omitempty"`
	PasswordHash          string              `json:"password_hash,omitempty"`
	PasswordHint          string              `json:"password_hint,omitempty"`
	ImagePath             string              `json:"image_path,omitempty"`  // legacy compatibility
	ImagePaths            []string            `json:"image_paths,omitempty"` // legacy compatibility
	CreatedAt             time.Time           `json:"created_at"`
	UpdatedAt             time.Time           `json:"updated_at"`
}

type PublicProject struct {
	ID                    int64                `json:"id"`
	ResourceName          string               `json:"resource_name"`
	Slug                  string               `json:"slug,omitempty"`
	SlugHistory           []string             `json:"slug_history,omitempty"`
	Title                 string               `json:"title"`
	DateYear              string               `json:"date_year"`
	Description           string               `json:"description"`
	Text                  string               `json:"text"`
	Type                  string               `json:"type"`
	Status                string               `json:"status"`
	PublishAt             time.Time            `json:"publish_at,omitempty"`
	SortOrder             int                  `json:"sort_order,omitempty"`
	Group                 string               `json:"group,omitempty"`
	CollectionView        string               `json:"collection_view"`
	ReadingMode           string               `json:"reading_mode"`
	ArtifactLayout        string               `json:"artifact_layout"`
	ArtifactSubtype       string               `json:"artifact_subtype"`
	ShowArtifactImageInfo bool                 `json:"show_artifact_image_info"`
	ShowBacklinks         bool                 `json:"show_backlinks"`
	ParentProjectID       int64                `json:"parent_project_id,omitempty"`
	PreviousProjectID     int64                `json:"previous_project_id,omitempty"`
	NextProjectID         int64                `json:"next_project_id,omitempty"`
	RelatedProjectIDs     []int64              `json:"related_project_ids,omitempty"`
	URLHistory            []string             `json:"url_history,omitempty"`
	PasswordProtected     bool                 `json:"password_protected,omitempty"`
	PasswordHint          string               `json:"password_hint,omitempty"`
	LinkURL               string               `json:"link_url"`
	EditURL               string               `json:"edit_url"`
	ImageURL              string               `json:"image_url"`
	ThumbnailURL          string               `json:"thumbnail_url"`
	ThumbnailImage        *PublicProjectImage  `json:"thumbnail_image,omitempty"`
	ImageURLs             []string             `json:"image_urls"`
	Images                []PublicProjectImage `json:"images"`
	Assets                []PublicProjectAsset `json:"assets,omitempty"`
	WorkingChanges        bool                 `json:"working_changes,omitempty"`
	CreatedAt             time.Time            `json:"created_at"`
	UpdatedAt             time.Time            `json:"updated_at"`
}

func (p Project) ResourceKey() string {
	if strings.TrimSpace(p.Slug) != "" {
		return p.Slug
	}
	if strings.TrimSpace(p.ResourceName) != "" {
		return p.ResourceName
	}
	return strconv.FormatInt(p.ID, 10)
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
			AltText: image.AltText, FocalX: image.FocalX, FocalY: image.FocalY, Width: image.Width, Height: image.Height,
			SizeBytes: image.SizeBytes, ProcessingStatus: image.ProcessingStatus, SHA256: image.SHA256,
			ColorProfile: image.ColorProfile, CapturedAt: image.CapturedAt, Camera: image.Camera, Lens: image.Lens, Exposure: image.Exposure, ISO: image.ISO, Sources: sources, SrcSet: srcset,
			DeepLink: "/projects/" + key + "#image-" + image.ID, Animated: image.Animated, FrameCount: image.FrameCount, DurationMS: image.DurationMS, PosterURL: publicUploadURL(image.PosterPath),
		})
		imageURLs = append(imageURLs, url)
	}
	thumbnailURL := publicUploadURL(p.ThumbnailPath)
	if thumbnailURL == "" && len(imageURLs) > 0 {
		thumbnailURL = imageURLs[0]
	}
	var thumbnailImage *PublicProjectImage
	if thumbnailURL != "" {
		thumbnailImage = &PublicProjectImage{URL: thumbnailURL, ID: "thumbnail", DeepLink: "/projects/" + key}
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
		ID: p.ID, ResourceName: p.ResourceName, Slug: p.Slug, SlugHistory: append([]string(nil), p.SlugHistory...), Title: p.Title,
		DateYear: p.DateYear, Description: p.Description, Text: p.Text,
		Type: p.Type, Status: p.Status, PublishAt: p.PublishAt, SortOrder: p.SortOrder, Group: p.Group,
		CollectionView: p.CollectionView, ReadingMode: p.ReadingMode, ArtifactLayout: p.ArtifactLayout, ArtifactSubtype: p.ArtifactSubtype, ShowArtifactImageInfo: !p.HideArtifactImageInfo, ShowBacklinks: !p.HideBacklinks, ParentProjectID: p.ParentProjectID, PreviousProjectID: p.PreviousProjectID,
		NextProjectID: p.NextProjectID, RelatedProjectIDs: append([]int64(nil), p.RelatedProjectIDs...),
		URLHistory: append([]string(nil), p.SlugHistory...), PasswordProtected: strings.TrimSpace(p.PasswordHash) != "",
		PasswordHint: p.PasswordHint,
		LinkURL:      "/projects/" + key, EditURL: "/projects/" + key + "/edit", ImageURL: thumbnailURL,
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
	if p.Type != ProjectTypeArticle && p.Type != ProjectTypeCollection && p.Type != ProjectTypeArtifact {
		p.Type = ProjectTypeArticle
		changed = true
	}
	validStatus := p.Status == ProjectStatusDraft || p.Status == ProjectStatusPublished || p.Status == ProjectStatusUnlisted || p.Status == ProjectStatusScheduled || p.Status == ProjectStatusArchived
	if !validStatus {
		p.Status = ProjectStatusPublished
		changed = true
	}
	validView := p.CollectionView == CollectionViewSlideshow || p.CollectionView == CollectionViewVertical || p.CollectionView == CollectionViewGrid || p.CollectionView == CollectionViewContactSheet || p.CollectionView == CollectionViewInterspersed
	if !validView {
		p.CollectionView = CollectionViewSlideshow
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
	p.Group = strings.TrimSpace(p.Group)

	seenIDs := make(map[string]struct{}, len(p.Images)+len(p.ImagePaths)+1)
	images := make([]ProjectImage, 0, len(p.Images)+len(p.ImagePaths)+1)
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
	if len(p.Images) == 0 {
		appendImage(ProjectImage{Path: p.ImagePath})
		for _, imagePath := range p.ImagePaths {
			appendImage(ProjectImage{Path: imagePath})
		}
	}
	if !equalProjectImages(images, p.Images) {
		p.Images = images
		changed = true
	}
	paths := make([]string, 0, len(images))
	for _, image := range images {
		paths = append(paths, image.Path)
	}
	if !equalStrings(paths, p.ImagePaths) {
		p.ImagePaths = paths
		changed = true
	}
	first := ""
	if len(paths) > 0 {
		first = paths[0]
	}
	if p.ImagePath != first {
		p.ImagePath = first
		changed = true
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
	ImagePath             string             `json:"image_path,omitempty"`
	ImageMetadata         AboutImageMetadata `json:"image_metadata,omitempty"`
	ImageDisplaySize      string             `json:"image_display_size,omitempty"`
	ContactLinks          []ContactLink      `json:"contact_links,omitempty"`
	DraftText             string             `json:"draft_text,omitempty"`
	DraftImagePath        string             `json:"draft_image_path,omitempty"`
	DraftImageMetadata    AboutImageMetadata `json:"draft_image_metadata,omitempty"`
	DraftImageDisplaySize string             `json:"draft_image_display_size,omitempty"`
	DraftLinks            []ContactLink      `json:"draft_links,omitempty"`
	PublishedAt           time.Time          `json:"published_at,omitempty"`
	UpdatedAt             time.Time          `json:"updated_at,omitempty"`
}

type PublicAboutPage struct {
	Text             string              `json:"text"`
	ImageURL         string              `json:"image_url,omitempty"`
	Image            *PublicProjectImage `json:"image,omitempty"`
	ImageDisplaySize string              `json:"image_display_size"`
	ContactLinks     []ContactLink       `json:"contact_links,omitempty"`
	PublishedAt      time.Time           `json:"published_at,omitempty"`
	UpdatedAt        time.Time           `json:"updated_at,omitempty"`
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
		Text: a.Text, ImageURL: imageURL, Image: image, ImageDisplaySize: NormalizeAboutImageDisplaySize(a.ImageDisplaySize),
		ContactLinks: append([]ContactLink(nil), a.ContactLinks...), PublishedAt: a.PublishedAt, UpdatedAt: a.UpdatedAt,
	}
}

type database struct {
	NextUserID                 int64                    `json:"next_user_id"`
	NextProjectID              int64                    `json:"next_project_id"`
	NextRevisionID             int64                    `json:"next_revision_id"`
	NextAboutRevisionID        int64                    `json:"next_about_revision_id"`
	NextMediaID                int64                    `json:"next_media_id"`
	NextExhibitionID           int64                    `json:"next_exhibition_id"`
	NextReviewLinkID           int64                    `json:"next_review_link_id"`
	NextAuditID                int64                    `json:"next_audit_id"`
	NextListeningPublicationID int64                    `json:"next_listening_publication_id"`
	NextMOTDID                 int64                    `json:"next_motd_id"`
	Users                      []User                   `json:"users"`
	Projects                   []Project                `json:"projects"`
	ProjectRevisions           []ProjectRevision        `json:"project_revisions,omitempty"`
	AboutRevisions             []AboutRevision          `json:"about_revisions,omitempty"`
	MediaAssets                []MediaAsset             `json:"media_assets,omitempty"`
	Exhibitions                []Exhibition             `json:"exhibitions,omitempty"`
	ReviewLinks                []ReviewLink             `json:"review_links,omitempty"`
	AuditLog                   []AuditEntry             `json:"audit_log,omitempty"`
	SiteSettings               SiteSettings             `json:"site_settings,omitempty"`
	HouseNodeSettings          []HouseNodeSetting       `json:"house_node_settings,omitempty"`
	HouseEdgeSettings          []HouseEdgeSetting       `json:"house_edge_settings,omitempty"`
	HouseOrbitGlobals          HouseOrbitGlobalSettings `json:"house_orbit_globals,omitempty"`
	HouseOrbitSettings         []HouseOrbitSetting      `json:"house_orbit_settings,omitempty"`
	LastFMSettings             LastFMSettings           `json:"lastfm_settings,omitempty"`
	ListeningPublished         *ListeningPublication    `json:"listening_published,omitempty"`
	ListeningVisible           bool                     `json:"listening_visible,omitempty"`
	ListeningHistory           []ListeningPublication   `json:"listening_history,omitempty"`
	TransmissionMode           string                   `json:"transmission_mode,omitempty"`
	WeeklyShowcase             []ListeningTrack         `json:"weekly_showcase,omitempty"`
	WeeklyShowcaseFrom         time.Time                `json:"weekly_showcase_from,omitempty"`
	WeeklyShowcaseTo           time.Time                `json:"weekly_showcase_to,omitempty"`
	WeeklyShowcaseSavedAt      time.Time                `json:"weekly_showcase_saved_at,omitempty"`
	TransmissionMOTDs          []TransmissionMOTD       `json:"transmission_motds,omitempty"`
	ScrollLaboratory           ScrollLaboratorySettings `json:"scroll_laboratory,omitempty"`
	LastRestoreRehearsal       RestoreRehearsal         `json:"last_restore_rehearsal,omitempty"`
	About                      AboutPage                `json:"about"`
}

type Store struct {
	mu       sync.RWMutex
	path     string
	sqlite   *sqliteState
	database database
}

func defaultDatabase() database {
	return database{
		NextUserID: 1, NextProjectID: 1, NextRevisionID: 1, NextAboutRevisionID: 1,
		NextMediaID: 1, NextExhibitionID: 1, NextReviewLinkID: 1, NextAuditID: 1, NextListeningPublicationID: 1, NextMOTDID: 1,
		TransmissionMode: "hidden", ScrollLaboratory: DefaultScrollLaboratorySettings(),
		About: AboutPage{
			Text:      "flowerpress is a quiet space for things observed, felt, and remembered.",
			DraftText: "flowerpress is a quiet space for things observed, felt, and remembered.",
		},
	}
}

// Open loads the application state from SQLite. A legacy JSON path is accepted so
// existing installations and older tests migrate without a separate command.
func Open(path string) (*Store, error) {
	path = filepath.Clean(path)
	legacyPath := ""
	if strings.EqualFold(filepath.Ext(path), ".json") {
		legacyPath = path
		path = strings.TrimSuffix(path, filepath.Ext(path)) + ".sqlite"
	} else if strings.EqualFold(filepath.Ext(path), ".sqlite") {
		legacyPath = filepath.Join(filepath.Dir(path), "database.json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	db, err := openSQLiteState(path)
	if err != nil {
		return nil, err
	}
	s := &Store{path: path, sqlite: db, database: defaultDatabase()}
	contents, err := db.load()
	migratedLegacy := false
	if err != nil {
		_ = db.close()
		return nil, err
	}
	if len(contents) == 0 && legacyPath != "" {
		legacyContents, readErr := os.ReadFile(legacyPath)
		if readErr == nil && len(legacyContents) > 0 {
			contents = legacyContents
			migratedLegacy = true
		}
	}
	if len(contents) > 0 {
		if err := json.Unmarshal(contents, &s.database); err != nil {
			_ = db.close()
			return nil, fmt.Errorf("decode database state: %w", err)
		}
	}
	changed := s.repairAndNormalize()
	if len(contents) == 0 || changed {
		if err := s.saveLocked(); err != nil {
			_ = db.close()
			return nil, err
		}
	}
	if migratedLegacy {
		_ = os.Rename(legacyPath, legacyPath+".migrated")
	}
	return s, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sqlite.close()
}

func (s *Store) DatabasePath() string { return s.path }

func (s *Store) IntegrityCheck() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sqlite.quickCheck()
}

func (s *Store) Backup(destination string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sqlite.backup(destination)
}

func (s *Store) UserCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.database.Users)
}

func (s *Store) repairAndNormalize() bool {
	changed := false
	for i := range s.database.Users {
		u := &s.database.Users[i]
		if u.ID >= s.database.NextUserID {
			s.database.NextUserID = u.ID + 1
			changed = true
		}
		if u.SessionVersion < 1 {
			u.SessionVersion = 1
			changed = true
		}
	}
	usedRoutes := map[string]int64{}
	for i := range s.database.Projects {
		p := &s.database.Projects[i]
		for _, route := range append([]string{strings.TrimSpace(p.Slug)}, p.SlugHistory...) {
			if route != "" {
				if _, exists := usedRoutes[route]; !exists {
					usedRoutes[route] = p.ID
				}
			}
		}
	}
	for i := range s.database.Projects {
		p := &s.database.Projects[i]
		if p.ID >= s.database.NextProjectID {
			s.database.NextProjectID = p.ID + 1
			changed = true
		}
		if p.normalize() {
			changed = true
		}
		if p.Slug != "" && ValidateSlug(p.Slug) != nil {
			p.Slug = ""
			changed = true
		}
		base := strings.TrimSpace(p.ResourceName)
		if base == "" || ValidateSlug(base) != nil {
			base = defaultResourceBase(p.Title, p.ID)
		}
		resourceName := uniqueRouteName(base, p.ID, usedRoutes)
		if p.ResourceName != resourceName {
			p.ResourceName = resourceName
			changed = true
		}
		usedRoutes[resourceName] = p.ID
	}
	for _, revision := range s.database.ProjectRevisions {
		if revision.ID >= s.database.NextRevisionID {
			s.database.NextRevisionID = revision.ID + 1
			changed = true
		}
	}
	for _, revision := range s.database.AboutRevisions {
		if revision.ID >= s.database.NextAboutRevisionID {
			s.database.NextAboutRevisionID = revision.ID + 1
			changed = true
		}
	}
	for _, asset := range s.database.MediaAssets {
		if asset.ID >= s.database.NextMediaID {
			s.database.NextMediaID = asset.ID + 1
			changed = true
		}
	}
	for _, exhibition := range s.database.Exhibitions {
		if exhibition.ID >= s.database.NextExhibitionID {
			s.database.NextExhibitionID = exhibition.ID + 1
			changed = true
		}
	}
	for _, link := range s.database.ReviewLinks {
		if link.ID >= s.database.NextReviewLinkID {
			s.database.NextReviewLinkID = link.ID + 1
			changed = true
		}
	}
	for _, entry := range s.database.AuditLog {
		if entry.ID >= s.database.NextAuditID {
			s.database.NextAuditID = entry.ID + 1
			changed = true
		}
	}
	for _, publication := range s.database.ListeningHistory {
		if publication.ID >= s.database.NextListeningPublicationID {
			s.database.NextListeningPublicationID = publication.ID + 1
			changed = true
		}
	}
	if s.database.ListeningPublished != nil && s.database.ListeningPublished.ID >= s.database.NextListeningPublicationID {
		s.database.NextListeningPublicationID = s.database.ListeningPublished.ID + 1
		changed = true
	}
	if s.database.NextUserID < 1 {
		s.database.NextUserID = 1
		changed = true
	}
	if s.database.NextProjectID < 1 {
		s.database.NextProjectID = 1
		changed = true
	}
	if s.database.NextRevisionID < 1 {
		s.database.NextRevisionID = 1
		changed = true
	}
	if s.database.NextAboutRevisionID < 1 {
		s.database.NextAboutRevisionID = 1
		changed = true
	}
	if s.database.NextMediaID < 1 {
		s.database.NextMediaID = 1
		changed = true
	}
	if s.database.NextExhibitionID < 1 {
		s.database.NextExhibitionID = 1
		changed = true
	}
	if s.database.NextReviewLinkID < 1 {
		s.database.NextReviewLinkID = 1
		changed = true
	}
	if s.database.NextAuditID < 1 {
		s.database.NextAuditID = 1
		changed = true
	}
	if s.database.NextListeningPublicationID < 1 {
		s.database.NextListeningPublicationID = 1
		changed = true
	}
	if len(s.database.ListeningHistory) > maxListeningHistory {
		s.database.ListeningHistory = append([]ListeningPublication(nil), s.database.ListeningHistory[:maxListeningHistory]...)
		changed = true
	}
	if s.database.ListeningPublished == nil && s.database.ListeningVisible {
		s.database.ListeningVisible = false
		changed = true
	}
	if s.ensureMediaAssetsLocked() {
		changed = true
	}
	return changed
}

func defaultResourceBase(title string, id int64) string {
	base := Slugify(title)
	if base != "" && ValidateSlug(base) == nil {
		return base
	}
	return fmt.Sprintf("project-%d", id)
}

func uniqueRouteName(base string, ownerID int64, used map[string]int64) string {
	if base == "" || ValidateSlug(base) != nil {
		base = fmt.Sprintf("project-%d", ownerID)
	}
	candidate := base
	for suffix := 2; ; suffix++ {
		owner, inUse := used[candidate]
		if !inUse || owner == ownerID {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, suffix)
	}
}

func (s *Store) CreateInitialUser(username, passwordHash, recoveryHash string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.database.Users) > 0 {
		return User{}, ErrSetupClosed
	}
	now := time.Now().UTC()
	u := User{ID: s.database.NextUserID, Username: username, PasswordHash: passwordHash, RecoveryKeyHash: recoveryHash, SessionVersion: 1, CreatedAt: now, UpdatedAt: now}
	s.database.NextUserID++
	s.database.Users = append(s.database.Users, u)
	if err := s.saveLocked(); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Store) CreateUser(username, passwordHash, recoveryHash string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.database.Users {
		if strings.EqualFold(u.Username, username) {
			return User{}, ErrUsernameTaken
		}
	}
	now := time.Now().UTC()
	u := User{ID: s.database.NextUserID, Username: username, PasswordHash: passwordHash, RecoveryKeyHash: recoveryHash, SessionVersion: 1, CreatedAt: now, UpdatedAt: now}
	s.database.NextUserID++
	s.database.Users = append(s.database.Users, u)
	if err := s.saveLocked(); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Store) UserByUsername(username string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.database.Users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}
func (s *Store) UserByID(id int64) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.database.Users {
		if u.ID == id {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (s *Store) UpdateUsername(id int64, username string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.database.Users {
		if u.ID != id && strings.EqualFold(u.Username, username) {
			return User{}, ErrUsernameTaken
		}
	}
	for i := range s.database.Users {
		if s.database.Users[i].ID == id {
			s.database.Users[i].Username = username
			s.database.Users[i].UpdatedAt = time.Now().UTC()
			if err := s.saveLocked(); err != nil {
				return User{}, err
			}
			return s.database.Users[i], nil
		}
	}
	return User{}, ErrNotFound
}

func (s *Store) FirstUser() (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.database.Users) == 0 {
		return User{}, ErrNotFound
	}
	return s.database.Users[0], nil
}

func (s *Store) UpdateAvatarPath(id int64, avatarPath string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	avatarPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(avatarPath), "/"))
	for i := range s.database.Users {
		if s.database.Users[i].ID != id {
			continue
		}
		s.database.Users[i].AvatarPath = avatarPath
		s.database.Users[i].UpdatedAt = time.Now().UTC()
		if err := s.saveLocked(); err != nil {
			return User{}, err
		}
		return s.database.Users[i], nil
	}
	return User{}, ErrNotFound
}

func (s *Store) UpdatePasswordRecovery(id int64, passwordHash, recoveryHash string, invalidateSessions bool) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.database.Users {
		if s.database.Users[i].ID == id {
			u := &s.database.Users[i]
			if passwordHash != "" {
				u.PasswordHash = passwordHash
			}
			if recoveryHash != "" {
				u.RecoveryKeyHash = recoveryHash
			}
			if invalidateSessions {
				u.SessionVersion++
			}
			u.UpdatedAt = time.Now().UTC()
			if err := s.saveLocked(); err != nil {
				return User{}, err
			}
			return *u, nil
		}
	}
	return User{}, ErrNotFound
}

func (s *Store) DeleteUser(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, u := range s.database.Users {
		if u.ID == id {
			s.database.Users = append(s.database.Users[:i], s.database.Users[i+1:]...)
			return s.saveLocked()
		}
	}
	return ErrNotFound
}

func (s *Store) routeInUse(route string, exceptID int64) bool {
	if strings.TrimSpace(route) == "" {
		return false
	}
	for _, p := range s.database.Projects {
		if p.ID == exceptID {
			continue
		}
		if p.ResourceName == route || p.Slug == route {
			return true
		}
		for _, old := range p.SlugHistory {
			if old == route {
				return true
			}
		}
	}
	return false
}

func (s *Store) CreateProject(project Project) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ValidateSlug(project.Slug); err != nil {
		return Project{}, err
	}
	if s.routeInUse(project.Slug, 0) {
		return Project{}, ErrSlugTaken
	}
	now := time.Now().UTC()
	project.ID = s.database.NextProjectID
	base := defaultResourceBase(project.Title, project.ID)
	used := make(map[string]int64)
	for _, existing := range s.database.Projects {
		used[existing.ResourceName] = existing.ID
		if existing.Slug != "" {
			used[existing.Slug] = existing.ID
		}
		for _, old := range existing.SlugHistory {
			used[old] = existing.ID
		}
	}
	if project.Slug != "" {
		used[project.Slug] = project.ID
	}
	project.ResourceName = uniqueRouteName(base, project.ID, used)
	project.normalize()
	if project.Status == ProjectStatusPublished {
		project.PublishedVersion = PublicationFromProject(project)
		project.WorkingCopy = false
	}
	project.CreatedAt = now
	project.UpdatedAt = now
	s.database.NextProjectID++
	s.database.Projects = append(s.database.Projects, project)
	if err := s.saveLocked(); err != nil {
		return Project{}, err
	}
	return project, nil
}

func (s *Store) UpdateProject(id int64, replacement Project) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ValidateSlug(replacement.Slug); err != nil {
		return Project{}, err
	}
	if s.routeInUse(replacement.Slug, id) {
		return Project{}, ErrSlugTaken
	}
	for i := range s.database.Projects {
		current := s.database.Projects[i]
		if current.ID != id {
			continue
		}
		s.appendProjectRevisionLocked(current, "saved")
		replacement.ID = current.ID
		used := make(map[string]int64)
		for _, existing := range s.database.Projects {
			if existing.ID == id {
				continue
			}
			used[existing.ResourceName] = existing.ID
			if existing.Slug != "" {
				used[existing.Slug] = existing.ID
			}
			for _, old := range existing.SlugHistory {
				used[old] = existing.ID
			}
		}
		if replacement.Slug != "" {
			used[replacement.Slug] = replacement.ID
		}
		replacement.ResourceName = uniqueRouteName(defaultResourceBase(replacement.Title, replacement.ID), replacement.ID, used)
		replacement.CreatedAt = current.CreatedAt
		replacement.UpdatedAt = time.Now().UTC()
		history := append([]string(nil), current.SlugHistory...)
		if replacement.Slug != current.Slug && current.Slug != "" {
			history = append(history, current.Slug)
		}
		if replacement.ResourceName != current.ResourceName && current.ResourceName != "" {
			history = append(history, current.ResourceName)
		}
		replacement.SlugHistory = uniqueStrings(history)
		activeRoutes := map[string]struct{}{replacement.ResourceName: {}}
		if replacement.Slug != "" {
			activeRoutes[replacement.Slug] = struct{}{}
		}
		filteredHistory := replacement.SlugHistory[:0]
		for _, route := range replacement.SlugHistory {
			if _, active := activeRoutes[route]; !active {
				filteredHistory = append(filteredHistory, route)
			}
		}
		replacement.SlugHistory = filteredHistory
		if replacement.Status == ProjectStatusPublished {
			replacement.PublishedVersion = PublicationFromProject(replacement)
			replacement.WorkingCopy = false
		} else if replacement.WorkingCopy && current.PublishedVersion != nil {
			replacement.PublishedVersion = current.PublishedVersion
		} else {
			replacement.PublishedVersion = nil
			replacement.WorkingCopy = false
		}
		replacement.normalize()
		s.database.Projects[i] = replacement
		if err := s.saveLocked(); err != nil {
			return Project{}, err
		}
		return replacement, nil
	}
	return Project{}, ErrNotFound
}

func uniqueStrings(items []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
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

func (s *Store) Projects(includeDraftsArgs ...bool) []Project {
	includePrivate := false
	if len(includeDraftsArgs) > 0 {
		includePrivate = includeDraftsArgs[0]
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	out := []Project{}
	for _, p := range s.database.Projects {
		p.normalize()
		if includePrivate || p.IsListed(now) {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, right := out[i], out[j]
		if left.SortOrder != right.SortOrder {
			if left.SortOrder == 0 {
				return false
			}
			if right.SortOrder == 0 {
				return true
			}
			return left.SortOrder < right.SortOrder
		}
		if left.Group != right.Group {
			return left.Group < right.Group
		}
		if left.CreatedAt.Equal(right.CreatedAt) {
			return left.ID > right.ID
		}
		return left.CreatedAt.After(right.CreatedAt)
	})
	return out
}

func (s *Store) ProjectByID(id int64) (Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.database.Projects {
		if p.ID == id {
			p.normalize()
			return p, nil
		}
	}
	return Project{}, ErrNotFound
}

func (s *Store) ProjectBySlug(slug string) (Project, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.database.Projects {
		if p.ResourceKey() == slug {
			p.normalize()
			return p, false, nil
		}
	}
	for _, p := range s.database.Projects {
		if p.ResourceName == slug {
			p.normalize()
			return p, true, nil
		}
	}
	for _, p := range s.database.Projects {
		for _, old := range p.SlugHistory {
			if old == slug {
				p.normalize()
				return p, true, nil
			}
		}
	}
	return Project{}, false, ErrNotFound
}

func (s *Store) DeleteProject(id int64) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.database.Projects {
		if p.ID == id {
			s.database.Projects = append(s.database.Projects[:i], s.database.Projects[i+1:]...)
			revisions := s.database.ProjectRevisions[:0]
			for _, revision := range s.database.ProjectRevisions {
				if revision.ProjectID != id {
					revisions = append(revisions, revision)
				}
			}
			s.database.ProjectRevisions = revisions
			if err := s.saveLocked(); err != nil {
				return Project{}, err
			}
			return p, nil
		}
	}
	return Project{}, ErrNotFound
}

func (s *Store) DeleteAllProjects() ([]Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]Project(nil), s.database.Projects...)
	s.database.Projects = nil
	s.database.ProjectRevisions = nil
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return old, nil
}

func (s *Store) About() AboutPage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a := s.database.About
	a.ContactLinks = append([]ContactLink(nil), a.ContactLinks...)
	a.DraftLinks = append([]ContactLink(nil), a.DraftLinks...)
	return a
}
func (s *Store) SaveAbout(about AboutPage) (AboutPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendAboutRevisionLocked(s.database.About, "saved")
	about.ImageMetadata.Title = strings.TrimSpace(about.ImageMetadata.Title)
	if strings.TrimSpace(about.ImagePath) != "" && about.ImageMetadata.Title == "" {
		about.ImageMetadata.Title = "untitled"
	}
	about.ImageDisplaySize = NormalizeAboutImageDisplaySize(about.ImageDisplaySize)
	about.ImageMetadata.Date = strings.TrimSpace(about.ImageMetadata.Date)
	about.ImageMetadata.Description = strings.TrimSpace(about.ImageMetadata.Description)
	about.ImageMetadata.AltText = strings.TrimSpace(about.ImageMetadata.AltText)
	about.DraftImageMetadata.Title = strings.TrimSpace(about.DraftImageMetadata.Title)
	if strings.TrimSpace(about.DraftImagePath) != "" && about.DraftImageMetadata.Title == "" {
		about.DraftImageMetadata.Title = "untitled"
	}
	about.DraftImageDisplaySize = NormalizeAboutImageDisplaySize(about.DraftImageDisplaySize)
	about.DraftImageMetadata.Date = strings.TrimSpace(about.DraftImageMetadata.Date)
	about.DraftImageMetadata.Description = strings.TrimSpace(about.DraftImageMetadata.Description)
	about.DraftImageMetadata.AltText = strings.TrimSpace(about.DraftImageMetadata.AltText)
	if strings.TrimSpace(about.ImagePath) == "" {
		about.ImageMetadata = AboutImageMetadata{}
	}
	if strings.TrimSpace(about.DraftImagePath) == "" {
		about.DraftImageMetadata = AboutImageMetadata{}
	}
	about.UpdatedAt = time.Now().UTC()
	s.database.About = about
	if err := s.saveLocked(); err != nil {
		return AboutPage{}, err
	}
	return about, nil
}

func (s *Store) saveLocked() error {
	contents, err := json.Marshal(s.database)
	if err != nil {
		return fmt.Errorf("encode database state: %w", err)
	}
	if err := s.sqlite.save(contents); err != nil {
		return fmt.Errorf("persist database state: %w", err)
	}
	return nil
}

func publicUploadURL(relative string) string {
	relative = filepath.ToSlash(strings.TrimSpace(relative))
	relative = strings.TrimPrefix(relative, "/")
	if relative == "" {
		return ""
	}
	return "/uploads/" + relative
}
