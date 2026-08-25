package httpapi

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/store"
)

func (s *Server) listProjectRevisions(w http.ResponseWriter, r *http.Request, _ store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	revisions := s.store.ProjectRevisions(project.ID)
	type revisionResponse struct {
		ID                 int64                      `json:"id"`
		Label              string                     `json:"label"`
		CreatedAt          time.Time                  `json:"created_at"`
		Project            store.PublicProject        `json:"project"`
		ContentMemberships []store.ResourceMembership `json:"content_memberships,omitempty"`
	}
	out := make([]revisionResponse, 0, len(revisions))
	for _, revision := range revisions {
		out = append(out, revisionResponse{ID: revision.ID, Label: revision.Label, CreatedAt: revision.CreatedAt, Project: revision.Snapshot.Public(), ContentMemberships: revision.ContentMemberships})
	}
	writeJSON(w, http.StatusOK, map[string]any{"revisions": out})
}

func (s *Server) restoreProjectRevision(w http.ResponseWriter, r *http.Request, user store.User) {
	project, _, ok := s.projectFromPath(w, r)
	if !ok {
		return
	}
	revisionID, err := strconv.ParseInt(r.PathValue("revision"), 10, 64)
	if err != nil || revisionID < 1 {
		writeError(w, http.StatusBadRequest, "revision is invalid")
		return
	}
	restored, err := s.store.RestoreProjectRevision(project.ID, revisionID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "revision not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "restore", "project-revision", strconv.FormatInt(revisionID, 10), map[string]any{"project_id": project.ID})
	writeJSON(w, http.StatusOK, map[string]any{"message": "revision restored", "project": restored.Public()})
}

func (s *Server) listAboutRevisions(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"revisions": s.store.AboutRevisions()})
}

func (s *Server) restoreAboutRevision(w http.ResponseWriter, r *http.Request, user store.User) {
	revisionID, err := strconv.ParseInt(r.PathValue("revision"), 10, 64)
	if err != nil || revisionID < 1 {
		writeError(w, http.StatusBadRequest, "revision is invalid")
		return
	}
	restored, err := s.store.RestoreAboutRevision(revisionID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "revision not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "restore", "about-revision", strconv.FormatInt(revisionID, 10), nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "about revision restored", "about": restored, "public": restored.Public()})
}

func (s *Server) listMedia(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"media": s.store.MediaAssets()})
}

func (s *Server) uploadMedia(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 16<<20, "invalid media upload") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := append([]*multipart.FileHeader(nil), r.MultipartForm.File["images"]...)
	files = append(files, r.MultipartForm.File["image"]...)
	if len(files) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "select at least one image")
		return
	}
	// Serialize filesystem/MediaAsset mutations so orphan collection and file
	// replacement never observe a half-finished upload.
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	assets := make([]store.PublicMediaAsset, 0, len(files))
	deduplicated := 0
	for _, file := range files {
		path, err := s.saveImage(file, "media")
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		asset, duplicate, err := s.registerProcessedMedia(path, file.Filename, "", "")
		if err != nil {
			// registerProcessedMedia compensates the original and derivative files
			// when the SQLite registration fails.
			s.internalError(w, err)
			return
		}
		if duplicate {
			deduplicated++
		}
		assets = append(assets, s.publicMediaAsset(asset))
	}
	message := "media uploaded"
	if deduplicated > 0 {
		message = fmt.Sprintf("media uploaded; %d duplicate file(s) reused", deduplicated)
	}
	s.audit(user, "upload", "media", "", map[string]any{"count": len(assets), "deduplicated": deduplicated})
	writeJSON(w, http.StatusCreated, map[string]any{"message": message, "media": assets, "deduplicated": deduplicated})
}

