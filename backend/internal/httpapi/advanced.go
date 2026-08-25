package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"neworigami/internal/store"
)

type healthIssue struct {
	Code       string `json:"code"`
	Severity   string `json:"severity"`
	Entity     string `json:"entity"`
	EntityID   string `json:"entity_id,omitempty"`
	Message    string `json:"message"`
	Repairable bool   `json:"repairable,omitempty"`
}

func (s *Server) advancedRoutes() {
	s.mux.HandleFunc("GET /api/exhibitions", s.listExhibitions)
	s.mux.HandleFunc("GET /api/exhibitions/{slug}", s.getExhibition)
	s.mux.HandleFunc("POST /api/exhibitions", s.requireCSRF(s.requireUser(s.saveExhibition)))
	s.mux.HandleFunc("PUT /api/exhibitions/{slug}", s.requireCSRF(s.requireUser(s.saveExhibition)))
	s.mux.HandleFunc("DELETE /api/exhibitions/{slug}", s.requireCSRF(s.requireUser(s.deleteExhibition)))
	s.mux.HandleFunc("GET /api/exhibitions/{slug}/review-links", s.requireUser(s.listExhibitionReviewLinks))
	s.mux.HandleFunc("POST /api/exhibitions/{slug}/review-links", s.requireCSRF(s.requireUser(s.createExhibitionReviewLink)))
	s.mux.HandleFunc("DELETE /api/exhibitions/{slug}/review-links/{id}", s.requireCSRF(s.requireUser(s.revokeExhibitionReviewLink)))

	s.mux.HandleFunc("GET /api/projects/{slug}/review-links", s.requireUser(s.listReviewLinks))
	s.mux.HandleFunc("POST /api/projects/{slug}/review-links", s.requireCSRF(s.requireUser(s.createReviewLink)))
	s.mux.HandleFunc("DELETE /api/projects/{slug}/review-links/{id}", s.requireCSRF(s.requireUser(s.revokeReviewLink)))

	s.mux.HandleFunc("POST /api/projects/bulk", s.requireCSRF(s.requireUser(s.bulkProjects)))
	s.mux.HandleFunc("POST /api/media/bulk", s.requireCSRF(s.requireUser(s.bulkMedia)))
	s.mux.HandleFunc("GET /api/account/assets", s.requireUser(s.listProjectAssets))
	s.mux.HandleFunc("GET /api/account/audit", s.requireUser(s.listAudit))
	s.mux.HandleFunc("GET /api/account/deployment", s.requireUser(s.deploymentStatus))
	s.mux.HandleFunc("GET /api/account/health", s.requireUser(s.archiveHealth))
	s.mux.HandleFunc("POST /api/account/health/repair", s.requireCSRF(s.requireUser(s.repairArchive)))
}

func (s *Server) audit(user store.User, action, entity, entityID string, details map[string]any) {
	s.store.AppendAudit(user.Username, action, entity, entityID, details)
}

func (s *Server) listExhibitions(w http.ResponseWriter, r *http.Request) {
	_, signedIn := s.currentUser(r)
	includePrivate := signedIn && r.URL.Query().Get("admin") == "1"
	writeJSON(w, http.StatusOK, map[string]any{"exhibitions": s.store.Exhibitions(includePrivate)})
}

func (s *Server) getExhibition(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	exhibition, redirected, err := s.store.ExhibitionBySlugWithRedirect(slug, true)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "exhibition not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	access, explicitReview := s.publicationAccessContext(r, exhibition.ResourceID)
	if explicitReview && !access.Reviewer {
		writeError(w, http.StatusNotFound, "exhibition not found")
		return
	}
	if !store.CanViewPublication(exhibition.Publication, time.Now().UTC(), access) {
		writeError(w, http.StatusNotFound, "exhibition not found")
		return
	}
	payload := map[string]any{"exhibition": exhibition, "redirected": redirected}
	if access.Reviewer {
		payload["review"] = true
	}
	writeJSON(w, http.StatusOK, payload)
}

func parseExhibitionTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
		if value, err := time.Parse(layout, raw); err == nil {
			return value.UTC(), nil
		}
	}
	return time.Time{}, errors.New("invalid exhibition time")
}

