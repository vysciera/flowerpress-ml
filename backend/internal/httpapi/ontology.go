package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"neworigami/internal/store"
)

func parseOntologyID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid resource id")
	}
	return id, nil
}

func (s *Server) listOntology(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resources":          s.store.Resources(),
		"relationships":      s.store.ResourceRelationships(),
		"relationship_types": store.SupportedRelationshipTypes(),
		"memberships":        s.store.ResourceMemberships(),
		"photographs":        s.store.Photographs(),
		"collections":        s.store.Collections(true),
	})
}

func (s *Server) listPhotographs(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"photographs": s.store.Photographs()})
}

func (s *Server) createPhotographFromMedia(w http.ResponseWriter, r *http.Request, user store.User) {
	mediaID, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	photograph, err := s.store.CreatePhotographFromMedia(mediaID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "create", "photograph", strconv.FormatInt(photograph.ID, 10), map[string]any{"resource_id": photograph.ResourceID, "media_id": photograph.MediaID})
	writeJSON(w, http.StatusCreated, map[string]any{"message": "photograph resource created", "photograph": photograph})
}

func (s *Server) updatePhotograph(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var input struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Caption string `json:"caption"`
		Date    string `json:"date"`
		AltText string `json:"alt_text"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	photograph, err := s.store.UpdatePhotograph(id, store.Photograph{Slug: input.Slug, Title: input.Title, Caption: input.Caption, Date: input.Date, AltText: input.AltText})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "photograph not found")
		return
	}
	if errors.Is(err, store.ErrSlugTaken) {
		writeError(w, http.StatusConflict, "photograph slug is already in use")
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "update", "photograph", strconv.FormatInt(photograph.ID, 10), map[string]any{"resource_id": photograph.ResourceID})
	writeJSON(w, http.StatusOK, map[string]any{"message": "photograph updated", "photograph": photograph})
}

func (s *Server) deletePhotograph(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeletePhotograph(id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "photograph not found")
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "delete", "photograph", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]string{"message": "photograph resource removed"})
}

type resourceRelationshipInput struct {
	SourceResourceID string            `json:"source_resource_id"`
	TargetResourceID string            `json:"target_resource_id"`
	Type             string            `json:"type"`
	Role             string            `json:"role"`
	Position         int               `json:"position"`
	Metadata         map[string]string `json:"metadata"`
}

func (input resourceRelationshipInput) relationship() store.ResourceRelationship {
	return store.ResourceRelationship{
		SourceResourceID: input.SourceResourceID,
		TargetResourceID: input.TargetResourceID,
		Type:             input.Type,
		Role:             input.Role,
		Position:         input.Position,
		Metadata:         input.Metadata,
	}
}

func writeResourceRelationshipError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "resource or relationship not found")
	case errors.Is(err, store.ErrRelationshipExists):
		writeError(w, http.StatusConflict, "relationship already exists")
	case errors.Is(err, store.ErrManagedRelationship):
		writeError(w, http.StatusConflict, "managed relationships must be edited through their source fields")
	case err != nil:
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		return false
	}
	return true
}

func (s *Server) createResourceRelationship(w http.ResponseWriter, r *http.Request, user store.User) {
	var input resourceRelationshipInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	relationship, err := s.store.CreateResourceRelationship(input.relationship())
	if writeResourceRelationshipError(w, err) {
		return
	}
	s.audit(user, "create", "resource_relationship", strconv.FormatInt(relationship.ID, 10), map[string]any{"source_resource_id": relationship.SourceResourceID, "target_resource_id": relationship.TargetResourceID, "type": relationship.Type})
	writeJSON(w, http.StatusCreated, map[string]any{"message": "relationship created", "relationship": relationship})
}

func (s *Server) updateResourceRelationship(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var input resourceRelationshipInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	relationship, err := s.store.UpdateResourceRelationship(id, input.relationship())
	if writeResourceRelationshipError(w, err) {
		return
	}
	s.audit(user, "update", "resource_relationship", strconv.FormatInt(id, 10), map[string]any{"source_resource_id": relationship.SourceResourceID, "target_resource_id": relationship.TargetResourceID, "type": relationship.Type})
	writeJSON(w, http.StatusOK, map[string]any{"message": "relationship updated", "relationship": relationship})
}

func (s *Server) deleteResourceRelationship(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteResourceRelationship(id); writeResourceRelationshipError(w, err) {
		return
	}
	s.audit(user, "delete", "resource_relationship", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]string{"message": "relationship removed"})
}
