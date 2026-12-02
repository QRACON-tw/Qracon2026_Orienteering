package profile

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const (
	AvatarsPath        = "/api/me/avatars"
	AvatarPath         = "/api/me/avatar"
	maxAvatarBodyBytes = 2048
)

type avatarCatalogResponse struct {
	Avatars []AvatarOption `json:"avatars"`
}

type updateAvatarRequest struct {
	AvatarID string `json:"avatarId"`
}

type updateAvatarResponse struct {
	AvatarID string `json:"avatarId"`
}

func NewAvatarCatalogHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(avatarCatalogResponse{Avatars: SystemAvatars()})
	})
}

func NewAvatarHandler(service *Service, identity IdentityResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodPatch {
			w.Header().Set("Allow", http.MethodPatch)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if service == nil || identity == nil {
			writeError(w, http.StatusServiceUnavailable, "profile_unavailable")
			return
		}
		userID, ok := identity(r)
		if !ok || userID == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBodyBytes)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var request updateAvatarRequest
		if err := decoder.Decode(&request); err != nil {
			writeAvatarDecodeError(w, err)
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			writeAvatarDecodeError(w, err)
			return
		}
		if !IsSystemAvatar(request.AvatarID) {
			writeError(w, http.StatusBadRequest, "invalid_avatar")
			return
		}

		if err := service.UpdateAvatar(r.Context(), userID, request.AvatarID); err != nil {
			switch {
			case errors.Is(err, ErrUnauthenticated):
				writeError(w, http.StatusUnauthorized, "unauthorized")
			case errors.Is(err, ErrInvalidAvatar):
				writeError(w, http.StatusBadRequest, "invalid_avatar")
			case errors.Is(err, ErrUnavailable):
				writeError(w, http.StatusServiceUnavailable, "profile_unavailable")
			default:
				writeError(w, http.StatusInternalServerError, "internal_error")
			}
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(updateAvatarResponse{AvatarID: request.AvatarID})
	})
}

func writeAvatarDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_request")
}
