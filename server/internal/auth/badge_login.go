package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

// Decision 2026-11-30: the NFC lanyard is a full login credential. Tapping it signs in its owner (attendees
// only); the card carries no personal data and a lost card is revoked by re-binding a new token.
var badgeTokenPattern = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{10}$`)

// BadgeLogin issues a session for the active attendee who owns the badge token. Requests are rate limited
// per client IP with the same bucket as password login.
func (s *Service) BadgeLogin(ctx context.Context, badgeToken, clientIP string) (string, time.Time, error) {
	if s == nil || s.redis == nil || s.db == nil || clientIP == "" {
		return "", time.Time{}, ErrInvalidClientIP
	}
	allowed, retryAfter, err := s.consumeIPToken(ctx, s.limiterHash("ip:", clientIP))
	if err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	if !allowed {
		return "", time.Time{}, &RateLimitError{RetryAfter: retryAfter}
	}
	if !badgeTokenPattern.MatchString(badgeToken) {
		return "", time.Time{}, ErrInvalidCredentials
	}
	var userID string
	// Only pre-generated cards (nfc_cards, decision 10); legacy per-user badge tokens were retired 2026-12-02.
	err = s.db.QueryRowContext(ctx, `SELECT u.id FROM users u JOIN nfc_cards c ON c.user_id=u.id
		WHERE c.serial=$1 AND c.status='active' AND u.status='active'
		AND ((u.role='attendee' AND cardinality(u.teams)=0) OR cardinality(u.participation_targets) > 0)`, badgeToken).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		// Decided 2026-12-09: crew and admin cards never sign in without a password (see staff-card).
		if _, staffErr := s.staffCard(ctx, badgeToken); staffErr == nil {
			return "", time.Time{}, ErrStaffCard
		}
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expiresAt := time.Now().UTC().Add(sessionTTL)
	if err := s.redis.Set(ctx, sessionRedisKey(token), userID, sessionTTL).Err(); err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	return token, expiresAt, nil
}

// NewBadgeLoginHandler creates POST /api/auth/badge-login with body {"token":"<badge token>"}.
func NewBadgeLoginHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeHandlerError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		var body struct {
			Token string `json:"token"`
		}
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
		token, expiresAt, err := service.BadgeLogin(r.Context(), body.Token, clientIP)
		if err != nil {
			var rateLimitError *RateLimitError
			switch {
			case errors.As(err, &rateLimitError):
				w.Header().Set("Retry-After", strconv.Itoa(max(1, int((rateLimitError.RetryAfter+time.Second-1)/time.Second))))
				writeHandlerError(w, http.StatusTooManyRequests, "rate_limited")
			case errors.Is(err, ErrStaffCard):
				writeHandlerError(w, http.StatusConflict, "staff_card")
			case errors.Is(err, ErrInvalidCredentials):
				writeHandlerError(w, http.StatusUnauthorized, "badge_unavailable")
			default:
				writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			}
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(loginResponse{Token: token, ExpiresAt: expiresAt})
	})
}
