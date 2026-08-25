package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

func (s *Server) getAccount(w http.ResponseWriter, _ *http.Request, user store.User) {
	projects := s.store.Projects(true)
	exhibitionRecords := s.store.Exhibitions(true)
	exhibitions := len(exhibitionRecords)
	articles, documents, collections, artifacts, applications, drafts, published, scheduled, unlisted, archived := 0, 0, 0, 0, 0, 0, 0, 0, 0, 0
	projectDrafts, projectPublished, projectScheduled, projectUnlisted, projectPrivate, projectArchived := 0, 0, 0, 0, 0, 0
	articleDrafts, articlePublished, articleScheduled, articleUnlisted, articlePrivate, articleArchived := 0, 0, 0, 0, 0, 0
	exhibitionDrafts, exhibitionPublished, exhibitionScheduled, exhibitionUnlisted, exhibitionPrivate, exhibitionArchived := 0, 0, 0, 0, 0, 0
	uploadedAudio, uploadedDocuments, uploadedZIPs := 0, 0, 0
	now := time.Now().UTC()
	recent := []store.PublicProject{}
	for _, p := range projects {
		isArticle := p.Type == store.ProjectTypeArticle
		if isArticle {
			articles++
		} else if p.Type == store.ProjectTypeArtifact {
			artifacts++
		} else if p.Type == store.ProjectTypeDocument {
			documents++
		} else if p.Type == store.ProjectTypeApplication {
			applications++
		} else {
			collections++
		}
		switch store.PublicationBucket(p.Publication, now) {
		case "draft":
			drafts++
			if isArticle {
				articleDrafts++
			} else {
				projectDrafts++
			}
		case "published":
			published++
			if isArticle {
				articlePublished++
			} else {
				projectPublished++
			}
		case "scheduled":
			scheduled++
			if isArticle {
				articleScheduled++
			} else {
				projectScheduled++
			}
		case "unlisted":
			unlisted++
			if isArticle {
				articleUnlisted++
			} else {
				projectUnlisted++
			}
		case "private":
			if isArticle {
				articlePrivate++
			} else {
				projectPrivate++
			}
		case "archived":
			archived++
			if isArticle {
				articleArchived++
			} else {
				projectArchived++
			}
		}
		for _, asset := range p.Assets {
			switch asset.Kind {
			case store.AssetKindAudio:
				uploadedAudio++
			case store.AssetKindArchive:
				if asset.Format == "zip" {
					uploadedZIPs++
				}
			case store.AssetKindDocument, store.AssetKindText:
				if asset.Format == "pdf" || asset.Format == "odt" || asset.Format == "txt" {
					uploadedDocuments++
				}
			}
		}
		if p.Publication.Lifecycle != store.LifecycleArchived && len(recent) < 5 {
			recent = append(recent, p.Public())
		}
	}
	for _, exhibition := range exhibitionRecords {
		switch store.PublicationBucket(exhibition.Publication, now) {
		case "draft":
			exhibitionDrafts++
		case "published":
			exhibitionPublished++
		case "scheduled":
			exhibitionScheduled++
		case "unlisted":
			exhibitionUnlisted++
		case "private":
			exhibitionPrivate++
		case "archived":
			exhibitionArchived++
		}
	}
	listening := s.store.ListeningState()
	houses := s.siteHouseCount(projects, exhibitionRecords, listening)
	writeJSON(w, http.StatusOK, map[string]any{"user": user.Public(), "stats": map[string]int{
		"projects": len(projects), "project_total": documents + collections + artifacts + applications, "articles": articles, "documents": documents, "collections": collections, "photographic": collections, "artifacts": artifacts, "applications": applications,
		"drafts": drafts, "published": published, "scheduled": scheduled, "unlisted": unlisted, "private": projectPrivate + articlePrivate, "archived": archived, "exhibitions": exhibitions,
		"project_drafts": projectDrafts, "project_published": projectPublished, "project_scheduled": projectScheduled, "project_unlisted": projectUnlisted, "project_private": projectPrivate, "project_archived": projectArchived,
		"article_drafts": articleDrafts, "article_published": articlePublished, "article_scheduled": articleScheduled, "article_unlisted": articleUnlisted, "article_private": articlePrivate, "article_archived": articleArchived,
		"exhibition_drafts": exhibitionDrafts, "exhibition_published": exhibitionPublished, "exhibition_scheduled": exhibitionScheduled, "exhibition_unlisted": exhibitionUnlisted, "exhibition_private": exhibitionPrivate, "exhibition_archived": exhibitionArchived,
		"uploaded_audio": uploadedAudio, "uploaded_documents": uploadedDocuments, "uploaded_zips": uploadedZIPs,
		"media_assets": len(s.store.MediaAssets()), "resource_collections": len(s.store.Collections(true)), "listening_publications": len(listening.History), "houses": houses,
	}, "diagnostics": s.store.Diagnostics(), "recent_projects": recent, "listening": listening.Summary(strings.TrimSpace(s.config.LastFMAPIKey) != "")})
}
func (s *Server) updateUserPhoto(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 8<<20, "invalid user photo") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["photo"]
	if len(files) != 1 {
		writeError(w, http.StatusUnprocessableEntity, "select one user photo")
		return
	}
	path, err := s.saveImage(files[0], "avatars")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	updated, err := s.store.UpdateAvatarPath(user.ID, path)
	if err != nil {
		removeUpload(s.config.DataDir, path)
		s.internalError(w, err)
		return
	}
	if user.AvatarPath != "" && user.AvatarPath != path {
		removeUpload(s.config.DataDir, user.AvatarPath)
	}
	s.audit(user, "update", "user-photo", strconv.FormatInt(user.ID, 10), nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "user photo updated", "user": updated.Public()})
}

