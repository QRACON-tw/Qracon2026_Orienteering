package auth

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type loginRequest struct {
	TicketNumber string `json:"ticketNumber"`
	Password     string `json:"password"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type authErrorResponse struct {
	Error string `json:"error"`
}

// NewLoginHandler creates POST /api/auth/login.
func NewLoginHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeHandlerError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		var body loginRequest
		if err := decodeLoginJSON(w, r, &body); err != nil {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if service == nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		clientIP, ok := service.clientIP.Resolve(r)
		if !ok {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		token, expiresAt, err := service.Login(r.Context(), body.TicketNumber, body.Password, clientIP)
		if err != nil {
			var rateLimitError *RateLimitError
			switch {
			case errors.As(err, &rateLimitError):
				retrySeconds := int((rateLimitError.RetryAfter + time.Second - 1) / time.Second)
				if retrySeconds < 1 {
					retrySeconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))
				writeHandlerError(w, http.StatusTooManyRequests, "rate_limited")
			case errors.Is(err, ErrInvalidCredentials):
				writeHandlerError(w, http.StatusUnauthorized, "invalid_credentials")
			case r.Context().Err() != nil:
				return
			default:
				writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			}
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(loginResponse{Token: token, ExpiresAt: expiresAt})
	})
}

// NewLogoutHandler creates POST /api/auth/logout. It is intended to be wrapped
// with RequireRoles so a valid active session is required before revocation.
func NewLogoutHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeHandlerError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if service == nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		if err := requireEmptyJSONBody(w, r); err != nil {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if err := service.Revoke(r.Context(), BearerToken(r.Header.Get("Authorization"))); err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

type sessionResponse struct {
	Role         string   `json:"role"`
	DemoAttendee bool     `json:"demoAttendee,omitempty"`
	Crew         bool     `json:"crew,omitempty"`
	Super        bool     `json:"super,omitempty"`
	Agenda       bool     `json:"agenda,omitempty"`
	ReplaceCard  bool     `json:"replaceCard,omitempty"`
	Targets      []string `json:"targets,omitempty"`
}

// NewSessionHandler creates GET /api/auth/session. It is intended to be
// wrapped with RequireRoles, which reloads the current role from the database,
// so clients can show role-specific navigation without trusting stored state.
func NewSessionHandler(demoAttendeeID string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeHandlerError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if r.URL.RawQuery != "" {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		principal, ok := PrincipalFromRequest(r)
		if !ok || !validRole(principal.Role) {
			writeHandlerError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(sessionResponse{
			Role:         principal.Role,
			DemoAttendee: demoAttendeeID != "" && principal.ID == demoAttendeeID && principal.Role == "attendee",
			Crew:         principal.Crew,
			Super:        principal.Super,
			Agenda:       principal.Super || principal.Role == "admin" || principal.Agenda,
			ReplaceCard:  principal.CanReplaceCard(),
			Targets:      principal.Targets,
		})
	})
}

func decodeLoginJSON(w http.ResponseWriter, r *http.Request, destination any) error {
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

func requireEmptyJSONBody(w http.ResponseWriter, r *http.Request) error {
	if contentType := strings.TrimSpace(r.Header.Get("Content-Type")); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != "application/json" {
			return errors.New("invalid content type")
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1))
	if err != nil || len(body) != 0 {
		return errors.New("request body must be empty")
	}
	return nil
}

func writeHandlerError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(authErrorResponse{Error: code})
}
