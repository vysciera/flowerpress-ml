package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"neworigami/internal/store"
)

type collectionMemberInput struct {
	ResourceID string            `json:"resource_id"`
	Position   int               `json:"position"`
	Metadata   map[string]string `json:"metadata"`
}

type collectionInput struct {
	Title       string                  `json:"title"`
	Description string                  `json:"description"`
	Purpose     string                  `json:"purpose"`
	Archived    *bool                   `json:"archived,omitempty"`
	Members     []collectionMemberInput `json:"members"`
}

func collectionMembershipInput(items []collectionMemberInput) []store.ResourceMembership {
	out := make([]store.ResourceMembership, 0, len(items))
	for index, item := range items {
		position := item.Position
		if position <= 0 {
			position = index + 1
		}
		out = append(out, store.ResourceMembership{MemberResourceID: strings.TrimSpace(item.ResourceID), Position: position, Metadata: item.Metadata})
	}
	return out
}

func (s *Server) listCollections(w http.ResponseWriter, r *http.Request, _ store.User) {
	includeArchived := r.URL.Query().Get("archived") == "1" || strings.EqualFold(r.URL.Query().Get("archived"), "true")
	includeMembers := r.URL.Query().Get("include_members") == "1" || strings.EqualFold(r.URL.Query().Get("include_members"), "true")
	collections := s.store.Collections(includeArchived)
	if !includeMembers {
		writeJSON(w, http.StatusOK, map[string]any{"collections": collections, "purposes": store.SupportedCollectionPurposes()})
		return
	}
	items := make([]map[string]any, 0, len(collections))
	for _, collection := range collections {
		items = append(items, map[string]any{"collection": collection, "members": s.store.CollectionMemberItems(collection.ID)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"collections": items, "purposes": store.SupportedCollectionPurposes()})
}

func (s *Server) getCollection(w http.ResponseWriter, r *http.Request, _ store.User) {
	id, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	collection, err := s.store.CollectionByID(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "collection not found")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"collection": collection, "members": s.store.CollectionMemberItems(id), "purposes": store.SupportedCollectionPurposes()})
}

func (s *Server) resourceCatalog(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"resources": s.store.ResourcePickerItems()})
}

func (s *Server) createCollection(w http.ResponseWriter, r *http.Request, user store.User) {
	var input collectionInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	collection, err := s.store.CreateCollection(store.Collection{Title: input.Title, Description: input.Description, Purpose: input.Purpose})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	members, err := s.store.SetCollectionMembers(collection.ID, collectionMembershipInput(input.Members))
	if err != nil {
		_ = s.store.DeleteCollection(collection.ID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "collection member resource not found")
		} else {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		}
		return
	}
	s.audit(user, "create", "collection", strconv.FormatInt(collection.ID, 10), map[string]any{"resource_id": collection.ResourceID, "member_count": len(members)})
	writeJSON(w, http.StatusCreated, map[string]any{"message": "collection created", "collection": collection, "members": s.store.CollectionMemberItems(collection.ID)})
}

func (s *Server) updateCollection(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var input collectionInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.CollectionByID(id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "collection not found")
		return
	}
	if strings.TrimSpace(input.Title) == "" {
		writeError(w, http.StatusUnprocessableEntity, "collection title is required")
		return
	}
	if _, ok := store.CanonicalCollectionPurpose(input.Purpose); !ok {
		writeError(w, http.StatusUnprocessableEntity, "invalid collection purpose")
		return
	}
	desiredMembers := collectionMembershipInput(input.Members)
	if err := s.store.ValidateCollectionMembers(id, desiredMembers); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "collection member resource not found")
		return
	} else if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	collection, err := s.store.UpdateCollection(id, store.Collection{Title: input.Title, Description: input.Description, Purpose: input.Purpose})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	members, err := s.store.SetCollectionMembers(id, desiredMembers)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if input.Archived != nil && collection.Archived() != *input.Archived {
		collection, err = s.store.SetCollectionArchived(id, *input.Archived)
		if err != nil {
			s.internalError(w, err)
			return
		}
	}
	s.audit(user, "update", "collection", strconv.FormatInt(id, 10), map[string]any{"resource_id": collection.ResourceID, "member_count": len(members), "archived": collection.Archived()})
	writeJSON(w, http.StatusOK, map[string]any{"message": "collection updated", "collection": collection, "members": s.store.CollectionMemberItems(id)})
}

func (s *Server) deleteCollection(w http.ResponseWriter, r *http.Request, user store.User) {
	id, err := parseOntologyID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	collection, err := s.store.CollectionByID(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "collection not found")
		return
	}
	if err := s.store.DeleteCollection(id); err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "delete", "collection", strconv.FormatInt(id, 10), map[string]any{"resource_id": collection.ResourceID})
	writeJSON(w, http.StatusOK, map[string]string{"message": "collection deleted"})
}
