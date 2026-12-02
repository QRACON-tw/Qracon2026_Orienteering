package results

import (
	"encoding/json"
	"errors"
	"net/http"
)

const Path = "/api/me/results"

type IdentityResolver func(*http.Request) (UserID, bool)

type errorResponse struct {
	Error string `json:"error"`
}

func NewHandler(service *Service, identity IdentityResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if service == nil || identity == nil {
			writeError(w, http.StatusServiceUnavailable, "results_unavailable")
			return
		}
		userID, ok := identity(r)
		if !ok || userID == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		result, err := service.GetResult(r.Context(), userID)
		if err != nil {
			switch {
			case errors.Is(err, ErrUnauthenticated):
				writeError(w, http.StatusUnauthorized, "unauthorized")
			case errors.Is(err, ErrFeatureClosed):
				writeError(w, http.StatusForbidden, "post_event_results_closed")
			case errors.Is(err, ErrNotReady):
				writeError(w, http.StatusConflict, "results_not_ready")
			case errors.Is(err, ErrNotFound):
				writeError(w, http.StatusNotFound, "results_unavailable")
			case errors.Is(err, ErrUnavailable):
				writeError(w, http.StatusServiceUnavailable, "results_unavailable")
			default:
				writeError(w, http.StatusInternalServerError, "internal_error")
			}
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(result)
	})
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorResponse{Error: code})
}
