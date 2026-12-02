package badges

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const (
	RotateTokenPath = "/api/admin/badges/revoke"
	StatusPath      = "/api/admin/badges/status"
	PublicPath      = "/api/badges/"
)

type handler struct {
	service  *Service
	identity IdentityResolver
}

type rotateTokenRequest struct {
	Token string `json:"token"`
}

type updateStatusRequest struct {
	Token  string       `json:"token"`
	Action StatusAction `json:"action"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func NewHandler(service *Service, identity IdentityResolver) http.Handler {
	h := &handler{service: service, identity: identity}
	mux := http.NewServeMux()
	mux.HandleFunc(RotateTokenPath, h.rotateToken)
	mux.HandleFunc(StatusPath, h.updateStatus)
	return mux
}

func NewPublicHandler(service *Service, identity IdentityResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Add("Vary", "Authorization")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")

		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if r.URL.RawQuery != "" || hasRequestBody(r) {
			writeJSONError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		path := r.URL.Path
		if r.URL.EscapedPath() != path || !strings.HasPrefix(path, PublicPath) {
			writePublicBadgeError(w, ErrNotFound)
			return
		}
		token := strings.TrimPrefix(path, PublicPath)
		if token == "" || strings.ContainsRune(token, '/') {
			writePublicBadgeError(w, ErrNotFound)
			return
		}
		if service == nil {
			writePublicBadgeError(w, ErrUnavailable)
			return
		}

		viewerID := ""
		if identity != nil {
			if id, ok := identity(r); ok {
				viewerID = id
			}
		}
		summary, err := service.GetPublicSummary(r.Context(), token, viewerID)
		if err != nil {
			writePublicBadgeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, summary)
	})
}

func hasRequestBody(r *http.Request) bool {
	if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
		return true
	}
	if r.Body == nil {
		return false
	}
	var probe [1]byte
	n, err := r.Body.Read(probe[:])
	return n > 0 || !errors.Is(err, io.EOF)
}

func (h *handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if r.URL.RawQuery != "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "badge_service_unavailable")
		return
	}
	var body updateStatusRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	status, err := h.service.UpdateStatus(r.Context(), actorID, body.Token, body.Action)
	if err != nil {
		writeBadgeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *handler) rotateToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if r.URL.RawQuery != "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "badge_service_unavailable")
		return
	}
	var body rotateTokenRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	rotation, err := h.service.RotateToken(r.Context(), actorID, body.Token)
	if err != nil {
		writeBadgeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rotation)
}

func (h *handler) actor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.identity == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "badge_service_unavailable")
		return "", false
	}
	actorID, ok := h.identity(r)
	actorID = strings.TrimSpace(actorID)
	if !ok || actorID == "" {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return "", false
	}
	return actorID, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("request must contain one JSON value")
	}
	return nil
}

func writeBadgeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrUnauthenticated):
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrForbidden):
		writeJSONError(w, http.StatusForbidden, "admin_forbidden")
	case errors.Is(err, ErrInvalidToken):
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
	case errors.Is(err, ErrInvalidAction):
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
	case errors.Is(err, ErrNotWritten):
		writeJSONError(w, http.StatusConflict, "badge_not_written")
	case errors.Is(err, ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "badge_unavailable")
	case errors.Is(err, ErrUnavailable):
		writeJSONError(w, http.StatusServiceUnavailable, "badge_service_unavailable")
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal_error")
	}
}

func writePublicBadgeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrFeatureClosed):
		writeJSONError(w, http.StatusForbidden, "post_event_feature_closed")
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrInvalidToken):
		writeJSONError(w, http.StatusNotFound, "badge_unavailable")
	case errors.Is(err, ErrUnavailable):
		writeJSONError(w, http.StatusServiceUnavailable, "badge_service_unavailable")
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal_error")
	}
}

func writeJSONError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorResponse{Error: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