func (s *Server) updateFavicon(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.parseMultipart(w, r, 3<<20, 3<<20, "invalid favicon") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["favicon"]
	if len(files) != 1 {
		writeError(w, http.StatusUnprocessableEntity, "select one favicon.ico file")
		return
	}
	contents, err := readFavicon(files[0])
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.saveFavicon(contents); err != nil {
		s.internalError(w, fmt.Errorf("save favicon: %w", err))
		return
	}
	s.audit(user, "update", "favicon", "site", nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "favicon updated", "url": fmt.Sprintf("/favicon.ico?v=%d", time.Now().Unix())})
}

func (s *Server) deleteUserPhoto(w http.ResponseWriter, _ *http.Request, user store.User) {
	updated, err := s.store.UpdateAvatarPath(user.ID, "")
	if err != nil {
		s.internalError(w, err)
		return
	}
	if user.AvatarPath != "" {
		removeUpload(s.config.DataDir, user.AvatarPath)
	}
	s.audit(user, "delete", "user-photo", strconv.FormatInt(user.ID, 10), nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "user photo removed", "user": updated.Public()})
}

func (s *Server) updateUsername(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Username        string `json:"username"`
		CurrentPassword string `json:"current_password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if err := validateUsername(input.Username); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	updated, err := s.store.UpdateUsername(user.ID, input.Username)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeError(w, http.StatusConflict, "username is already in use")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated.Public()})
}
func (s *Server) updatePassword(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		CurrentPassword      string `json:"current_password"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"password_confirmation"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if err := validatePassword(input.Password); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if input.Password != input.PasswordConfirmation {
		writeError(w, http.StatusUnprocessableEntity, "passwords do not match")
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		s.internalError(w, err)
		return
	}
	updated, err := s.store.UpdatePasswordRecovery(user.ID, hash, "", true)
	if err != nil {
		s.internalError(w, err)
		return
	}
	_ = s.sessions.SetVersionedSession(w, updated.ID, updated.SessionVersion)
	writeJSON(w, http.StatusOK, map[string]string{"message": "password updated"})
}
func (s *Server) regenerateRecoveryKey(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		CurrentPassword string `json:"current_password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	key := auth.GenerateRecoveryKey()
	updated, err := s.store.UpdatePasswordRecovery(user.ID, "", auth.HashRecoveryKey(key), true)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := s.sessions.SetVersionedSession(w, updated.ID, updated.SessionVersion); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"recovery_key": key})
}
func (s *Server) getRevisionRetention(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{
		"days":             s.store.RevisionRetentionDays(),
		"max_per_resource": 50,
	})
}

func (s *Server) updateRevisionRetention(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Days int `json:"days"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	days, err := s.store.SaveRevisionRetentionDays(input.Days)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "update", "revision-retention", "account", map[string]any{"days": days})
	writeJSON(w, http.StatusOK, map[string]any{
		"message":          "revision retention updated",
		"days":             days,
		"max_per_resource": 50,
	})
}

func (s *Server) deleteAllProjects(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.verifyCurrentPassword(w, r, user) {
		return
	}
	projects, err := s.store.DeleteAllProjects()
	if err != nil {
		s.internalError(w, err)
		return
	}
	for _, p := range projects {
		s.removeUnusedUploads(p.AllStoredPaths())
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "all projects deleted"})
}
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request, user store.User) {
	if !s.verifyCurrentPassword(w, r, user) {
		return
	}
	projects, _ := s.store.DeleteAllProjects()
	for _, p := range projects {
		s.removeUnusedUploads(p.AllStoredPaths())
	}
	if err := s.store.DeleteUser(user.ID); err != nil {
		s.internalError(w, err)
		return
	}
	s.sessions.ClearSession(w)
	writeJSON(w, http.StatusOK, map[string]string{"message": "account deleted"})
}
func (s *Server) verifyCurrentPassword(w http.ResponseWriter, r *http.Request, user store.User) bool {
	var input struct {
		CurrentPassword string `json:"current_password"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return false
	}
	if !auth.CheckPassword(user.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return false
	}
	return true
}