func (s *Server) saveExhibition(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		ID                int64                  `json:"id"`
		Title             string                 `json:"title"`
		Slug              string                 `json:"slug"`
		Text              string                 `json:"text"`
		Lifecycle         string                 `json:"lifecycle"`
		Visibility        string                 `json:"visibility"`
		PublishAt         string                 `json:"publish_at"`
		UnpublishAt       string                 `json:"unpublish_at"`
		CuratedProjectIDs []int64                `json:"curated_project_ids"`
		Items             []store.ExhibitionItem `json:"items"`
		StartsAt          string                 `json:"starts_at"`
		EndsAt            string                 `json:"ends_at"`
		PreserveRedirect  *bool                  `json:"preserve_redirect,omitempty"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if pathSlug := strings.TrimSpace(r.PathValue("slug")); pathSlug != "" {
		current, err := s.store.ExhibitionBySlug(pathSlug, true)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "exhibition not found")
			return
		}
		if err != nil {
			s.internalError(w, err)
			return
		}
		input.ID = current.ID
	}
	startsAt, err := parseExhibitionTime(input.StartsAt)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	endsAt, err := parseExhibitionTime(input.EndsAt)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	publishAt, err := parseExhibitionTime(input.PublishAt)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid exhibition publication time")
		return
	}
	unpublishAt, err := parseExhibitionTime(input.UnpublishAt)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid exhibition unpublish time")
		return
	}
	publication := store.PublicationState{}
	if strings.TrimSpace(input.Lifecycle) != "" || strings.TrimSpace(input.Visibility) != "" || !publishAt.IsZero() || !unpublishAt.IsZero() {
		lifecycle := strings.ToLower(strings.TrimSpace(input.Lifecycle))
		visibility := strings.ToLower(strings.TrimSpace(input.Visibility))
		switch lifecycle {
		case store.LifecycleDraft, store.LifecyclePublished, store.LifecycleArchived:
		default:
			writeError(w, http.StatusUnprocessableEntity, "lifecycle must be draft, published, or archived")
			return
		}
		switch visibility {
		case store.VisibilityPublic, store.VisibilityUnlisted, store.VisibilityPrivate:
		default:
			writeError(w, http.StatusUnprocessableEntity, "visibility must be public, unlisted, or private")
			return
		}
		publication = store.PublicationState{Lifecycle: lifecycle, Visibility: visibility}
		if !publishAt.IsZero() {
			publication.PublishAt = &publishAt
		}
		if !unpublishAt.IsZero() {
			publication.UnpublishAt = &unpublishAt
		}
	}
	preserveRedirect := true
	if input.PreserveRedirect != nil {
		preserveRedirect = *input.PreserveRedirect
	}
	exhibition, err := s.store.SaveExhibitionWithRedirect(store.Exhibition{ID: input.ID, Title: input.Title, Slug: input.Slug, Text: input.Text, Publication: publication, CuratedProjectIDs: input.CuratedProjectIDs, Items: input.Items, StartsAt: startsAt, EndsAt: endsAt}, preserveRedirect)
	if errors.Is(err, store.ErrSlugTaken) {
		writeError(w, http.StatusConflict, "exhibition slug is already in use")
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	public, _ := s.store.ExhibitionBySlug(exhibition.Slug, true)
	s.audit(user, "save", "exhibition", strconv.FormatInt(exhibition.ID, 10), map[string]any{"slug": exhibition.Slug, "lifecycle": exhibition.Publication.Lifecycle, "visibility": exhibition.Publication.Visibility})
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"message": "exhibition saved", "exhibition": public})
}

func (s *Server) deleteExhibition(w http.ResponseWriter, r *http.Request, user store.User) {
	exhibition, err := s.store.ExhibitionBySlug(strings.TrimSpace(r.PathValue("slug")), true)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "exhibition not found")
		return
	}
	if err := s.store.DeleteExhibition(exhibition.ID); err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "delete", "exhibition", strconv.FormatInt(exhibition.ID, 10), map[string]any{"slug": exhibition.Slug})
	writeJSON(w, http.StatusOK, map[string]string{"message": "exhibition deleted"})
}

func (s *Server) exhibitionFromPath(w http.ResponseWriter, r *http.Request) (store.PublicExhibition, bool) {
	exhibition, err := s.store.ExhibitionBySlug(strings.TrimSpace(r.PathValue("slug")), true)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "exhibition not found")
		return store.PublicExhibition{}, false
	}
	if err != nil {
		s.internalError(w, err)
		return store.PublicExhibition{}, false
	}
	return exhibition, true
}

func (s *Server) listExhibitionReviewLinks(w http.ResponseWriter, r *http.Request, _ store.User) {
	exhibition, ok := s.exhibitionFromPath(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"review_links": s.store.ExhibitionReviewLinks(exhibition.ID)})
}

func parseReviewExpiration(expiresIn int, expiresUnit string) (time.Time, error) {
	unit := strings.ToLower(strings.TrimSpace(expiresUnit))
	if unit == "never" || expiresIn == 0 {
		return time.Time{}, nil
	}
	if expiresIn < 0 || expiresIn > 365 {
		return time.Time{}, errors.New("review expiration is invalid")
	}
	var duration time.Duration
	switch unit {
	case "hour", "hours":
		duration = time.Duration(expiresIn) * time.Hour
	case "day", "days":
		duration = time.Duration(expiresIn) * 24 * time.Hour
	case "week", "weeks":
		duration = time.Duration(expiresIn) * 7 * 24 * time.Hour
	default:
		return time.Time{}, errors.New("review expiration unit must be hours, days, weeks, or never")
	}
	if duration > 365*24*time.Hour {
		return time.Time{}, errors.New("review expiration cannot exceed one year")
	}
	return time.Now().UTC().Add(duration), nil
}

func (s *Server) createExhibitionReviewLink(w http.ResponseWriter, r *http.Request, user store.User) {
	exhibition, ok := s.exhibitionFromPath(w, r)
	if !ok {
		return
	}
	var input struct {
		Label       string `json:"label"`
		ExpiresIn   int    `json:"expires_in"`
		ExpiresUnit string `json:"expires_unit"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	expiresAt, err := parseReviewExpiration(input.ExpiresIn, input.ExpiresUnit)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	token := randomFilename() + randomFilename()
	link, err := s.store.CreateExhibitionReviewLink(exhibition.ID, input.Label, store.HashReviewToken(token), expiresAt)
	if err != nil {
		s.internalError(w, err)
		return
	}
	publicLink := store.PublicExhibitionReviewLink{ID: link.ID, ExhibitionID: link.ExhibitionID, Label: link.Label, CreatedAt: link.CreatedAt}
	if !link.ExpiresAt.IsZero() {
		expires := link.ExpiresAt
		publicLink.ExpiresAt = &expires
	}
	url := exhibition.LinkURL + "?review=" + token
	s.audit(user, "create", "exhibition-review-link", strconv.FormatInt(link.ID, 10), map[string]any{"exhibition_id": exhibition.ID, "expires_at": expiresAt})
	writeJSON(w, http.StatusCreated, map[string]any{"message": "review link created", "review_link": publicLink, "url": url})
}

