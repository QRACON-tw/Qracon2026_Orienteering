package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
)

// Staff on a computer or tablet: the same card link opens the admin page, which asks for the account password.
// The first time (no password yet) the holder sets an initial password. Crew and admin accounts only.

type staffCardState struct {
	userID, hash, nickname string
}

func (s *Service) staffCard(ctx context.Context, card string) (staffCardState, error) {
	var st staffCardState
	if !badgeTokenPattern.MatchString(card) {
		return st, ErrInvalidCredentials
	}
	err := s.db.QueryRowContext(ctx, `SELECT u.id, u.password_hash, COALESCE(u.nickname,'')
		FROM users u JOIN nfc_cards c ON c.user_id=u.id
		WHERE c.serial=$1 AND c.status='active' AND u.status='active' AND (u.role='admin' OR cardinality(u.teams) > 0)`, card).Scan(&st.userID, &st.hash, &st.nickname)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrInvalidCredentials
	}
	if err != nil {
		return st, ErrUnavailable
	}
	return st, nil
}

func hasPassword(hash string) bool { return len(hash) > 10 && hash[0] == '$' }

func (s *Service) issueSession(ctx context.Context, userID string) (string, time.Time, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expiresAt := time.Now().UTC().Add(staffSessionTTL)
	if err := s.redis.Set(ctx, sessionRedisKey(token), userID, staffSessionTTL).Err(); err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	return token, expiresAt, nil
}

// NewStaffCardHandler serves POST /api/auth/staff-card {card, password?, newPassword?, probe?}.
//
// After the event, set STAFF_CARD_SETUP_CLOSED=1 so a card link can no longer be used to set the first password of a
// staff account that never set one: anyone who learned a card link could otherwise claim that account. Accounts that
// already have a password still sign in as before. Unset it again before handing out cards for a new event.
func NewStaffCardHandler(service *Service) http.Handler {
	setupClosed := os.Getenv("STAFF_CARD_SETUP_CLOSED") == "1"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			writeHandlerError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		var body struct {
			Card        string  `json:"card"`
			Password    string  `json:"password"`
			NewPassword string  `json:"newPassword"`
			Nickname    *string `json:"nickname"`
			Probe       bool    `json:"probe"`
		}
		if err := decodeLoginJSON(w, r, &body); err != nil || service == nil {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		clientIP, ok := service.clientIP.Resolve(r)
		if !ok {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		ctx := r.Context()
		allowed, retryAfter, err := service.consumeIPToken(ctx, service.limiterHash("ip:", clientIP))
		if err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter/time.Second))))
			writeHandlerError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		st, err := service.staffCard(ctx, body.Card)
		if err != nil {
			code, status := "not_staff_card", http.StatusNotFound
			if errors.Is(err, ErrUnavailable) {
				code, status = "authentication_unavailable", http.StatusServiceUnavailable
			}
			writeHandlerError(w, status, code)
			return
		}
		writeJSON := func(status int, v any) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(v)
		}
		if body.Probe {
			writeJSON(http.StatusOK, map[string]any{"nickname": st.nickname, "needsSetup": !hasPassword(st.hash), "setupClosed": setupClosed && !hasPassword(st.hash)})
			return
		}
		attempt := make([]byte, 12)
		if _, err := rand.Read(attempt); err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		accountKey := service.limiterHash("staff-card:", st.userID)
		delay, err := service.beginAccountAttempt(ctx, accountKey, hex.EncodeToString(attempt))
		if err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
		if !hasPassword(st.hash) {
			if setupClosed {
				writeHandlerError(w, http.StatusForbidden, "setup_closed")
				return
			}
			nick := ""
			if body.Nickname != nil {
				nick = strings.TrimSpace(*body.Nickname)
			}
			if n := utf8.RuneCountInString(nick); n == 0 || n > 20 || strings.ContainsAny(nick, "<>@") {
				writeHandlerError(w, http.StatusBadRequest, "invalid_nickname")
				return
			}
			if len(body.NewPassword) < 8 || len(body.NewPassword) > 64 {
				writeHandlerError(w, http.StatusBadRequest, "weak_password")
				return
			}
			hash, err := HashPassword(body.NewPassword)
			if err != nil {
				writeHandlerError(w, http.StatusBadRequest, "weak_password")
				return
			}
			// Only set it if still unset (two tabs racing cannot overwrite each other).
			res, err := service.db.ExecContext(ctx, `UPDATE users SET password_hash=$2, nickname=$3 WHERE id=$1 AND password_hash NOT LIKE '$%'`, st.userID, hash, nick)
			if err != nil {
				var dbErr *pgconn.PgError
				if errors.As(err, &dbErr) && dbErr.ConstraintName == "uniq_users_nickname" {
					writeHandlerError(w, http.StatusConflict, "nickname_taken")
					return
				}

				writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
				return
			}
			if n, _ := res.RowsAffected(); n == 0 {
				writeHandlerError(w, http.StatusConflict, "password_already_set")
				return
			}
		} else {
			valid, err := service.verifyPassword(ctx, st.hash, body.Password)
			if err != nil || !valid {
				writeHandlerError(w, http.StatusUnauthorized, "invalid_credentials")
				return
			}
		}
		if err := service.resetAccountAttempts(ctx, accountKey); err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		token, expiresAt, err := service.issueSession(ctx, st.userID)
		if err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		writeJSON(http.StatusOK, map[string]any{"token": token, "expiresAt": expiresAt})
	})
}

