package httpapi

import (
	"net/http"
	"strings"

	"neworigami/internal/store"
)

// publicationAccessContext resolves viewer identity independently from resource
// type. Owner sessions and explicit review capabilities are the only mechanisms
// allowed to inspect working/private publication state.
func (s *Server) publicationAccessContext(r *http.Request, resourceID string) (store.AccessContext, bool) {
	if _, owner := s.currentUser(r); owner {
		return store.AccessContext{Owner: true}, false
	}
	token := strings.TrimSpace(r.URL.Query().Get("review"))
	if token == "" {
		return store.AccessContext{}, false
	}
	return store.AccessContext{Reviewer: s.store.ValidateResourceReviewToken(resourceID, token)}, true
}
