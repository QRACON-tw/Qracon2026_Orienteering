package postevent

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const Path = "/api/admin/post-event/feature"
const maxRequestBytes = 2048

type IdentityResolver func(*http.Request) (string, bool)

type handler struct {
	service  *Service
	identity IdentityResolver
}

type setRequest struct {
	Enabled *bool `json:"enabled"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func NewHandler(service *Service, identity IdentityResolver) http.Handler {
	return &handler{service: service, identity: identity}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeError(w, http.StatusServiceUnavailable, "post_event_feature_unavailable")
		return
	}
	if r.Method == http.MethodGet {
		state, err := h.service.Load(r.Context(), actorID)
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, state)
		return
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var body setRequest
	if err := decoder.Decode(&body); err != nil {
		writeDecodeError(w, err)
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err != nil {
			writeDecodeError(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Enabled == nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	state, err := h.service.Set(r.Context(), actorID, *body.Enabled)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (h *handler) actor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.identity == nil {
		writeError(w, http.StatusServiceUnavailable, "post_event_feature_unavailable")
		return "", false
	}
	actorID, ok := h.identity(r)
	actorID = strings.TrimSpace(actorID)
	if !ok || actorID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return "", false
	}
	return actorID, true
}

func (h *handler) writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "post_event_feature_unavailable")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error")
	}
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_request")
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorResponse{Error: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