// auditWrite records a staff write after it is served (best effort; never blocks the response path's result).
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }

var sensitiveKey = regexp.MustCompile(`(?i)^(password|newpassword|currentpassword|newpassword2|token|scan|replacement)$`)

func redactAuditJSON(raw []byte) string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return "(無法記錄的內容)"
	}
	var redact func(any)
	redact = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				if sensitiveKey.MatchString(k) {
					x[k] = "***"
				} else {
					redact(item)
				}
			}
		case []any:
			for _, item := range x {
				redact(item)
			}
		}
	}
	redact(value)
	b, err := json.Marshal(value)
	if err != nil {
		return "(無法記錄的內容)"
	}
	return string(b)
}

func (s *Service) auditWrite(principal Principal, r *http.Request, next http.Handler, w http.ResponseWriter) {
	var excerpt string
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Body != nil && strings.EqualFold(mediaType, "application/json") {
		original := r.Body
		raw, _ := io.ReadAll(io.LimitReader(original, (64<<10)+1))
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(raw), original), original}
		if len(raw) > 64<<10 {
			excerpt = "(內容過長)"
		} else {
			excerpt = redactAuditJSON(raw)
		}
		if runes := []rune(excerpt); len(runes) > 1000 {
			excerpt = string(runes[:1000]) + "…"
		}
	} else if r.Body != nil {
		excerpt = "(檔案上傳)"
	}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	next.ServeHTTP(rec, r)
	// Written synchronously (with retries) so the request does not finish before its audit row exists; a
	// row that still cannot be written is logged, never silently dropped.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if _, err = s.db.ExecContext(ctx, `INSERT INTO staff_actions(actor_id,method,path,status,detail) VALUES($1,$2,$3,$4,$5)`, principal.ID, r.Method, r.URL.Path, rec.status, excerpt); err == nil {
			return
		}
		time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
	}
	slog.Error("staff audit write failed", "actor", principal.ID, "method", r.Method, "path", r.URL.Path, "status", rec.status, "error", err)
}

// NewChangePasswordHandler serves POST /api/me/password {currentPassword, newPassword} for staff accounts that
// already have a password (wrap with RequireRoles worker/admin).
func NewChangePasswordHandler(service *Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		principal, ok := PrincipalFromRequest(r)
		if r.Method != http.MethodPost || !ok || service == nil {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		var body struct {
			CurrentPassword string `json:"currentPassword"`
			NewPassword     string `json:"newPassword"`
		}
		if err := decodeLoginJSON(w, r, &body); err != nil {
			writeHandlerError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		ctx := r.Context()
		var hash string
		if err := service.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id=$1`, principal.ID).Scan(&hash); err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		if valid, err := service.verifyPassword(ctx, hash, body.CurrentPassword); err != nil || !valid {
			writeHandlerError(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		next, err := HashPassword(body.NewPassword)
		if err != nil {
			writeHandlerError(w, http.StatusBadRequest, "weak_password")
			return
		}
		if _, err := service.db.ExecContext(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1`, principal.ID, next); err != nil {
			writeHandlerError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"ok":true}` + "\n"))
	})
}
