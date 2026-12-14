package announcements

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

const (
	PublicPath     = "/api/announcements"
	StaffPath      = "/api/staff/announcements"
	maxRequestSize = 64 << 10
)

type IdentityResolver func(*http.Request) (string, bool)

type handler struct {
	service  *Service
	identity IdentityResolver
}

type createRequest struct {
	Title        string          `json:"title"`
	BodyMarkdown string          `json:"bodyMarkdown"`
	Category     *string         `json:"category"`
	UnpublishAt  json.RawMessage `json:"unpublishAt"`
	IsPinned     bool            `json:"isPinned"`
}

type patchRequest struct {
	Title        json.RawMessage `json:"title"`
	BodyMarkdown json.RawMessage `json:"bodyMarkdown"`
	Category     json.RawMessage `json:"category"`
	UnpublishAt  json.RawMessage `json:"unpublishAt"`
	IsPublished  json.RawMessage `json:"isPublished"`
	IsPinned     json.RawMessage `json:"isPinned"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func NewPublicHandler(service *Service, identity IdentityResolver) http.Handler {
	return &handler{service: service, identity: identity}
}

func NewStaffHandler(service *Service, identity IdentityResolver) http.Handler {
	return &handler{service: service, identity: identity}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if h.service == nil {
		writeError(w, http.StatusServiceUnavailable, "announcements_unavailable")
		return
	}
	if r.URL.Path == PublicPath {
		h.servePublic(w, r)
		return
	}
	h.serveStaff(w, r)
}

func (h *handler) servePublic(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeError(w, http.StatusServiceUnavailable, "announcements_unavailable")
		return
	}
	if _, ok := h.identity(r); !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	items, err := h.service.ListPublic(r.Context())
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *handler) serveStaff(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, StaffPath)
	if path == "" || path == "/" {
		if r.Method == http.MethodGet {
			items, err := h.service.ListStaff(r.Context(), actorID)
			if err != nil {
				h.writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, items)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if !requireJSON(w, r) {
			return
		}
		var body createRequest
		if !decodeJSON(w, r, &body) {
			return
		}
		unpublishAt, err := parseOptionalTime(body.UnpublishAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		announcement, err := h.service.Create(r.Context(), actorID, CreateInput{
			Title:        body.Title,
			BodyMarkdown: body.BodyMarkdown,
			Category:     body.Category,
			UnpublishAt:  unpublishAt,
			IsPinned:     body.IsPinned,
		})
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, announcement)
		return
	}

	if !strings.HasPrefix(path, "/") || strings.Contains(strings.TrimPrefix(path, "/"), "/") {
		writeError(w, http.StatusNotFound, "announcement_not_found")
		return
	}
	if r.Method != http.MethodPatch {
		w.Header().Set("Allow", http.MethodPatch)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !requireJSON(w, r) {
		return
	}
	var body patchRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	var input PatchInput
	var err error
	if input.Title, err = optionalString(body.Title); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if input.BodyMarkdown, err = optionalString(body.BodyMarkdown); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Category != nil {
		input.CategorySpecified = true
		if !isJSONNull(body.Category) {
			var value string
			if err := json.Unmarshal(body.Category, &value); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_request")
				return
			}
			input.Category = &value
		}
	}
	if body.UnpublishAt != nil {
		input.UnpublishSpecified = true
		var err error
		input.UnpublishAt, err = parseOptionalTime(body.UnpublishAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	if input.IsPublished, err = optionalBool(body.IsPublished); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if input.IsPinned, err = optionalBool(body.IsPinned); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	announcement, err := h.service.Update(r.Context(), actorID, strings.TrimPrefix(path, "/"), input)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, announcement)
}

func (h *handler) actor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.identity == nil {
		writeError(w, http.StatusServiceUnavailable, "announcements_unavailable")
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
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "announcement_not_found")
	case errors.Is(err, ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request")
	case errors.Is(err, ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "announcements_unavailable")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error")
	}
}

func requireJSON(w http.ResponseWriter, r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil && mediaType == "application/json" {
		return true
	}
	writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
	return false
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestSize)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeDecodeError(w, err)
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeDecodeError(w, err)
		return false
	}
	return true
}

func parseOptionalTime(raw json.RawMessage) (*time.Time, error) {
	if raw == nil || isJSONNull(raw) {
		return nil, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil || value == "" {
		return nil, ErrInvalid
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, ErrInvalid
	}
	return &parsed, nil
}

func optionalString(raw json.RawMessage) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	if isJSONNull(raw) {
		return nil, ErrInvalid
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, ErrInvalid
	}
	return &value, nil
}

func optionalBool(raw json.RawMessage) (*bool, error) {
	if raw == nil {
		return nil, nil
	}
	if isJSONNull(raw) {
		return nil, ErrInvalid
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, ErrInvalid
	}
	return &value, nil
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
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