func (s *Server) replaceMedia(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "media id is invalid")
		return
	}
	if !s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 16<<20, "invalid replacement upload") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := append([]*multipart.FileHeader(nil), r.MultipartForm.File["image"]...)
	files = append(files, r.MultipartForm.File["images"]...)
	if len(files) != 1 {
		writeError(w, http.StatusUnprocessableEntity, "select exactly one replacement image")
		return
	}

	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	asset, err := s.store.MediaAssetByID(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	temporaryPath, err := s.saveImage(files[0], "media-replacements")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	defer removeUpload(s.config.DataDir, temporaryPath)
	if !strings.EqualFold(filepath.Ext(temporaryPath), filepath.Ext(asset.Path)) {
		writeError(w, http.StatusUnprocessableEntity, "replacement image must use the same file type as the original")
		return
	}

	// Move the complete current physical representation out of the public tree
	// before touching it. If processing or SQLite persistence fails we remove the
	// replacement and atomically restore the old original/derivatives/poster.
	quarantine, err := s.quarantineUploadPaths(storedPathsForMedia(asset)...)
	if err != nil {
		s.internalError(w, err)
		return
	}
	committed := false
	defer func() {
		if !committed {
			quarantine.rollback()
		}
	}()

	temporaryAbsolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(temporaryPath))
	currentAbsolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path))
	if err := os.MkdirAll(filepath.Dir(currentAbsolute), 0o750); err != nil {
		s.internalError(w, err)
		return
	}
	if err := os.Rename(temporaryAbsolute, currentAbsolute); err != nil {
		s.internalError(w, err)
		return
	}
	processed := s.processSavedImage(asset.Path)
	if processed.SizeBytes <= 0 || processed.Width <= 0 || processed.Height <= 0 {
		removeUpload(s.config.DataDir, asset.Path)
		s.removeProcessedImage(processed.Derivatives, processed.PosterPath)
		writeError(w, http.StatusUnprocessableEntity, "replacement image could not be processed")
		return
	}
	updated, err := s.store.ReplaceMediaAssetFile(id, files[0].Filename, processed.Width, processed.Height, processed.SizeBytes, processed.Status, processed.SHA256, processed.ColorProfile, processed.Derivatives, processed.Animated, processed.FrameCount, processed.DurationMS, processed.PosterPath)
	if err != nil {
		removeUpload(s.config.DataDir, asset.Path)
		s.removeProcessedImage(processed.Derivatives, processed.PosterPath)
		s.internalError(w, err)
		return
	}
	if err := quarantine.commit(); err != nil {
		// Durable state already points at the replacement. A failed quarantine
		// purge is safe and will be surfaced by the orphan scanner.
		s.config.Logger.Warn("could not purge media replacement quarantine", "error", err)
	}
	committed = true
	s.audit(user, "replace", "media", strconv.FormatInt(id, 10), map[string]any{"sha256": updated.SHA256})
	writeJSON(w, http.StatusOK, map[string]any{"message": "media file replaced", "media": s.publicMediaAsset(updated)})
}

func (s *Server) deleteMedia(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "media id is invalid")
		return
	}
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	asset, err := s.store.MediaAssetByID(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if s.store.IsMediaPathUsed(asset.Path) {
		writeError(w, http.StatusConflict, "media asset is still in use")
		return
	}
	quarantine, err := s.quarantineUploadPaths(storedPathsForMedia(asset)...)
	if err != nil {
		s.internalError(w, err)
		return
	}
	deleted, err := s.store.DeleteMediaAssets([]int64{id})
	if err != nil {
		quarantine.rollback()
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err := quarantine.commit(); err != nil {
		s.config.Logger.Warn("could not purge deleted media quarantine", "error", err)
	}
	path := asset.Path
	if len(deleted) == 1 {
		path = deleted[0].Path
	}
	s.audit(user, "delete", "media", strconv.FormatInt(id, 10), map[string]any{"path": path})
	writeJSON(w, http.StatusOK, map[string]string{"message": "media deleted"})
}

type archiveMissingUploadError struct {
	Path string
}

func (e archiveMissingUploadError) Error() string {
	return fmt.Sprintf("archive export blocked: required upload %s is missing; run archive repair before exporting", e.Path)
}

func archiveRequiredOriginalPaths(content store.ContentExport) map[string]struct{} {
	required := map[string]struct{}{}
	add := func(raw string) {
		path := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(raw), "/"))
		if path != "" {
			required[path] = struct{}{}
		}
	}
	add(content.OwnerAvatarPath)
	add(content.About.ImagePath)
	add(content.About.DraftImagePath)
	for _, asset := range content.MediaAssets {
		add(asset.Path)
	}
	addProject := func(project store.Project) {
		for _, image := range project.Images {
			add(image.Path)
		}
		for _, asset := range project.Assets {
			add(asset.Path)
			for _, version := range asset.Versions {
				add(version.Path)
			}
		}
		if project.PublishedVersion != nil {
			for _, image := range project.PublishedVersion.Images {
				add(image.Path)
			}
			for _, asset := range project.PublishedVersion.Assets {
				add(asset.Path)
				for _, version := range asset.Versions {
					add(version.Path)
				}
			}
		}
	}
	for _, project := range content.Projects {
		addProject(project)
	}
	return required
}

