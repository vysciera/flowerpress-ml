package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	_, signedIn := s.currentUser(r)
	includeDrafts := signedIn && r.URL.Query().Get("admin") == "1"
	items := s.store.Projects(includeDrafts)
	typeFilter := strings.TrimSpace(r.URL.Query().Get("type"))
	if typeFilter != "" {
		wanted := map[string]bool{}
		for _, value := range strings.Split(typeFilter, ",") {
			value = strings.TrimSpace(value)
			if value != "" {
				wanted[strings.ToLower(value)] = true
			}
		}
		filtered := make([]store.Project, 0, len(items))
		for _, item := range items {
			if wanted[strings.ToLower(item.Type)] {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if statusFilter != "" {
		if !signedIn {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		filtered := make([]store.Project, 0, len(items))
		for _, item := range items {
			if strings.EqualFold(item.Status, statusFilter) {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	limit := parsePositiveInt(r.URL.Query().Get("limit"), 5)
	if limit > 100 {
		limit = 100
	}
	total := len(items)
	pages := (total + limit - 1) / limit
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	projects := make([]store.PublicProject, 0, end-start)
	for _, p := range items[start:end] {
		public := p.Public()
		if !signedIn {
			public = p.PublicPublished()
		}
		if !signedIn && public.PasswordProtected {
			public.Text = ""
			public.Images = nil
			public.ImageURLs = nil
			public.ApplicationID = ""
			public.ApplicationURL = ""
			public.ApplicationStatus = ""
		}
		projects = append(projects, public)
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects, "page": page, "pages": pages, "total": total, "limit": limit})
}

func (s *Server) listArticles(w http.ResponseWriter, r *http.Request) {
	clone := r.Clone(r.Context())
	urlCopy := *r.URL
	query := urlCopy.Query()
	query.Set("type", store.ProjectTypeArticle)
	urlCopy.RawQuery = query.Encode()
	clone.URL = &urlCopy
	s.listProjects(w, clone)
}

func parsePositiveInt(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func (s *Server) projectFromPath(w http.ResponseWriter, r *http.Request) (store.Project, bool, bool) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	if slug == "" {
		writeError(w, http.StatusNotFound, "project not found")
		return store.Project{}, false, false
	}
	if id, err := strconv.ParseInt(slug, 10, 64); err == nil && id > 0 {
		p, err := s.store.ProjectByID(id)
		if err == nil {
			if strings.HasPrefix(r.URL.Path, "/api/articles/") && p.Type != store.ProjectTypeArticle {
				writeError(w, http.StatusNotFound, "article not found")
				return store.Project{}, false, false
			}
			return p, p.ResourceKey() != slug, true
		}
	}
	project, redirected, err := s.store.ProjectBySlug(slug)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return store.Project{}, false, false
	}
	if err != nil {
		s.internalError(w, err)
		return store.Project{}, false, false
	}
	if strings.HasPrefix(r.URL.Path, "/api/articles/") && project.Type != store.ProjectTypeArticle {
		writeError(w, http.StatusNotFound, "article not found")
		return store.Project{}, false, false
	}
	return project, redirected, true
}
func (s *Server) projectReviewAccess(r *http.Request, p store.Project) bool {
	token := strings.TrimSpace(r.URL.Query().Get("review"))
	return token != "" && s.store.ValidateReviewToken(p.ID, token)
}

func (s *Server) canReadProject(r *http.Request, p store.Project) (owner bool, review bool, readable bool) {
	_, owner = s.currentUser(r)
	if owner {
		return true, false, true
	}
	// A URL that explicitly supplies a review token must authenticate through
	// that token. Invalid, expired, and revoked links must never fall back to
	// the project's ordinary public visibility.
	if strings.TrimSpace(r.URL.Query().Get("review")) != "" {
		review = s.projectReviewAccess(r, p)
		return false, review, review
	}
	return false, false, p.IsPubliclyReadable(time.Now().UTC()) && publicProjectRouteAllowed(r, p)
}

func publicProjectRouteAllowed(r *http.Request, p store.Project) bool {
	if !p.WorkingCopy || p.PublishedVersion == nil {
		return true
	}
	requested := strings.TrimSpace(r.PathValue("slug"))
	if requested == "" {
		return true
	}
	if id, err := strconv.ParseInt(requested, 10, 64); err == nil && id == p.ID {
		return true
	}
	published := p.PublishedCopy()
	if requested == published.ResourceKey() || requested == published.ResourceName || requested == published.Slug {
		return true
	}
	for _, previous := range published.SlugHistory {
		if requested == previous {
			return true
		}
	}
	return false
}

func (s *Server) projectResponse(p store.Project, redirected bool, includeBacklinks bool) map[string]any {
	publicBacklinks := []store.PublicProject{}
	if includeBacklinks {
		backlinks := s.store.ProjectBacklinks(p.ID)
		publicBacklinks = make([]store.PublicProject, 0, len(backlinks))
		for _, backlink := range backlinks {
			publicBacklinks = append(publicBacklinks, backlink.Public())
		}
	}
	return map[string]any{"project": p.Public(), "redirected": redirected, "backlinks": publicBacklinks}
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, redirected, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	owner, review, readable := s.canReadProject(r, p)
	if !readable {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	display := p
	if !owner && !review {
		display = p.PublishedCopy()
	}
	if strings.TrimSpace(display.PasswordHash) != "" && !owner && !review && !s.sessions.HasProjectAccess(r, p.ID) {
		public := display.Public()
		public.Text = ""
		public.Images = nil
		public.ImageURLs = nil
		public.ApplicationID = ""
		public.ApplicationURL = ""
		public.ApplicationStatus = ""
		writeJSON(w, http.StatusLocked, map[string]any{"message": "project password required", "password_required": true, "project": public, "redirected": redirected})
		return
	}
	writeJSON(w, http.StatusOK, s.projectResponse(display, redirected, owner || review || !display.HideBacklinks))
}

func (s *Server) unlockProject(w http.ResponseWriter, r *http.Request) {
	p, redirected, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	owner, review, readable := s.canReadProject(r, p)
	if !readable {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	display := p
	if !owner && !review {
		display = p.PublishedCopy()
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(display.PasswordHash) == "" || !auth.CheckPassword(display.PasswordHash, input.Password) {
		s.store.AppendAudit("anonymous", "failure", "project-unlock", strconv.FormatInt(p.ID, 10), map[string]any{"remote_address": s.clientAddress(r)})
		writeError(w, http.StatusUnauthorized, "project password is invalid")
		return
	}
	if err := s.sessions.SetProjectAccess(w, p.ID); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.projectResponse(display, redirected, !display.HideBacklinks))
}
func projectResourceKind(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/api/articles") {
		return "article"
	}
	return "project"
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.parseProjectMultipart(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()

	project, err := projectFromForm(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if password := r.FormValue("project_password"); password != "" {
		if len(password) < 8 {
			writeError(w, http.StatusUnprocessableEntity, "project password must be at least 8 characters")
			return
		}
		project.PasswordHash, err = auth.HashPassword(password)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	libraryImages, err := s.libraryProjectImages(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	metadata, err := newProjectImageMetadata(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	uploadedImages, err := s.saveProjectImages(r.MultipartForm, metadata)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	assetMetadata, err := newProjectAssetMetadata(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	assets, err := s.saveProjectAssets(r.MultipartForm, assetMetadata)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	reusedAssets, err := s.reusedProjectAssets(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	project.Assets, err = mergeProjectAssets(nil, nil, append(reusedAssets, assets...))
	if err != nil {
		s.removeUnusedUploads(assetPaths(assets))
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	baseImages := deduplicateProjectImages(append(libraryImages, uploadedImages...))
	if err := validateProjectContent(project, baseImages, project.Assets); err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	uploadedThumbnail, err := s.saveOptionalImage(r.MultipartForm, "thumbnail", "projects")
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	mediaThumbnailPath, err := s.selectedMediaThumbnailPath(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	thumbnailPath, thumbnailImageID, err := resolveThumbnail(r.MultipartForm, nil, baseImages, uploadedThumbnail, mediaThumbnailPath, "", "", nil)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	images, err := orderedProjectImages(r.MultipartForm, nil, libraryImages, uploadedImages)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	project.Images = images
	project.ThumbnailPath = thumbnailPath
	project.ThumbnailImageID = thumbnailImageID
	created, err := s.store.CreateProject(project)
	if errors.Is(err, store.ErrSlugTaken) {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusConflict, "slug is already in use")
		return
	}
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(uploadedImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(assets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	resourceKind := projectResourceKind(r)
	s.audit(user, "create", resourceKind, strconv.FormatInt(created.ID, 10), map[string]any{"route": created.Public().LinkURL, "status": created.Status})
	writeJSON(w, http.StatusCreated, map[string]any{"message": resourceKind + " created", "project": created.Public()})
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request, user store.User) {
	existing, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	if !s.parseProjectMultipart(w, r) {
		return
	}
	defer r.MultipartForm.RemoveAll()

	replacement, err := projectFromForm(r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	replacement.PasswordHash = existing.PasswordHash
	if r.FormValue("clear_project_password") == "1" || r.FormValue("clear_project_password") == "true" {
		replacement.PasswordHash = ""
	} else if password := r.FormValue("project_password"); password != "" {
		if len(password) < 8 {
			writeError(w, http.StatusUnprocessableEntity, "project password must be at least 8 characters")
			return
		}
		replacement.PasswordHash, err = auth.HashPassword(password)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
	}
	retained, err := retainedProjectImages(r.MultipartForm, existing.Images)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	libraryImages, err := s.libraryProjectImages(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	metadata, err := newProjectImageMetadata(r.MultipartForm)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	newImages, err := s.saveProjectImages(r.MultipartForm, metadata)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	retainedAssets, err := retainedProjectAssets(r.MultipartForm, existing.Assets)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	assetMetadata, err := newProjectAssetMetadata(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	newAssets, err := s.saveProjectAssets(r.MultipartForm, assetMetadata)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	reusedAssets, err := s.reusedProjectAssets(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	replacement.Assets, err = mergeProjectAssets(existing.Assets, retainedAssets, append(reusedAssets, newAssets...))
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	added := deduplicateProjectImages(append(libraryImages, newImages...))
	baseImages := deduplicateProjectImages(append(append([]store.ProjectImage(nil), retained...), added...))
	if err := validateProjectContent(replacement, baseImages, replacement.Assets); err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	uploadedThumbnail, err := s.saveOptionalImage(r.MultipartForm, "thumbnail", "projects")
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	mediaThumbnailPath, err := s.selectedMediaThumbnailPath(r.MultipartForm)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	thumbnailPath, thumbnailImageID, err := resolveThumbnail(r.MultipartForm, retained, added, uploadedThumbnail, mediaThumbnailPath, existing.ThumbnailPath, existing.ThumbnailImageID, existing.Images)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	images, err := orderedProjectImages(r.MultipartForm, retained, libraryImages, newImages)
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	replacement.Images = images
	replacement.ThumbnailPath = thumbnailPath
	replacement.ThumbnailImageID = thumbnailImageID
	preserveRedirect := true
	if raw := strings.TrimSpace(r.FormValue("preserve_redirect")); raw != "" {
		preserveRedirect = raw != "0" && !strings.EqualFold(raw, "false")
	}
	updated, err := s.store.UpdateProjectWithRedirect(existing.ID, replacement, preserveRedirect)
	if errors.Is(err, store.ErrSlugTaken) {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusConflict, "slug is already in use")
		return
	}
	if err != nil {
		s.removeUnusedUploads(projectImagePaths(newImages))
		removeUpload(s.config.DataDir, uploadedThumbnail)
		s.removeUnusedUploads(assetPaths(newAssets))
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.removeUnusedUploads(removedImagePaths(existing.AllStoredPaths(), updated.AllStoredPaths()))
	s.reconcilePublicHouseOrbitSettings()
	resourceKind := projectResourceKind(r)
	s.audit(user, "update", resourceKind, strconv.FormatInt(updated.ID, 10), map[string]any{"route": updated.Public().LinkURL, "status": updated.Status})
	writeJSON(w, http.StatusOK, map[string]any{"message": resourceKind + " updated", "project": updated.Public()})
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request, user store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	deleted, err := s.store.DeleteProject(project.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.removeUnusedUploads(deleted.AllStoredPaths())
	s.reconcilePublicHouseOrbitSettings()
	resourceKind := projectResourceKind(r)
	s.audit(user, "delete", resourceKind, strconv.FormatInt(deleted.ID, 10), map[string]any{"title": deleted.Title})
	writeJSON(w, http.StatusOK, map[string]string{"message": resourceKind + " deleted"})
}

func (s *Server) duplicateProject(w http.ResponseWriter, r *http.Request, user store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	if project.Slug != "" {
		base := project.Slug + "-copy"
		project.Slug = base
		for n := 2; ; n++ {
			if _, _, err := s.store.ProjectBySlug(project.Slug); errors.Is(err, store.ErrNotFound) {
				break
			}
			project.Slug = fmt.Sprintf("%s-%d", base, n)
		}
	}

	// Duplicated projects reuse the same immutable media records instead of copying bytes.
	project.ID = 0
	project.ResourceName = ""
	project.SlugHistory = nil
	project.Title += " copy"
	project.Status = store.ProjectStatusDraft
	created, err := s.store.CreateProject(project)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "duplicate", "project", strconv.FormatInt(created.ID, 10), map[string]any{"source_id": project.ID})
	writeJSON(w, http.StatusCreated, map[string]any{"project": created.Public()})
}

func (s *Server) parseProjectMultipart(w http.ResponseWriter, r *http.Request) bool {
	return s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 16<<20, "invalid project form")
}

func projectFromForm(r *http.Request) (store.Project, error) {
	projectType, err := parseProjectType(r.FormValue("type"))
	if err != nil {
		return store.Project{}, err
	}
	status, err := parseProjectStatus(r.FormValue("status"))
	if err != nil {
		return store.Project{}, err
	}
	collectionView, err := parseCollectionView(r.FormValue("collection_view"))
	if err != nil {
		return store.Project{}, err
	}
	readingMode, err := parseReadingMode(r.FormValue("reading_mode"))
	if err != nil {
		return store.Project{}, err
	}
	artifactLayout, err := parseArtifactLayout(r.FormValue("artifact_layout"))
	if err != nil {
		return store.Project{}, err
	}
	artifactSubtype, err := parseArtifactSubtype(r.FormValue("artifact_subtype"))
	if err != nil {
		return store.Project{}, err
	}
	publishAt, err := parseOptionalTime(r.FormValue("publish_at"))
	if err != nil {
		return store.Project{}, errors.New("scheduled publication time is invalid")
	}
	if status == store.ProjectStatusScheduled && publishAt.IsZero() {
		return store.Project{}, errors.New("scheduled projects require a publication time")
	}
	sortOrder := 0
	if raw := strings.TrimSpace(r.FormValue("sort_order")); raw != "" {
		sortOrder, err = strconv.Atoi(raw)
		if err != nil || sortOrder < 0 || sortOrder > 1000000 {
			return store.Project{}, errors.New("sort order must be a positive number")
		}
	}
	project := store.Project{
		WorkingCopy: strings.EqualFold(strings.TrimSpace(r.FormValue("working_copy")), "true") || strings.TrimSpace(r.FormValue("working_copy")) == "1",
		Slug:        strings.TrimSpace(r.FormValue("slug")), Title: strings.TrimSpace(r.FormValue("title")),
		DateYear: strings.TrimSpace(r.FormValue("date_year")), Description: strings.TrimSpace(r.FormValue("description")),
		Text: strings.TrimSpace(r.FormValue("text")), Type: projectType, Status: status, PublishAt: publishAt,
		SortOrder: sortOrder, Group: strings.TrimSpace(r.FormValue("group")), CollectionView: collectionView, ReadingMode: readingMode, ArtifactLayout: artifactLayout, ArtifactSubtype: artifactSubtype,
		ApplicationID: strings.TrimSpace(r.FormValue("application_id")), ApplicationURL: strings.TrimSpace(r.FormValue("application_url")), ApplicationStatus: strings.ToLower(strings.TrimSpace(r.FormValue("application_status"))),
		HideArtifactImageInfo: strings.EqualFold(strings.TrimSpace(r.FormValue("hide_artifact_image_info")), "true") || strings.TrimSpace(r.FormValue("hide_artifact_image_info")) == "1",
		HideBacklinks:         strings.EqualFold(strings.TrimSpace(r.FormValue("hide_backlinks")), "true") || strings.TrimSpace(r.FormValue("hide_backlinks")) == "1",
		PasswordHint:          strings.TrimSpace(r.FormValue("password_hint")),
		ParentProjectID:       parseOptionalInt64(r.FormValue("parent_project_id")),
		PreviousProjectID:     parseOptionalInt64(r.FormValue("previous_project_id")),
		NextProjectID:         parseOptionalInt64(r.FormValue("next_project_id")),
	}
	if strings.HasPrefix(r.URL.Path, "/api/articles") {
		project.Type = store.ProjectTypeArticle
	}
	if raw := strings.TrimSpace(r.FormValue("related_project_ids")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &project.RelatedProjectIDs); err != nil {
			return store.Project{}, errors.New("related projects are invalid")
		}
	}
	if project.Title == "" && project.Type == store.ProjectTypeArtifact {
		project.Title = "untitled"
	}
	if project.Title == "" {
		return store.Project{}, errors.New("title is required")
	}
	if err := store.ValidateSlug(project.Slug); err != nil {
		return store.Project{}, err
	}
	if project.Type == store.ProjectTypeApplication {
		switch project.ApplicationStatus {
		case "":
			project.ApplicationStatus = store.ApplicationStatusOffline
		case store.ApplicationStatusOnline, store.ApplicationStatusStarting, store.ApplicationStatusOffline, store.ApplicationStatusUnavailable:
		default:
			return store.Project{}, errors.New("application status must be online, starting, offline, or unavailable")
		}
		if project.ApplicationURL != "" {
			parsed, parseErr := url.ParseRequestURI(project.ApplicationURL)
			if parseErr != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return store.Project{}, errors.New("application URL must be an absolute HTTP or HTTPS URL")
			}
		}
	}
	if len(project.ApplicationID) > 160 || len(project.ApplicationURL) > 2048 {
		return store.Project{}, errors.New("application binding is too long")
	}
	if len(project.Title) > 160 || len(project.DateYear) > 80 || len(project.Description) > 20000 || len(project.Text) > 100000 || len(project.Group) > 120 || len(project.PasswordHint) > 240 {
		return store.Project{}, errors.New("one or more fields are too long")
	}
	return project, nil
}

func parseOptionalTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, errors.New("invalid time")
}

func parseOptionalInt64(raw string) int64 {
	value, _ := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if value < 0 {
		return 0
	}
	return value
}

func parseProjectType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "article":
		return store.ProjectTypeArticle, nil
	case "document":
		return store.ProjectTypeDocument, nil
	case "collection":
		return store.ProjectTypeCollection, nil
	case "artifact":
		return store.ProjectTypeArtifact, nil
	case "application":
		return store.ProjectTypeApplication, nil
	default:
		return "", errors.New("project type must be Article, Document, Collection, Artifact, or Application")
	}
}

func parseProjectStatus(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "draft":
		return store.ProjectStatusDraft, nil
	case "published":
		return store.ProjectStatusPublished, nil
	case "unlisted":
		return store.ProjectStatusUnlisted, nil
	case "scheduled":
		return store.ProjectStatusScheduled, nil
	case "archived":
		return store.ProjectStatusArchived, nil
	default:
		return "", errors.New("status must be Draft, Published, Unlisted, Scheduled, or Archived")
	}
}

func parseCollectionView(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "slideshow":
		return store.CollectionViewSlideshow, nil
	case "vertical":
		return store.CollectionViewVertical, nil
	case "grid":
		return store.CollectionViewGrid, nil
	case "contactsheet", "contact-sheet", "contact sheet":
		return store.CollectionViewContactSheet, nil
	case "interspersed":
		return store.CollectionViewInterspersed, nil
	default:
		return "", errors.New("collection view is invalid")
	}
}

func parseReadingMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "paged":
		return store.ReadingModePaged, nil
	case "continuous":
		return store.ReadingModeContinuous, nil
	default:
		return "", errors.New("reading mode must be Paged or Continuous")
	}
}

func parseArtifactLayout(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "sidebyside", "side-by-side", "side by side", "horizontal":
		return store.ArtifactLayoutSideBySide, nil
	case "stacked", "vertical":
		return store.ArtifactLayoutStacked, nil
	default:
		return "", errors.New("artifact layout must be side by side or stacked")
	}
}

func parseArtifactSubtype(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case store.ArtifactSubtypeImage:
		return store.ArtifactSubtypeImage, nil
	case store.ArtifactSubtypeAudio:
		return store.ArtifactSubtypeAudio, nil
	case store.ArtifactSubtypeFile, "document":
		return store.ArtifactSubtypeFile, nil
	default:
		return "", errors.New("artifact subtype must be image, audio, or file")
	}
}

func validateProjectContent(project store.Project, images []store.ProjectImage, assets []store.ProjectAsset) error {
	imageCount := len(images)
	assetCount := len(assets)
	if project.Type == store.ProjectTypeArtifact {
		subtype := project.ArtifactSubtype
		if subtype == "" {
			subtype = store.ArtifactSubtypeImage
			if assetCount > 0 {
				if assets[0].Kind == store.AssetKindAudio {
					subtype = store.ArtifactSubtypeAudio
				} else {
					subtype = store.ArtifactSubtypeFile
				}
			}
		}
		switch subtype {
		case store.ArtifactSubtypeImage:
			if imageCount > 3 {
				return errors.New("image artifacts support up to three images")
			}
			if assetCount > 0 {
				return errors.New("image artifacts cannot contain audio or file assets")
			}
		case store.ArtifactSubtypeAudio:
			if imageCount > 0 {
				return errors.New("audio artifacts cannot contain project images; use a dedicated thumbnail instead")
			}
			if assetCount > 1 {
				return errors.New("audio artifacts support one audio asset")
			}
			if assetCount == 1 && assets[0].Kind != store.AssetKindAudio {
				return errors.New("audio artifacts require an audio asset")
			}
		case store.ArtifactSubtypeFile:
			if imageCount > 0 {
				return errors.New("file artifacts cannot contain project images; use a dedicated thumbnail instead")
			}
			if assetCount > 1 {
				return errors.New("file artifacts support one file asset")
			}
			if assetCount == 1 && assets[0].Kind == store.AssetKindAudio {
				return errors.New("file artifacts cannot use an audio asset")
			}
		}
	}
	if project.Status == store.ProjectStatusDraft {
		return nil
	}
	switch project.Type {
	case store.ProjectTypeArtifact:
		if imageCount < 1 && assetCount < 1 {
			return errors.New("add an image, file, or audio asset before publishing")
		}
	case store.ProjectTypeApplication:
		if strings.TrimSpace(project.ApplicationURL) == "" {
			return errors.New("applications require a public URL before publishing")
		}
		if strings.TrimSpace(project.Text) == "" {
			return errors.New("content is required before publishing")
		}
	case store.ProjectTypeCollection:
		if strings.TrimSpace(project.Text) == "" {
			return errors.New("content is required before publishing")
		}
		if imageCount < 1 {
			return errors.New("collections require at least one image before publishing")
		}
	default:
		if strings.TrimSpace(project.Text) == "" {
			return errors.New("content is required before publishing")
		}
	}
	return nil
}

type projectImageInput struct {
	ID            string  `json:"id,omitempty"`
	URL           string  `json:"url,omitempty"`
	Title         string  `json:"title,omitempty"`
	Description   string  `json:"description,omitempty"`
	Date          string  `json:"date,omitempty"`
	AltText       string  `json:"alt_text,omitempty"`
	FocalX        float64 `json:"focal_x,omitempty"`
	FocalY        float64 `json:"focal_y,omitempty"`
	ArticleLayout string  `json:"article_layout,omitempty"`
}

func cleanImageMetadata(input projectImageInput) (store.ProjectImage, error) {
	input.ID = strings.TrimSpace(input.ID)
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.Date = strings.TrimSpace(input.Date)
	input.AltText = strings.TrimSpace(input.AltText)
	input.ArticleLayout = strings.ToLower(strings.TrimSpace(input.ArticleLayout))
	switch input.ArticleLayout {
	case "left", "right", "wide", "full", "center":
	default:
		input.ArticleLayout = "center"
	}
	if len(input.ID) > 160 || len(input.Title) > 240 || len(input.Description) > 5000 || len(input.Date) > 120 || len(input.AltText) > 1000 {
		return store.ProjectImage{}, errors.New("an image field is too long")
	}
	if input.FocalX <= 0 || input.FocalX > 100 {
		input.FocalX = 50
	}
	if input.FocalY <= 0 || input.FocalY > 100 {
		input.FocalY = 50
	}
	return store.ProjectImage{ID: input.ID, Title: input.Title, Description: input.Description, Date: input.Date, AltText: input.AltText, FocalX: input.FocalX, FocalY: input.FocalY, ArticleLayout: input.ArticleLayout}, nil
}

func newProjectImageMetadata(form *multipart.Form) ([]store.ProjectImage, error) {
	fileCount := len(form.File["images"]) + len(form.File["image"])
	metadata := make([]store.ProjectImage, fileCount)
	for index := range metadata {
		metadata[index].FocalX = 50
		metadata[index].FocalY = 50
	}
	values := form.Value["new_image_metadata"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		return metadata, nil
	}
	var input []projectImageInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &input); err != nil {
		return nil, errors.New("new image metadata is invalid")
	}
	if len(input) != fileCount {
		return nil, errors.New("new image metadata does not match the uploaded images")
	}
	for index, item := range input {
		image, err := cleanImageMetadata(item)
		if err != nil {
			return nil, err
		}
		metadata[index] = image
	}
	return metadata, nil
}

func retainedProjectImages(form *multipart.Form, existing []store.ProjectImage) ([]store.ProjectImage, error) {
	values := form.Value["existing_images"]
	if len(values) == 0 {
		legacyURLs, provided := form.Value["keep_image_url"]
		if !provided {
			return append([]store.ProjectImage(nil), existing...), nil
		}
		input := make([]projectImageInput, 0, len(legacyURLs))
		for _, imageURL := range legacyURLs {
			input = append(input, projectImageInput{URL: imageURL})
		}
		contents, _ := json.Marshal(input)
		values = []string{string(contents)}
	}
	var input []projectImageInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &input); err != nil {
		return nil, errors.New("existing image data is invalid")
	}
	available := make(map[string]store.ProjectImage, len(existing))
	for _, image := range existing {
		available[publicUploadURL(image.Path)] = image
	}
	out := make([]store.ProjectImage, 0, len(input))
	seen := make(map[string]struct{}, len(input))
	for _, item := range input {
		image, ok := available[strings.TrimSpace(item.URL)]
		if !ok {
			return nil, errors.New("one or more retained images do not belong to this project")
		}
		if _, duplicate := seen[image.Path]; duplicate {
			continue
		}
		metadata, err := cleanImageMetadata(item)
		if err != nil {
			return nil, err
		}
		metadata.Path = image.Path
		metadata.Width = image.Width
		metadata.Height = image.Height
		metadata.SizeBytes = image.SizeBytes
		metadata.ProcessingStatus = image.ProcessingStatus
		metadata.SHA256 = image.SHA256
		metadata.ColorProfile = image.ColorProfile
		metadata.CapturedAt = image.CapturedAt
		metadata.Camera = image.Camera
		metadata.Lens = image.Lens
		metadata.Exposure = image.Exposure
		metadata.ISO = image.ISO
		metadata.Derivatives = append([]store.ImageDerivative(nil), image.Derivatives...)
		if metadata.ID == "" {
			metadata.ID = image.ID
		}
		out = append(out, metadata)
		seen[image.Path] = struct{}{}
	}
	return out, nil
}

func (s *Server) libraryProjectImages(form *multipart.Form) ([]store.ProjectImage, error) {
	values := form.Value["library_images"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		return nil, nil
	}
	var input []projectImageInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &input); err != nil {
		return nil, errors.New("media library image data is invalid")
	}
	out := make([]store.ProjectImage, 0, len(input))
	for _, item := range input {
		path := strings.TrimPrefix(strings.TrimSpace(item.URL), "/uploads/")
		asset, err := s.store.MediaAssetByPath(path)
		if err != nil {
			return nil, errors.New("one or more media library images are unavailable")
		}
		metadata, err := cleanImageMetadata(item)
		if err != nil {
			return nil, err
		}
		metadata.Path = asset.Path
		if metadata.ID == "" {
			metadata.ID = strings.ToLower(randomFilename())
		}
		metadata.Width = asset.Width
		metadata.Height = asset.Height
		metadata.SizeBytes = asset.SizeBytes
		metadata.ProcessingStatus = asset.ProcessingStatus
		metadata.SHA256 = asset.SHA256
		metadata.ColorProfile = asset.ColorProfile
		metadata.Derivatives = append([]store.ImageDerivative(nil), asset.Derivatives...)
		out = append(out, metadata)
	}
	return deduplicateProjectImages(out), nil
}

func orderedProjectImages(form *multipart.Form, existing, library, uploaded []store.ProjectImage) ([]store.ProjectImage, error) {
	fallback := deduplicateProjectImages(append(append(append([]store.ProjectImage(nil), existing...), library...), uploaded...))
	values := form.Value["image_sequence"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		return fallback, nil
	}
	var sequence []string
	if err := json.Unmarshal([]byte(values[len(values)-1]), &sequence); err != nil {
		return nil, errors.New("image sequence is invalid")
	}
	existingByID := make(map[string]store.ProjectImage, len(existing))
	for _, image := range existing {
		existingByID[image.ID] = image
	}
	out := make([]store.ProjectImage, 0, len(fallback))
	seen := make(map[string]struct{}, len(fallback))
	appendImage := func(key string, image store.ProjectImage) {
		if _, duplicate := seen[key]; duplicate {
			return
		}
		seen[key] = struct{}{}
		out = append(out, image)
	}
	for _, raw := range sequence {
		token := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(token, "existing:"):
			id := strings.TrimPrefix(token, "existing:")
			image, ok := existingByID[id]
			if !ok {
				return nil, errors.New("image sequence references an unavailable existing image")
			}
			appendImage("existing:"+id, image)
		case strings.HasPrefix(token, "library:"):
			index, err := strconv.Atoi(strings.TrimPrefix(token, "library:"))
			if err != nil || index < 0 || index >= len(library) {
				return nil, errors.New("image sequence references an unavailable library image")
			}
			appendImage(fmt.Sprintf("library:%d", index), library[index])
		case strings.HasPrefix(token, "new:"):
			index, err := strconv.Atoi(strings.TrimPrefix(token, "new:"))
			if err != nil || index < 0 || index >= len(uploaded) {
				return nil, errors.New("image sequence references an unavailable uploaded image")
			}
			appendImage(fmt.Sprintf("new:%d", index), uploaded[index])
		default:
			return nil, errors.New("image sequence contains an unsupported entry")
		}
	}
	for _, image := range existing {
		appendImage("existing:"+image.ID, image)
	}
	for index, image := range library {
		appendImage(fmt.Sprintf("library:%d", index), image)
	}
	for index, image := range uploaded {
		appendImage(fmt.Sprintf("new:%d", index), image)
	}
	return out, nil
}

func deduplicateProjectImages(images []store.ProjectImage) []store.ProjectImage {
	// Media deduplication is a storage concern. A project may intentionally
	// reference the same underlying asset more than once in its sequence.
	out := make([]store.ProjectImage, 0, len(images))
	for _, image := range images {
		if strings.TrimSpace(image.Path) != "" {
			out = append(out, image)
		}
	}
	return out
}

func (s *Server) selectedMediaThumbnailPath(form *multipart.Form) (string, error) {
	raw := strings.TrimSpace(lastFormValue(form, "thumbnail_media_id"))
	if raw == "" {
		return "", nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return "", errors.New("selected thumbnail media is invalid")
	}
	asset, err := s.store.MediaAssetByID(id)
	if errors.Is(err, store.ErrNotFound) {
		return "", errors.New("selected thumbnail media no longer exists")
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(asset.Path) == "" || strings.EqualFold(asset.ProcessingStatus, "failed") {
		return "", errors.New("selected thumbnail media is unavailable")
	}
	return asset.Path, nil
}

func resolveThumbnail(form *multipart.Form, retained, added []store.ProjectImage, uploaded, mediaPath, currentPath, currentID string, existing []store.ProjectImage) (string, string, error) {
	if uploaded != "" {
		return uploaded, "", nil
	}
	if mediaPath != "" {
		return mediaPath, "", nil
	}
	if values := form.Value["thumbnail_existing_id"]; len(values) > 0 {
		raw := strings.TrimSpace(values[len(values)-1])
		if raw != "" {
			for _, image := range retained {
				if image.ID == raw {
					return image.Path, image.ID, nil
				}
			}
			return "", "", errors.New("the selected thumbnail is not a retained project image")
		}
	}
	if values := form.Value["thumbnail_existing_url"]; len(values) > 0 {
		raw := strings.TrimSpace(values[len(values)-1])
		if raw != "" {
			for _, image := range retained {
				if publicUploadURL(image.Path) == raw {
					return image.Path, image.ID, nil
				}
			}
			return "", "", errors.New("the selected thumbnail is not a retained project image")
		}
	}
	if values := form.Value["thumbnail_new_index"]; len(values) > 0 && strings.TrimSpace(values[len(values)-1]) != "" {
		index, err := strconv.Atoi(strings.TrimSpace(values[len(values)-1]))
		if err != nil || index < 0 || index >= len(added) {
			return "", "", errors.New("the selected uploaded thumbnail is invalid")
		}
		return added[index].Path, added[index].ID, nil
	}
	if currentID != "" {
		for _, image := range append(append([]store.ProjectImage(nil), retained...), added...) {
			if image.ID == currentID {
				return image.Path, image.ID, nil
			}
		}
	}
	currentWasImage := false
	for _, image := range existing {
		if image.Path == currentPath {
			currentWasImage = true
			break
		}
	}
	if currentPath != "" {
		if !currentWasImage {
			return currentPath, "", nil
		}
		for _, image := range append(append([]store.ProjectImage(nil), retained...), added...) {
			if image.Path == currentPath {
				return currentPath, image.ID, nil
			}
		}
	}
	if len(retained) > 0 {
		return retained[0].Path, retained[0].ID, nil
	}
	if len(added) > 0 {
		return added[0].Path, added[0].ID, nil
	}
	return "", "", nil
}

func lastFormValue(form *multipart.Form, key string) string {
	values := form.Value[key]
	if len(values) == 0 {
		return ""
	}
	return values[len(values)-1]
}

func projectImagePaths(images []store.ProjectImage) []string {
	out := make([]string, 0, len(images))
	for _, image := range images {
		if image.Path != "" {
			out = append(out, image.Path)
		}
	}
	return out
}

func removedImagePaths(existing, retained []string) []string {
	kept := make(map[string]struct{}, len(retained))
	for _, imagePath := range retained {
		kept[imagePath] = struct{}{}
	}
	out := []string{}
	for _, imagePath := range existing {
		if _, ok := kept[imagePath]; !ok {
			out = append(out, imagePath)
		}
	}
	return out
}