func (s *Server) revokeExhibitionReviewLink(w http.ResponseWriter, r *http.Request, user store.User) {
	exhibition, ok := s.exhibitionFromPath(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "review link id is invalid")
		return
	}
	if err := s.store.RevokeExhibitionReviewLink(exhibition.ID, id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "review link not found")
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "revoke", "exhibition-review-link", strconv.FormatInt(id, 10), map[string]any{"exhibition_id": exhibition.ID})
	writeJSON(w, http.StatusOK, map[string]string{"message": "review link revoked"})
}

func (s *Server) listReviewLinks(w http.ResponseWriter, r *http.Request, _ store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"review_links": s.store.ReviewLinks(project.ID)})
}

func (s *Server) createReviewLink(w http.ResponseWriter, r *http.Request, user store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	var input struct {
		Label       string `json:"label"`
		ExpiresIn   int    `json:"expires_in"`
		ExpiresUnit string `json:"expires_unit"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	expiresAt, err := parseReviewExpiration(input.ExpiresIn, input.ExpiresUnit)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	token := randomFilename() + randomFilename()
	link, err := s.store.CreateReviewLink(project.ID, input.Label, store.HashReviewToken(token), expiresAt)
	if err != nil {
		s.internalError(w, err)
		return
	}
	publicLink := store.PublicReviewLink{ID: link.ID, ProjectID: link.ProjectID, Label: link.Label, CreatedAt: link.CreatedAt}
	if !link.ExpiresAt.IsZero() {
		expires := link.ExpiresAt
		publicLink.ExpiresAt = &expires
	}
	url := project.Public().LinkURL + "?review=" + token
	s.audit(user, "create", "review-link", strconv.FormatInt(link.ID, 10), map[string]any{"project_id": project.ID, "expires_at": expiresAt})
	writeJSON(w, http.StatusCreated, map[string]any{"message": "review link created", "review_link": publicLink, "url": url})
}

func (s *Server) revokeReviewLink(w http.ResponseWriter, r *http.Request, user store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "review link id is invalid")
		return
	}
	if err := s.store.RevokeReviewLink(project.ID, id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "review link not found")
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "revoke", "review-link", strconv.FormatInt(id, 10), map[string]any{"project_id": project.ID})
	writeJSON(w, http.StatusOK, map[string]string{"message": "review link revoked"})
}

func (s *Server) bulkProjects(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		IDs        []int64 `json:"ids"`
		Lifecycle  string  `json:"lifecycle"`
		Visibility string  `json:"visibility"`
		Delete     bool    `json:"delete"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(input.IDs) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "select at least one project")
		return
	}
	if input.Delete {
		selected := make(map[int64]struct{}, len(input.IDs))
		for _, id := range input.IDs {
			selected[id] = struct{}{}
		}
		deleted := 0
		for _, project := range s.store.Projects(true) {
			if _, ok := selected[project.ID]; !ok {
				continue
			}
			removed, err := s.store.DeleteProject(project.ID)
			if err != nil {
				continue
			}
			s.removeUnusedUploads(removed.AllStoredPaths())
			deleted++
		}
		s.reconcilePublicHouseOrbitSettings()
		s.audit(user, "bulk-delete", "projects", "", map[string]any{"ids": input.IDs, "deleted": deleted})
		writeJSON(w, http.StatusOK, map[string]any{"message": "projects deleted", "deleted": deleted, "projects": []store.PublicProject{}})
		return
	}

	if strings.TrimSpace(input.Lifecycle) == "" && strings.TrimSpace(input.Visibility) == "" {
		writeError(w, http.StatusUnprocessableEntity, "lifecycle or visibility is required")
		return
	}
	projects, err := s.store.BulkUpdateProjectsPublication(input.IDs, store.BulkPublicationUpdate{Lifecycle: input.Lifecycle, Visibility: input.Visibility})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	out := make([]store.PublicProject, 0, len(projects))
	for _, project := range projects {
		out = append(out, project.Public())
	}
	s.reconcilePublicHouseOrbitSettings()
	s.audit(user, "bulk-update", "projects", "", map[string]any{"ids": input.IDs, "lifecycle": input.Lifecycle, "visibility": input.Visibility})
	writeJSON(w, http.StatusOK, map[string]any{"message": "projects updated", "projects": out, "deleted": 0})
}