func missingArchiveStoragePaths(content store.ContentExport, uploadsRoot string) []string {
	paths := map[string]struct{}{}
	add := func(raw string) {
		path := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(raw), "/"))
		if path != "" {
			paths[path] = struct{}{}
		}
	}
	add(content.OwnerAvatarPath)
	add(content.About.ImagePath)
	add(content.About.DraftImagePath)
	for _, asset := range content.MediaAssets {
		add(asset.Path)
		add(asset.PosterPath)
		for _, derivative := range asset.Derivatives {
			add(derivative.Path)
		}
	}
	for _, project := range content.Projects {
		for _, path := range project.AllStoredPaths() {
			add(path)
		}
	}
	missing := make([]string, 0)
	for path := range paths {
		info, err := os.Stat(filepath.Join(uploadsRoot, filepath.FromSlash(path)))
		if err != nil || info.IsDir() {
			missing = append(missing, path)
		}
	}
	sort.Strings(missing)
	return missing
}

func (s *Server) writeAccountArchive(destination io.Writer) error {
	archive := zip.NewWriter(destination)
	content := s.store.ContentExport()
	manifest, err := json.MarshalIndent(content, "", "  ")
	if err != nil {
		_ = archive.Close()
		return err
	}
	entry, err := archive.Create("content.json")
	if err != nil {
		_ = archive.Close()
		return err
	}
	if _, err := entry.Write(manifest); err != nil {
		_ = archive.Close()
		return err
	}

	seen := map[string]struct{}{}
	required := archiveRequiredOriginalPaths(content)
	paths := []string{content.OwnerAvatarPath, content.About.ImagePath, content.About.DraftImagePath, "site/favicon.ico"}
	for _, publicAsset := range s.store.MediaAssets() {
		asset, err := s.store.MediaAssetByID(publicAsset.ID)
		if err != nil {
			continue
		}
		paths = append(paths, asset.Path, asset.PosterPath)
		for _, derivative := range asset.Derivatives {
			paths = append(paths, derivative.Path)
		}
	}
	for _, project := range s.store.Projects(true) {
		paths = append(paths, project.AllStoredPaths()...)
	}
	for _, rawPath := range paths {
		clean := filepath.ToSlash(strings.TrimPrefix(rawPath, "/"))
		if clean == "" {
			continue
		}
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(clean))
		file, err := os.Open(absolute)
		if err != nil {
			if _, mustExist := required[clean]; mustExist {
				_ = archive.Close()
				return archiveMissingUploadError{Path: clean}
			}
			continue
		}
		zipEntry, createErr := archive.Create("uploads/" + clean)
		if createErr == nil {
			_, createErr = io.Copy(zipEntry, file)
		}
		_ = file.Close()
		if createErr != nil {
			_ = archive.Close()
			return createErr
		}
	}
	return archive.Close()
}

func (s *Server) exportAccountContent(w http.ResponseWriter, r *http.Request, _ store.User) {
	temporary, err := os.CreateTemp("", "neworigami-site-archive-*.zip")
	if err != nil {
		s.internalError(w, err)
		return
	}
	name := temporary.Name()
	defer os.Remove(name)
	defer temporary.Close()
	if err := s.writeAccountArchive(temporary); err != nil {
		var missing archiveMissingUploadError
		if errors.As(err, &missing) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		s.config.Logger.Error("site archive export failed", "error", err)
		s.internalError(w, err)
		return
	}
	if _, err := temporary.Seek(0, io.SeekStart); err != nil {
		s.internalError(w, err)
		return
	}
	info, err := temporary.Stat()
	if err != nil {
		s.internalError(w, err)
		return
	}
	archiveName := strings.TrimSpace(r.URL.Query().Get("filename"))
	archiveName = strings.TrimSuffix(archiveName, ".zip")
	archiveName = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, archiveName)
	archiveName = strings.Trim(archiveName, "-_")
	if archiveName == "" {
		archiveName = "flowerpress-" + time.Now().Format("15-04-05-02012006")
	}
	if len(archiveName) > 80 {
		archiveName = archiveName[:80]
	}
	filename := archiveName + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Transfer-Encoding", "binary")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	http.ServeContent(w, r, filename, info.ModTime(), temporary)
}

func safeArchivePath(name string) (string, bool) {
	name = filepath.ToSlash(strings.TrimSpace(name))
	if !strings.HasPrefix(name, "uploads/") {
		return "", false
	}
	clean := filepath.Clean(strings.TrimPrefix(name, "uploads/"))
	if clean == "." || clean == "" || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", false
	}
	return clean, true
}

