package httpapi

import (
	"net/http"
	"strings"

	"neworigami/internal/store"
)

func (s *Server) databaseStatus(w http.ResponseWriter, _ *http.Request, _ store.User) {
	status, err := s.store.DatabaseStatus()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"database": status})
}

func (s *Server) databaseMaintenance(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Operation string `json:"operation"`
	}
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Operation = strings.ToLower(strings.TrimSpace(input.Operation))
	result, err := s.store.RunDatabaseMaintenance(input.Operation)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "maintain", "database", input.Operation, nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "database maintenance complete", "maintenance": result, "database": result.Status})
}
