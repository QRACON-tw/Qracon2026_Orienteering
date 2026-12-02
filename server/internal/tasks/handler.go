package tasks

import (
	"encoding/json"
	"errors"
	"net/http"
)

// IdentityResolver must return the user ID from a previously authenticated
// server-side principal. It must not read a user ID from query or request JSON.
type IdentityResolver func(*http.Request) (UserID, bool)

// NewHandler creates a handler for GET /api/tasks/overview. It deliberately
// does not install authentication middleware or register a route; the server
// must inject its trusted identity resolver when those integrations exist.
func NewHandler(service *Service, identity IdentityResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if identity == nil || service == nil {
			writeError(w, http.StatusServiceUnavailable, "tasks_unavailable")
			return
		}

		userID, ok := identity(r)
		if !ok || userID == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		overview, err := service.GetOverview(r.Context(), userID)
		if err != nil {
			switch {
			case errors.Is(err, ErrUnauthenticated):
				writeError(w, http.StatusUnauthorized, "unauthorized")
			case errors.Is(err, ErrUnavailable):
				writeError(w, http.StatusServiceUnavailable, "tasks_unavailable")
			default:
				writeError(w, http.StatusInternalServerError, "internal_error")
			}
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(overview)
	})
}

type errorBody struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorBody{Error: code})
}