func (s *Server) restoreArchiveReader(w http.ResponseWriter, archive *zip.Reader, user store.User) bool {
	if len(archive.File) > 100000 {
		writeError(w, http.StatusRequestEntityTooLarge, "restore archive contains too many entries")
		return false
	}
	var expanded uint64
	for _, item := range archive.File {
		expanded += item.UncompressedSize64
		if expanded > uint64(s.config.MaxStorageBytes) {
			writeError(w, http.StatusRequestEntityTooLarge, "restore archive expands beyond the storage limit")
			return false
		}
		if item.Mode()&os.ModeSymlink != 0 {
			writeError(w, http.StatusBadRequest, "restore archive may not contain symbolic links")
			return false
		}
	}
	var content store.ContentExport
	manifestFound := false
	for _, item := range archive.File {
		if item.Name != "content.json" {
			continue
		}
		manifest, err := item.Open()
		if err != nil {
			writeError(w, http.StatusBadRequest, "could not read content manifest")
			return false
		}
		err = json.NewDecoder(io.LimitReader(manifest, 32<<20)).Decode(&content)
		_ = manifest.Close()
		if err != nil {
			writeError(w, http.StatusBadRequest, "content manifest is invalid")
			return false
		}
		manifestFound = true
		break
	}
	if !manifestFound {
		writeError(w, http.StatusBadRequest, "content manifest is missing")
		return false
	}
	if err := store.ValidateContentExport(content); err != nil {
		writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("restore manifest failed integrity validation: %v", err))
		return false
	}
	tag := time.Now().UTC().Format("20060102T150405.000000000Z")
	stagingRoot := filepath.Join(s.config.DataDir, ".archive-restore-"+tag)
	stagingUploads := filepath.Join(stagingRoot, "uploads")
	if err := os.MkdirAll(stagingUploads, 0o750); err != nil {
		s.internalError(w, err)
		return false
	}
	defer os.RemoveAll(stagingRoot)

	// Extract into an isolated tree first. Restores replace the upload tree as
	// a unit; they must never merge with stale files from the current site.
	for _, item := range archive.File {
		relative, ok := safeArchivePath(item.Name)
		if !ok || item.FileInfo().IsDir() {
			continue
		}
		source, err := item.Open()
		if err != nil {
			writeError(w, http.StatusBadRequest, "could not read an archived upload")
			return false
		}
		absolute := filepath.Join(stagingUploads, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o750); err != nil {
			_ = source.Close()
			s.internalError(w, err)
			return false
		}
		target, err := os.OpenFile(absolute, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
		if err != nil {
			_ = source.Close()
			s.internalError(w, err)
			return false
		}
		limit := int64(item.UncompressedSize64)
		written, copyErr := io.Copy(target, io.LimitReader(source, limit+1))
		closeErr := target.Close()
		_ = source.Close()
		if copyErr != nil || closeErr != nil || written != limit {
			_ = os.Remove(absolute)
			writeError(w, http.StatusBadRequest, "restore archive contains a truncated or oversized upload")
			return false
		}
	}
	missing := missingArchiveStoragePaths(content, stagingUploads)

	backupDir := filepath.Join(s.config.DataDir, "backups")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		s.internalError(w, err)
		return false
	}
	backupPath := filepath.Join(backupDir, "pre-restore-"+time.Now().UTC().Format("20060102T150405Z")+".sqlite")
	if err := s.store.Backup(backupPath); err != nil {
		s.internalError(w, fmt.Errorf("create pre-restore backup: %w", err))
		return false
	}

	currentUploads := filepath.Join(s.config.DataDir, "uploads")
	oldUploads := filepath.Join(s.config.DataDir, ".uploads-before-archive-restore-"+tag)
	hadUploads := false
	if _, err := os.Stat(currentUploads); err == nil {
		hadUploads = true
		if err := os.Rename(currentUploads, oldUploads); err != nil {
			s.internalError(w, err)
			return false
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		s.internalError(w, err)
		return false
	}
	rollbackUploads := func() {
		_ = os.RemoveAll(currentUploads)
		if hadUploads {
			_ = os.Rename(oldUploads, currentUploads)
		}
	}
	if err := os.Rename(stagingUploads, currentUploads); err != nil {
		rollbackUploads()
		s.internalError(w, err)
		return false
	}

	if err := s.store.RestoreContent(content); err != nil {
		rollbackUploads()
		writeError(w, http.StatusUnprocessableEntity, fmt.Sprintf("restore failed: %v", err))
		return false
	}

	// Older or externally damaged archives can contain a valid content
	// manifest while omitting one or more referenced files. Reconcile those
	// references immediately: absent originals are detached and absent
	// derivatives are cleared for regeneration instead of leaving undeletable
	// ghost Media/Photograph rows behind.
	reconciled, err := s.store.ReconcileMissingStorage(missing)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("content restored but missing-file reconciliation failed: %v", err))
		return false
	}
	if err := s.store.IntegrityCheck(); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("content restored but verification failed: %v", err))
		return false
	}
	repaired, failed := s.repairArchiveAssets()
	issues, health := s.healthReport()
	_ = os.RemoveAll(oldUploads)
	s.audit(user, "restore", "archive", "", map[string]any{"pre_restore_backup": filepath.Base(backupPath), "reconciled": reconciled, "repaired": repaired, "repair_failed": failed, "health": health})
	message := "content restored, verified, and repaired"
	if len(reconciled.MissingPaths) > 0 {
		message = fmt.Sprintf("content restored; reconciled %d missing archived file reference(s), then verified and repaired", len(reconciled.MissingPaths))
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": message, "reconciled": reconciled, "repaired": repaired, "repair_failed": failed, "health": health, "issues": issues})
	return true
}

