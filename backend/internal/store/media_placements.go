package store

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const MediaPlacementRoleProjectImage = "project_image"

// MediaPlacement is the relational identity of a contextual media use. The
// ProjectImage API model remains the presentation envelope, while MediaID is
// the durable link to the stored MediaAsset.
type MediaPlacement struct {
	ID                  string  `json:"id"`
	ContainerResourceID string  `json:"container_resource_id"`
	MediaID             int64   `json:"media_id"`
	Role                string  `json:"role"`
	Position            int     `json:"position"`
	Title               string  `json:"title,omitempty"`
	Description         string  `json:"description,omitempty"`
	Date                string  `json:"date,omitempty"`
	AltText             string  `json:"alt_text,omitempty"`
	FocalX              float64 `json:"focal_x,omitempty"`
	FocalY              float64 `json:"focal_y,omitempty"`
	ArticleLayout       string  `json:"article_layout,omitempty"`
	CapturedAt          string  `json:"captured_at,omitempty"`
	Camera              string  `json:"camera,omitempty"`
	Lens                string  `json:"lens,omitempty"`
	Exposure            string  `json:"exposure,omitempty"`
	ISO                 string  `json:"iso,omitempty"`
}

func mediaAssetMaps(db database) (map[int64]MediaAsset, map[string]MediaAsset) {
	byID := make(map[int64]MediaAsset, len(db.MediaAssets))
	byPath := make(map[string]MediaAsset, len(db.MediaAssets))
	for _, asset := range db.MediaAssets {
		path := strings.TrimPrefix(strings.TrimSpace(asset.Path), "/")
		byID[asset.ID] = asset
		if path != "" {
			byPath[path] = asset
		}
	}
	return byID, byPath
}

func applyMediaAssetToProjectImage(image *ProjectImage, asset MediaAsset) {
	if image == nil {
		return
	}
	image.MediaID = asset.ID
	image.Path = strings.TrimPrefix(strings.TrimSpace(asset.Path), "/")
	image.Width = asset.Width
	image.Height = asset.Height
	image.SizeBytes = asset.SizeBytes
	image.ProcessingStatus = asset.ProcessingStatus
	image.SHA256 = asset.SHA256
	image.ColorProfile = asset.ColorProfile
	image.Derivatives = append([]ImageDerivative(nil), asset.Derivatives...)
	image.Animated = asset.Animated
	image.FrameCount = asset.FrameCount
	image.DurationMS = asset.DurationMS
	image.PosterPath = asset.PosterPath
}

// bindProjectImageMediaIDs makes MediaID authoritative when present and uses
// Path only as the migration/import bridge for older ProjectImage payloads.
func bindProjectImageMediaIDs(db *database) error {
	if db == nil {
		return nil
	}
	byID, byPath := mediaAssetMaps(*db)
	for projectIndex := range db.Projects {
		project := &db.Projects[projectIndex]
		for imageIndex := range project.Images {
			image := &project.Images[imageIndex]
			if image.MediaID > 0 {
				asset, ok := byID[image.MediaID]
				if !ok {
					return fmt.Errorf("project %d image %q references missing media asset %d", project.ID, image.ID, image.MediaID)
				}
				applyMediaAssetToProjectImage(image, asset)
				continue
			}
			path := strings.TrimPrefix(strings.TrimSpace(image.Path), "/")
			asset, ok := byPath[path]
			if !ok {
				return fmt.Errorf("project %d image %q has no media asset for path %q", project.ID, image.ID, path)
			}
			applyMediaAssetToProjectImage(image, asset)
		}
	}
	return nil
}

func mediaPlacementForProjectImage(project Project, image ProjectImage, position int) MediaPlacement {
	return MediaPlacement{
		ID: image.ID, ContainerResourceID: project.ResourceID, MediaID: image.MediaID,
		Role: MediaPlacementRoleProjectImage, Position: position,
		Title: image.Title, Description: image.Description, Date: image.Date, AltText: image.AltText,
		FocalX: image.FocalX, FocalY: image.FocalY, ArticleLayout: image.ArticleLayout,
		CapturedAt: image.CapturedAt, Camera: image.Camera, Lens: image.Lens, Exposure: image.Exposure, ISO: image.ISO,
	}
}