func (s *Server) bulkMedia(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		IDs              []int64 `json:"ids"`
		Title            string  `json:"title"`
		AltText          string  `json:"alt_text"`
		Regenerate       bool    `json:"regenerate"`
		DeleteUnused     bool    `json:"delete_unused"`
		DeleteReferenced bool    `json:"delete_referenced"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.store.BulkUpdateMedia(input.IDs, input.Title, input.AltText)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	selected := make(map[int64]struct{}, len(input.IDs))
	for _, id := range input.IDs {
		selected[id] = struct{}{}
	}
	regenerated := 0
	deleted := 0
	if input.Regenerate {
		for _, asset := range updated {
			s.removeDerivatives(asset.Derivatives)
			if _, err := s.refreshMediaAsset(asset); err == nil {
				regenerated++
			}
		}
	}
	if input.DeleteReferenced {
		// Explicit recovery escape hatch: selected media can be removed even
		// when stale canonical references keep usage_count above zero. Reuse
		// the storage reconciler so Project images, About/avatar references,
		// Photograph identities, memberships, revisions, and MediaAssets are
		// detached as one canonical operation before bytes are removed.
		assets := make([]store.MediaAsset, 0, len(selected))
		paths := make([]string, 0, len(selected))
		for id := range selected {
			asset, err := s.store.MediaAssetByID(id)
			if err != nil {
				continue
			}
			assets = append(assets, asset)
			paths = append(paths, asset.Path)
		}
		if len(paths) > 0 {
			if _, err := s.store.ReconcileMissingStorage(paths); err != nil {
				writeError(w, http.StatusConflict, "could not detach selected media references: "+err.Error())
				return
			}
		}
		for _, asset := range assets {
			removeUpload(s.config.DataDir, asset.Path)
			s.removeProcessedImage(asset.Derivatives, asset.PosterPath)
			deleted++
		}
	} else if input.DeleteUnused {
		for _, asset := range s.store.MediaAssets() {
			if _, ok := selected[asset.ID]; !ok || asset.UsageCount > 0 {
				continue
			}
			deletedAsset, err := s.store.DeleteMediaAsset(asset.Path)
			if err != nil {
				continue
			}
			removeUpload(s.config.DataDir, deletedAsset.Path)
			s.removeProcessedImage(deletedAsset.Derivatives, deletedAsset.PosterPath)
			deleted++
		}
	}
	s.audit(user, "bulk-update", "media", "", map[string]any{"ids": input.IDs, "regenerated": regenerated, "deleted": deleted, "delete_referenced": input.DeleteReferenced})
	writeJSON(w, http.StatusOK, map[string]any{"message": "media updated", "updated": len(updated), "regenerated": regenerated, "deleted": deleted})
}

func (s *Server) listProjectAssets(w http.ResponseWriter, _ *http.Request, _ store.User) {
	type accountAsset struct {
		store.PublicProjectAsset
		ProjectID      int64  `json:"project_id"`
		ProjectTitle   string `json:"project_title"`
		ProjectLinkURL string `json:"project_link_url"`
		ProjectEditURL string `json:"project_edit_url"`
	}
	items := make([]accountAsset, 0)
	for _, project := range s.store.Projects(true) {
		publicProject := project.Public()
		for _, asset := range project.Assets {
			items = append(items, accountAsset{
				PublicProjectAsset: asset.Public(project.ResourceKey()),
				ProjectID:          project.ID, ProjectTitle: project.Title,
				ProjectLinkURL: publicProject.LinkURL, ProjectEditURL: publicProject.EditURL,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": items})
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request, _ store.User) {
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 100)
	writeJSON(w, http.StatusOK, map[string]any{"audit": s.store.AuditEntries(limit)})
}

func writableDirectory(path string) bool {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return false
	}
	file, err := os.CreateTemp(path, ".write-check-")
	if err != nil {
		return false
	}
	name := file.Name()
	_ = file.Close()
	_ = os.Remove(name)
	return true
}

func (s *Server) deploymentStatus(w http.ResponseWriter, _ *http.Request, _ store.User) {
	media := s.store.MediaAssets()
	projects := s.store.Projects(true)
	assetCount := 0
	for _, project := range projects {
		assetCount += len(project.Assets)
	}
	integrity := "ok"
	if err := s.store.IntegrityCheck(); err != nil {
		integrity = err.Error()
	}
	available, total := diskSpace(s.config.DataDir)
	lastBackup := latestBackup(filepath.Join(s.config.DataDir, "backups"))
	settings := s.store.Settings()
	databaseStatus, databaseStatusErr := s.store.DatabaseStatus()
	status := map[string]any{
		"application": "neworigami", "site_title": settings.SiteTitle, "version": s.config.Version, "commit": s.config.Commit,
		"go_version": runtime.Version(), "go_os": runtime.GOOS, "go_arch": runtime.GOARCH,
		"started_at": s.startedAt, "uptime_seconds": int64(time.Since(s.startedAt).Seconds()),
		"server_time": time.Now().UTC(), "database": "sqlite", "database_schema": store.DatabaseSchemaVersion,
		"database_integrity": integrity, "database_file": filepath.Base(s.store.DatabasePath()), "media_records": len(media),
		"project_file_records": assetCount, "audio_processor": binaryPath("ffmpeg"), "audio_inspector": binaryPath("ffprobe"), "pdf_inspector": pdfInfoBinary(),
		"data_directory_writable": writableDirectory(s.config.DataDir), "uploads_writable": writableDirectory(filepath.Join(s.config.DataDir, "uploads")),
		"available_disk_bytes": available, "total_disk_bytes": total, "last_backup": lastBackup,
		"image_processor": magickBinary(), "contact_sheet_font": contactSheetFont(magickBinary()), "responsive_derivatives": magickBinary() != "", "pending_image_jobs": len(s.imageQueue),
		"max_image_bytes": s.config.MaxImageBytes, "max_upload_request_bytes": s.config.MaxUploadRequestBytes,
		"max_image_pixels": s.config.MaxImagePixels, "max_asset_bytes": s.config.MaxAssetBytes, "max_storage_bytes": s.config.MaxStorageBytes,
	}
	if databaseStatusErr == nil {
		status["database_bytes"] = databaseStatus.DatabaseBytes
		status["database_wal_bytes"] = databaseStatus.WALBytes
		status["database_journal_mode"] = databaseStatus.JournalMode
		status["database_foreign_keys"] = databaseStatus.ForeignKeys
		status["database_incremental_writes"] = databaseStatus.IncrementalWrites
		status["database_full_rebuilds"] = databaseStatus.FullRebuilds
		status["database_last_write_ms"] = databaseStatus.LastWriteMS
		status["database_average_write_ms"] = databaseStatus.AverageWriteMS
	}
	issues, summary := s.healthReport()
	_ = issues
	rehearsal := s.store.LastRehearsal()
	type readinessCheck struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	}
	checks := []readinessCheck{}
	add := func(name, checkStatus, detail string) {
		checks = append(checks, readinessCheck{Name: name, Status: checkStatus, Detail: detail})
	}
	if integrity == "ok" && databaseStatusErr == nil && databaseStatus.ForeignKeyViolations == 0 && databaseStatus.ForeignKeys {
		add("database", "ready", fmt.Sprintf("SQLite integrity/FK checks passed · WAL %s · %.2f ms avg write", databaseStatus.JournalMode, databaseStatus.AverageWriteMS))
	} else if integrity != "ok" {
		add("database", "blocked", integrity)
	} else if databaseStatusErr != nil {
		add("database", "blocked", databaseStatusErr.Error())
	} else if !databaseStatus.ForeignKeys {
		add("database", "blocked", "SQLite foreign-key enforcement is disabled")
	} else {
		add("database", "blocked", fmt.Sprintf("%d foreign-key violation(s)", databaseStatus.ForeignKeyViolations))
	}
	if writableDirectory(s.config.DataDir) && writableDirectory(filepath.Join(s.config.DataDir, "uploads")) {
		add("storage", "ready", "data and uploads directories are writable")
	} else {
		add("storage", "blocked", "data or uploads directory is not writable")
	}
	if total > 0 && (available < 5*1024*1024*1024 || available*10 < total) {
		add("disk", "warning", humanByteCount(available)+" remain")
	} else {
		add("disk", "ready", humanByteCount(available)+" available")
	}
	if magickBinary() != "" {
		add("images", "ready", "ImageMagick and contact-sheet rendering available")
	} else {
		add("images", "warning", "ImageMagick unavailable; originals remain usable")
	}
	if binaryPath("ffmpeg") != "" && binaryPath("ffprobe") != "" {
		add("audio", "ready", "playback and waveform derivatives available")
	} else {
		add("audio", "warning", "FFmpeg or FFprobe unavailable")
	}
	if pdfInfoBinary() != "" {
		add("documents", "ready", "PDF inspection available")
	} else {
		add("documents", "warning", "PDF page inspection unavailable")
	}
	if lastBackup != "" {
		add("backup", "ready", lastBackup)
	} else {
		add("backup", "warning", "no local backup detected")
	}
	if rehearsal.Status == "ok" {
		add("restore rehearsal", "ready", rehearsal.RanAt.Format(time.RFC3339))
	} else if rehearsal.Status != "" {
		add("restore rehearsal", "blocked", rehearsal.Message)
	} else {
		add("restore rehearsal", "warning", "not run yet")
	}
	if summary["errors"] > 0 {
		add("archive health", "blocked", fmt.Sprintf("%d errors and %d warnings", summary["errors"], summary["warnings"]))
	} else if summary["warnings"] > 0 {
		add("archive health", "warning", fmt.Sprintf("%d warnings", summary["warnings"]))
	} else {
		add("archive health", "ready", "no archive issues detected")
	}
	overall := "ready"
	for _, check := range checks {
		if check.Status == "blocked" {
			overall = "not-ready"
			break
		}
		if check.Status == "warning" && overall == "ready" {
			overall = "attention"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deployment": status, "rehearsal": rehearsal, "readiness": map[string]any{"status": overall, "checks": checks, "checked_at": time.Now().UTC()}})
}

func binaryPath(name string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}

func humanByteCount(value uint64) string {
	const kb = uint64(1024)
	const mb = kb * 1024
	const gb = mb * 1024
	switch {
	case value >= gb:
		return fmt.Sprintf("%.1f GB", float64(value)/float64(gb))
	case value >= mb:
		return fmt.Sprintf("%.1f MB", float64(value)/float64(mb))
	case value >= kb:
		return fmt.Sprintf("%.1f KB", float64(value)/float64(kb))
	default:
		return fmt.Sprintf("%d B", value)
	}
}

func diskSpace(path string) (available uint64, total uint64) {
	var stats syscall.Statfs_t
	if err := syscall.Statfs(path, &stats); err != nil {
		return 0, 0
	}
	return stats.Bavail * uint64(stats.Bsize), stats.Blocks * uint64(stats.Bsize)
}

func latestBackup(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	latestName := ""
	var latestTime time.Time
	for _, entry := range entries {
		if !(entry.IsDir() && strings.HasPrefix(entry.Name(), "neworigami-")) && entry.Name() != "local-site-archive.zip" {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		if latestTime.IsZero() || info.ModTime().After(latestTime) {
			latestTime = info.ModTime()
			latestName = entry.Name()
		}
	}
	return latestName
}

func (s *Server) healthReport() ([]healthIssue, map[string]int) {
	issues := make([]healthIssue, 0)
	counts := map[string]int{"errors": 0, "warnings": 0, "repairable": 0}
	projects := s.store.Projects(true)
	projectIDs := make(map[int64]struct{}, len(projects))
	for _, project := range projects {
		projectIDs[project.ID] = struct{}{}
	}
	for _, project := range projects {
		if project.ThumbnailPath == "" {
			issues = append(issues, healthIssue{Code: "missing-thumbnail", Severity: "warning", Entity: "project", EntityID: strconv.FormatInt(project.ID, 10), Message: project.Title + " has no thumbnail"})
		}
		for _, relationID := range append([]int64{project.ParentProjectID, project.PreviousProjectID, project.NextProjectID}, project.RelatedProjectIDs...) {
			if relationID > 0 {
				if _, exists := projectIDs[relationID]; !exists {
					issues = append(issues, healthIssue{Code: "broken-project-relation", Severity: "error", Entity: "project", EntityID: strconv.FormatInt(project.ID, 10), Message: fmt.Sprintf("%s references missing project %d", project.Title, relationID)})
				}
			}
		}
	}
	assetHashes := map[string]string{}
	for _, project := range projects {
		assetSets := [][]store.ProjectAsset{project.Assets}
		if project.PublishedVersion != nil {
			assetSets = append(assetSets, project.PublishedVersion.Assets)
		}
		for _, assets := range assetSets {
			for _, asset := range assets {
				asset.Normalize()
				entityID := strconv.FormatInt(project.ID, 10) + ":" + asset.ID
				abs := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path))
				if _, err := os.Stat(abs); err != nil {
					issues = append(issues, healthIssue{Code: "missing-project-file", Severity: "error", Entity: "project-file", EntityID: entityID, Message: asset.OriginalName + " is missing", Repairable: true})
				} else if asset.SHA256 != "" {
					if actual, err := fileSHA256(abs); err != nil || actual != asset.SHA256 {
						issues = append(issues, healthIssue{Code: "project-file-checksum", Severity: "error", Entity: "project-file", EntityID: entityID, Message: asset.OriginalName + " does not match its stored checksum"})
					}
					if previous, exists := assetHashes[asset.SHA256]; exists && previous != entityID {
						issues = append(issues, healthIssue{Code: "deduplicated-project-file", Severity: "warning", Entity: "project-file", EntityID: entityID, Message: "shares stored bytes with " + previous})
					} else {
						assetHashes[asset.SHA256] = entityID
					}
				}
				if asset.Kind == store.AssetKindAudio && asset.Format != "mp3" {
					if asset.PlaybackPath == "" {
						issues = append(issues, healthIssue{Code: "missing-audio-playback", Severity: "warning", Entity: "project-file", EntityID: entityID, Message: asset.OriginalName + " has no browser playback derivative"})
					} else if _, err := os.Stat(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.PlaybackPath))); err != nil {
						issues = append(issues, healthIssue{Code: "missing-audio-playback", Severity: "warning", Entity: "project-file", EntityID: entityID, Message: asset.OriginalName + " playback derivative is missing"})
					}
				}
				if asset.Kind == store.AssetKindAudio {
					if asset.WaveformPath == "" {
						issues = append(issues, healthIssue{Code: "missing-audio-waveform", Severity: "warning", Entity: "project-file", EntityID: entityID, Message: asset.OriginalName + " has no waveform derivative"})
					} else if _, err := os.Stat(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.WaveformPath))); err != nil {
						issues = append(issues, healthIssue{Code: "missing-audio-waveform", Severity: "warning", Entity: "project-file", EntityID: entityID, Message: asset.OriginalName + " waveform derivative is missing"})
					}
				}
				for versionIndex, version := range asset.Versions {
					for _, retained := range []string{version.Path, version.PlaybackPath, version.WaveformPath} {
						if retained == "" {
							continue
						}
						if _, err := os.Stat(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(retained))); err != nil {
							issues = append(issues, healthIssue{Code: "missing-project-file-version", Severity: "error", Entity: "project-file", EntityID: entityID, Message: fmt.Sprintf("retained version %d of %s is missing", versionIndex+1, asset.OriginalName), Repairable: true})
						}
					}
				}
			}
		}
	}
	hashes := map[string]int64{}
	for _, publicAsset := range s.store.MediaAssets() {
		asset, err := s.store.MediaAssetByID(publicAsset.ID)
		if err != nil {
			continue
		}
		absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path))
		if _, err := os.Stat(absolute); err != nil {
			issues = append(issues, healthIssue{Code: "missing-original", Severity: "error", Entity: "media", EntityID: strconv.FormatInt(asset.ID, 10), Message: asset.Path + " is missing", Repairable: true})
			continue
		}
		if asset.SHA256 == "" || asset.ColorProfile == "" || (asset.Width > 640 && len(asset.Derivatives) == 0) {
			issues = append(issues, healthIssue{Code: "media-processing-incomplete", Severity: "warning", Entity: "media", EntityID: strconv.FormatInt(asset.ID, 10), Message: asset.Path + " needs metadata or derivative regeneration", Repairable: true})
		}
		if asset.SHA256 != "" {
			if previous, exists := hashes[asset.SHA256]; exists && previous != asset.ID {
				issues = append(issues, healthIssue{Code: "duplicate-media", Severity: "warning", Entity: "media", EntityID: strconv.FormatInt(asset.ID, 10), Message: fmt.Sprintf("same bytes as media %d", previous)})
			} else {
				hashes[asset.SHA256] = asset.ID
			}
		}
		for _, derivative := range asset.Derivatives {
			path := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(derivative.Path))
			if _, err := os.Stat(path); err != nil {
				issues = append(issues, healthIssue{Code: "missing-derivative", Severity: "warning", Entity: "media", EntityID: strconv.FormatInt(asset.ID, 10), Message: derivative.Path + " is missing", Repairable: true})
			}
		}
	}
	ontology := s.store.OntologyDiagnostics()
	for _, issue := range ontology.Issues {
		issues = append(issues, healthIssue{Code: issue.Code, Severity: issue.Severity, Entity: issue.Entity, EntityID: issue.EntityID, Message: issue.Message})
	}
	for _, issue := range issues {
		if issue.Severity == "error" {
			counts["errors"]++
		} else {
			counts["warnings"]++
		}
		if issue.Repairable {
			counts["repairable"]++
		}
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Severity != issues[j].Severity {
			return issues[i].Severity < issues[j].Severity
		}
		return issues[i].Code < issues[j].Code
	})
	return issues, counts
}

func (s *Server) archiveHealth(w http.ResponseWriter, _ *http.Request, _ store.User) {
	issues, summary := s.healthReport()
	writeJSON(w, http.StatusOK, map[string]any{"health": summary, "issues": issues, "ontology": s.store.OntologyDiagnostics(), "checked_at": time.Now().UTC()})
}

func (s *Server) repairArchiveAssets() (repaired, failed int) {
	// Repair must be able to recover an already-restored damaged archive, not
	// merely regenerate derivatives. First detach records whose originals no
	// longer exist and clear missing generated paths; otherwise Photograph
	// identities can keep ghost MediaAssets permanently in use.
	missing := missingArchiveStoragePaths(s.store.ContentExport(), filepath.Join(s.config.DataDir, "uploads"))
	if len(missing) > 0 {
		if report, err := s.store.ReconcileMissingStorage(missing); err != nil {
			failed++
		} else {
			repaired += len(report.MissingPaths)
		}
	}
	for _, publicAsset := range s.store.MediaAssets() {
		asset, err := s.store.MediaAssetByID(publicAsset.ID)
		if err != nil {
			continue
		}
		absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path))
		if _, err := os.Stat(absolute); err != nil {
			failed++
			continue
		}
		s.removeDerivatives(asset.Derivatives)
		if _, err := s.refreshMediaAsset(asset); err != nil {
			failed++
		} else {
			repaired++
		}
	}
	for _, project := range s.store.Projects(true) {
		for _, asset := range project.Assets {
			if asset.Kind != store.AssetKindAudio {
				continue
			}
			source := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path))
			if _, err := os.Stat(source); err != nil {
				failed++
				continue
			}
			playbackPath, playbackMIME := asset.PlaybackPath, asset.PlaybackMIME
			waveformPath := asset.WaveformPath
			changed := false
			if asset.Format == "mp3" && playbackPath == "" {
				playbackPath, playbackMIME, changed = asset.Path, "audio/mpeg", true
			}
			if asset.Format != "mp3" && (playbackPath == "" || fileMissing(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(playbackPath)))) {
				candidate := filepath.ToSlash(filepath.Join("audio", randomFilename()+".mp3"))
				if err := makePlaybackCopy(source, filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(candidate))); err == nil {
					playbackPath, playbackMIME, changed = candidate, "audio/mpeg", true
				}
			}
			if waveformPath == "" || fileMissing(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(waveformPath))) {
				candidate := filepath.ToSlash(filepath.Join("audio", randomFilename()+"-waveform.png"))
				if err := makeWaveform(source, filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(candidate))); err == nil {
					waveformPath, changed = candidate, true
				}
			}
			if !changed {
				continue
			}
			state := "ready"
			if playbackPath == "" {
				state = "original-only"
			}
			if err := s.store.UpdateProjectAssetDerivatives(project.ID, asset.ID, playbackPath, playbackMIME, waveformPath, ffprobeDuration(source), state); err != nil {
				failed++
			} else {
				repaired++
			}
		}
	}
	return repaired, failed
}

func fileMissing(path string) bool { _, err := os.Stat(path); return err != nil }

func (s *Server) repairArchive(w http.ResponseWriter, _ *http.Request, user store.User) {
	repaired, failed := s.repairArchiveAssets()
	s.audit(user, "repair", "archive", "", map[string]any{"repaired": repaired, "failed": failed})
	issues, summary := s.healthReport()
	writeJSON(w, http.StatusOK, map[string]any{"message": "archive repair complete", "repaired": repaired, "failed": failed, "health": summary, "issues": issues})
}