func (s *Server) restoreAccountContent(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.restoring.CompareAndSwap(false, true) {
		writeError(w, http.StatusConflict, "an archive restore is already in progress")
		return
	}
	defer s.restoring.Store(false)
	if !s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 16<<20, "invalid restore archive") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["archive"]
	if len(files) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "restore archive is required")
		return
	}
	file, err := files[0].Open()
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read restore archive")
		return
	}
	defer file.Close()
	readerAt, ok := file.(io.ReaderAt)
	if !ok {
		writeError(w, http.StatusBadRequest, "restore archive cannot be inspected")
		return
	}
	archive, err := zip.NewReader(readerAt, files[0].Size)
	if err != nil {
		writeError(w, http.StatusBadRequest, "restore archive is not a valid ZIP")
		return
	}
	s.restoreArchiveReader(w, archive, user)
}

func (s *Server) localBackupPath() string {
	return filepath.Join(s.config.DataDir, "backups", "local-site-archive.zip")
}

func (s *Server) localBackupStatus(w http.ResponseWriter, _ *http.Request, _ store.User) {
	path := s.localBackupPath()
	info, err := os.Stat(path)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"backup": map[string]any{"exists": false}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"backup": map[string]any{"exists": true, "updated_at": info.ModTime().UTC(), "size_bytes": info.Size()}})
}

func (s *Server) createLocalBackup(w http.ResponseWriter, _ *http.Request, user store.User) {
	path := s.localBackupPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		s.internalError(w, err)
		return
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".local-site-archive-*.zip")
	if err != nil {
		s.internalError(w, err)
		return
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := s.writeAccountArchive(temporary); err != nil {
		_ = temporary.Close()
		var missing archiveMissingUploadError
		if errors.As(err, &missing) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		s.internalError(w, err)
		return
	}
	if err := temporary.Close(); err != nil {
		s.internalError(w, err)
		return
	}
	if err := os.Rename(name, path); err != nil {
		s.internalError(w, err)
		return
	}
	info, _ := os.Stat(path)
	s.audit(user, "create", "local-backup", "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "local backup created", "backup": map[string]any{"exists": true, "updated_at": info.ModTime().UTC(), "size_bytes": info.Size()}})
}

func (s *Server) restoreLocalBackup(w http.ResponseWriter, _ *http.Request, user store.User) {
	if !s.restoring.CompareAndSwap(false, true) {
		writeError(w, http.StatusConflict, "an archive restore is already in progress")
		return
	}
	defer s.restoring.Store(false)
	path := s.localBackupPath()
	file, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "no local backup is available")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		s.internalError(w, err)
		return
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "local backup is invalid")
		return
	}
	s.restoreArchiveReader(w, archive, user)
}

func (s *Server) updateMedia(w http.ResponseWriter, r *http.Request, _ store.User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "media id is invalid")
		return
	}
	var input struct {
		Title   string `json:"title"`
		AltText string `json:"alt_text"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(input.Title) > 240 || len(input.AltText) > 1000 {
		writeError(w, http.StatusUnprocessableEntity, "media metadata is too long")
		return
	}
	asset, err := s.store.UpdateMediaAsset(id, input.Title, input.AltText)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "media updated", "media": asset})
}