func (s *sqliteState) syncProjectMediaPlacements(db database, project Project) error {
	if strings.TrimSpace(project.ResourceID) == "" {
		return fmt.Errorf("project %d is missing resource identity for media placements", project.ID)
	}
	wanted := make(map[string]struct{}, len(project.Images))
	for position, image := range project.Images {
		placementID := strings.TrimSpace(image.ID)
		if placementID == "" {
			return fmt.Errorf("project %d contains an image without placement identity", project.ID)
		}
		mediaID := image.MediaID
		asset, rowOrder, ok := mediaByIDFromDatabase(db, mediaID)
		if !ok && mediaID == 0 {
			path := strings.TrimPrefix(strings.TrimSpace(image.Path), "/")
			for index, candidate := range db.MediaAssets {
				if strings.TrimPrefix(strings.TrimSpace(candidate.Path), "/") == path {
					asset, rowOrder, mediaID, ok = candidate, index, candidate.ID, true
					break
				}
			}
		}
		if !ok || mediaID <= 0 {
			return fmt.Errorf("project %d image %q has no canonical media asset", project.ID, placementID)
		}
		// New uploads can create the in-memory MediaAsset immediately before the
		// Project transaction. Ensure its parent row exists before the FK-backed
		// placement is written.
		if err := s.upsertMediaAssetRow(asset, rowOrder); err != nil {
			return err
		}
		placement := mediaPlacementForProjectImage(project, image, position)
		placement.MediaID = mediaID
		if err := s.execArgs(`INSERT INTO media_placements(
			container_resource_id, placement_id, media_id, role, position, title, description,
			date_value, alt_text, focal_x, focal_y, article_layout, captured_at, camera, lens, exposure, iso)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(container_resource_id, placement_id) DO UPDATE SET
			media_id=excluded.media_id, role=excluded.role, position=excluded.position,
			title=excluded.title, description=excluded.description, date_value=excluded.date_value,
			alt_text=excluded.alt_text, focal_x=excluded.focal_x, focal_y=excluded.focal_y,
			article_layout=excluded.article_layout, captured_at=excluded.captured_at,
			camera=excluded.camera, lens=excluded.lens, exposure=excluded.exposure, iso=excluded.iso`,
			placement.ContainerResourceID, placement.ID, placement.MediaID, placement.Role, placement.Position,
			placement.Title, placement.Description, placement.Date, placement.AltText,
			placement.FocalX, placement.FocalY, placement.ArticleLayout, placement.CapturedAt,
			placement.Camera, placement.Lens, placement.Exposure, placement.ISO); err != nil {
			return err
		}
		wanted[placementID] = struct{}{}
	}
	rows, err := s.queryTextRows(`SELECT placement_id FROM media_placements WHERE container_resource_id = ? AND role = ?`, project.ResourceID, MediaPlacementRoleProjectImage)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		id := sqliteString(row[0])
		if _, ok := wanted[id]; ok {
			continue
		}
		if err := s.execArgs(`DELETE FROM media_placements WHERE container_resource_id = ? AND placement_id = ?`, project.ResourceID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *sqliteState) loadProjectMediaPlacements(db *database) error {
	if db == nil {
		return nil
	}
	rows, err := s.queryTextRows(`SELECT container_resource_id, placement_id, media_id, role, position,
		title, description, date_value, alt_text, focal_x, focal_y, article_layout,
		captured_at, camera, lens, exposure, iso
		FROM media_placements
		WHERE role = ?
		ORDER BY container_resource_id, position, placement_id`, MediaPlacementRoleProjectImage)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		// This is intentional for the explicit v7 -> v8 migration path: the v7
		// project payload remains the migration source until placements are built.
		return nil
	}
	byAssetID, _ := mediaAssetMaps(*db)
	byResource := make(map[string][]ProjectImage)
	for _, row := range rows {
		if len(row) < 17 {
			continue
		}
		mediaID := sqliteInt64(row[2])
		asset, ok := byAssetID[mediaID]
		if !ok {
			return fmt.Errorf("media placement %q references missing media asset %d", sqliteString(row[1]), mediaID)
		}
		image := ProjectImage{
			ID: sqliteString(row[1]), MediaID: mediaID,
			Title: sqliteString(row[5]), Description: sqliteString(row[6]), Date: sqliteString(row[7]), AltText: sqliteString(row[8]),
			FocalX: placementFloat(row[9]), FocalY: placementFloat(row[10]), ArticleLayout: sqliteString(row[11]),
			CapturedAt: sqliteString(row[12]), Camera: sqliteString(row[13]), Lens: sqliteString(row[14]), Exposure: sqliteString(row[15]), ISO: sqliteString(row[16]),
		}
		applyMediaAssetToProjectImage(&image, asset)
		resourceID := sqliteString(row[0])
		byResource[resourceID] = append(byResource[resourceID], image)
	}
	for index := range db.Projects {
		if images, ok := byResource[db.Projects[index].ResourceID]; ok {
			db.Projects[index].Images = images
		}
	}
	return nil
}

func placementFloat(value *string) float64 {
	parsed, _ := strconv.ParseFloat(sqliteString(value), 64)
	return parsed
}

func (s *Store) bindProjectMediaLocked(project *Project) error {
	if project == nil {
		return nil
	}
	byID, byPath := mediaAssetMaps(s.database)
	for index := range project.Images {
		image := &project.Images[index]
		if image.MediaID > 0 {
			if asset, ok := byID[image.MediaID]; ok {
				applyMediaAssetToProjectImage(image, asset)
				continue
			}
		}
		path := strings.TrimPrefix(strings.TrimSpace(image.Path), "/")
		if asset, ok := byPath[path]; ok {
			applyMediaAssetToProjectImage(image, asset)
			continue
		}
		if path == "" {
			return fmt.Errorf("project %d image %q has no media path", project.ID, image.ID)
		}
		now := project.UpdatedAt
		if now.IsZero() {
			now = project.CreatedAt
		}
		if now.IsZero() {
			now = time.Now().UTC()
		}
		asset := MediaAsset{
			ID: s.database.NextMediaID, Path: path, Title: image.Title, AltText: image.AltText,
			Width: image.Width, Height: image.Height, SizeBytes: image.SizeBytes,
			ProcessingStatus: image.ProcessingStatus, SHA256: image.SHA256, ColorProfile: image.ColorProfile,
			Derivatives: append([]ImageDerivative(nil), image.Derivatives...), Animated: image.Animated,
			FrameCount: image.FrameCount, DurationMS: image.DurationMS, PosterPath: image.PosterPath,
			CreatedAt: now, UpdatedAt: now,
		}
		if asset.ProcessingStatus == "" {
			asset.ProcessingStatus = "ready"
		}
		s.database.NextMediaID++
		s.database.MediaAssets = append(s.database.MediaAssets, asset)
		byID[asset.ID] = asset
		byPath[path] = asset
		applyMediaAssetToProjectImage(image, asset)
	}
	return nil
}
