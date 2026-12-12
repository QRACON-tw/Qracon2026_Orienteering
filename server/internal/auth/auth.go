// Package auth implements opaque Redis-backed sessions and ticket login.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/argon2"
)

const (
	sessionTTL = 12 * time.Hour
	// staffSessionTTL: a staff device stays signed in for 5 days after the password sign-in (2026-12-09).
	staffSessionTTL  = 5 * 24 * time.Hour
	argonMemoryKiB   = uint32(64 * 1024)
	argonIterations  = uint32(3)
	argonParallelism = uint8(1)
	argonKeyLength   = uint32(32)
	maxTicketNumber  = 128
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnavailable        = errors.New("authentication unavailable")
	// ErrStaffCard: a crew/admin card was used on the password-free attendee path.
	ErrStaffCard       = errors.New("staff card requires password")
	ErrInvalidClientIP = errors.New("client IP unavailable")
	dummySalt          = [16]byte{0x71, 0x72, 0x61, 0x63, 0x6f, 0x6e, 0x2d, 0x6c, 0x6f, 0x67, 0x69, 0x6e, 0x2d, 0x76, 0x31, 0x00}
)

// Principal is reloaded from PostgreSQL for each authenticated request.
type Principal struct {
	ID   string
	Role string
	// Crew: an attendee account with team(s); it also passes "worker" checks. Super: card-writing super admin.
	Crew      bool
	Super     bool
	Agenda    bool
	Logistics bool
	// Targets: when set, the account is a limited host. It passes only the routes that list "limited" and the
	// general attendee routes, and may register participation for these targets only.
	Targets []string
}

// allows reports whether the principal satisfies one of the allowed roles (crew counts as worker).
func (p Principal) allows(allowed map[string]struct{}) bool {
	if len(p.Targets) > 0 {
		_, limited := allowed["limited"]
		_, general := allowed["attendee"]
		return limited || general
	}
	if _, ok := allowed["agenda"]; ok && (p.Super || p.Role == "admin" || p.Agenda) {
		return true
	}
	if _, ok := allowed["replacement"]; ok && p.CanReplaceCard() {
		return true
	}

	if _, ok := allowed[p.Role]; ok {
		return true
	}
	if !p.Crew {
		return false
	}
	// Crew members are full staff: they pass worker and admin checks (2026-12-02); every write is audited.
	_, worker := allowed["worker"]
	_, admin := allowed["admin"]
	return worker || admin
}

func (p Principal) CanReplaceCard() bool { return p.Super || p.Logistics }

// Service owns authentication, rate limiting and session persistence.
type Service struct {
	db       *sql.DB
	redis    redis.UniversalClient
	limitKey []byte
	clientIP ClientIPResolver
	kdfSlots chan struct{}
}

// NewService requires a stable private key of at least 32 bytes for opaque
// limiter keys. The Redis client is shared with readiness checks by the host.
func NewService(db *sql.DB, client redis.UniversalClient, limiterKey []byte, clientIP ClientIPResolver) (*Service, error) {
	if db == nil || client == nil || len(limiterKey) < 32 {
		return nil, errors.New("authentication dependencies are incomplete")
	}
	return &Service{
		db:       db,
		redis:    client,
		limitKey: append([]byte(nil), limiterKey...),
		clientIP: clientIP,
		// Bound Argon2 memory use to approximately 512 MiB at the fixed
		// 64 MiB cost. Capacity must be tuned with the real API host.
		kdfSlots: make(chan struct{}, 8),
	}, nil
}

// Login validates the ticket and its eight-character order suffix, then
// creates a 12-hour session. The supplied IP must come from ClientIPResolver.
func (s *Service) Login(ctx context.Context, ticketNumber, password, clientIP string) (string, time.Time, error) {
	if s == nil || s.redis == nil || s.db == nil || clientIP == "" {
		return "", time.Time{}, ErrInvalidClientIP
	}

	ipKey := s.limiterHash("ip:", clientIP)
	allowed, retryAfter, err := s.consumeIPToken(ctx, ipKey)
	if err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	if !allowed {
		return "", time.Time{}, &RateLimitError{RetryAfter: retryAfter}
	}

	ticketNumber = strings.TrimSpace(ticketNumber)
	if ticketNumber == "" || len(ticketNumber) > maxTicketNumber {
		if err := s.runDummyHash(ctx, password); err != nil {
			return "", time.Time{}, ErrUnavailable
		}
		return "", time.Time{}, ErrInvalidCredentials
	}

	accountKey := s.limiterHash("account:", ticketNumber)
	attemptID := make([]byte, 12)
	if _, err := rand.Read(attemptID); err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	delay, err := s.beginAccountAttempt(ctx, accountKey, hex.EncodeToString(attemptID))
	if err != nil {
		return "", time.Time{}, ErrUnavailable
	}
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return "", time.Time{}, ctx.Err()
		case <-timer.C:
		}
	}
	if len(password) < 8 || len(password) > 64 { // 2026-12-02: 8–64 bytes (was exactly 8)
		if err := s.runDummyHash(ctx, password); err != nil {
			return "", time.Time{}, ErrUnavailable
		}
		return "", time.Time{}, ErrInvalidCredentials
	}

	var userID, passwordHash, status string
	err = s.db.QueryRowContext(ctx, `
		SELECT id, password_hash, status
		FROM users
		WHERE ticket_number = $1`, ticketNumber,
	).Scan(&userID, &passwordHash, &status)
	if errors.Is(err, sql.ErrNoRows) {
		if err := s.runDummyHash(ctx, password); err != nil {
			return "", time.Time{}, ErrUnavailable
		}
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		_ = s.resetAccountAttempts(ctx, accountKey)
		return "", time.Time{}, ErrUnavailable
	}
	if status != "active" {
		if err := s.runDummyHash(ctx, password); err != nil {
			return "", time.Time{}, ErrUnavailable
		}
		return "", time.Time{}, ErrInvalidCredentials
	}

	valid, verifyErr := s.verifyPassword(ctx, passwordHash, password)
	if verifyErr != nil {
		if err := s.runDummyHash(ctx, password); err != nil {
			return "", time.Time{}, ErrUnavailable
		}
		return "", time.Time{}, ErrInvalidCredentials
	}
	if !valid {
		return "", time.Time{}, ErrInvalidCredentials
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
	if err := s.resetAccountAttempts(ctx, accountKey); err != nil {
		_ = s.revoke(ctx, token)
		return "", time.Time{}, ErrUnavailable
	}
	return token, expiresAt, nil
}

// Authenticate resolves a bearer token and reloads role and status from the
// database. Invalid or expired tokens return valid=false; storage errors are
// returned separately so handlers can respond with 503 instead of 401.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, bool, error) {
	if s == nil || s.redis == nil || s.db == nil {
		return Principal{}, false, ErrUnavailable
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return Principal{}, false, nil
	}
	var userID string
	if err := s.redis.Get(ctx, sessionRedisKey(token)).Scan(&userID); err != nil {
		if errors.Is(err, redis.Nil) {
			return Principal{}, false, nil
		}
		return Principal{}, false, ErrUnavailable
	}

	var principal Principal
	var status, targets string
	err = s.db.QueryRowContext(ctx, `
		SELECT id, role, status, cardinality(teams) > 0, is_super, '議程組'=ANY(teams), '機動組'=ANY(teams),
			COALESCE(array_to_string(participation_targets, ','), '')
		FROM users
		WHERE id = $1`, userID,
	).Scan(&principal.ID, &principal.Role, &status, &principal.Crew, &principal.Super, &principal.Agenda, &principal.Logistics, &targets)
	if targets != "" {
		principal.Targets = strings.Split(targets, ",")
	}
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (status != "active" || !validRole(principal.Role))) {
		_ = s.revoke(ctx, token)
		return Principal{}, false, nil
	}
	if err != nil {
		return Principal{}, false, ErrUnavailable
	}
	return principal, true, nil
}

// Revoke invalidates the supplied opaque bearer token.
func (s *Service) Revoke(ctx context.Context, token string) error {
	if s == nil || s.redis == nil {
		return ErrUnavailable
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return nil
	}
	if err := s.revoke(ctx, token); err != nil {
		return ErrUnavailable
	}
	return nil
}

func (s *Service) revoke(ctx context.Context, token string) error {
	return s.redis.Del(ctx, sessionRedisKey(token)).Err()
}

func (s *Service) verifyPassword(ctx context.Context, encoded, password string) (bool, error) {
	params, salt, expected, err := parsePasswordHash(encoded)
	if err != nil {
		return false, err
	}
	if err := s.acquireKDF(ctx); err != nil {
		return false, err
	}
	defer func() { <-s.kdfSlots }()
	actual := argon2.IDKey([]byte(password), salt, params.iterations, params.memory, params.parallelism, argonKeyLength)
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

// HashPassword encodes an eight-byte login password using the parameters
// expected by Service.Login. It is intended for trusted account provisioning.
func HashPassword(password string) (string, error) {
	if len(password) < 8 || len(password) > 64 {
		return "", errors.New("password must contain 8 to 64 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", errors.New("could not generate password salt")
	}
	digest := argon2.IDKey([]byte(password), salt, argonIterations, argonMemoryKiB, argonParallelism, argonKeyLength)
	encoded := fmt.Sprintf(
		"$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemoryKiB,
		argonIterations,
		argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(digest),
	)
	return encoded, nil
}

func (s *Service) runDummyHash(ctx context.Context, password string) error {
	if err := s.acquireKDF(ctx); err != nil {
		return err
	}
	defer func() { <-s.kdfSlots }()
	_ = argon2.IDKey([]byte(password), dummySalt[:], argonIterations, argonMemoryKiB, argonParallelism, argonKeyLength)
	return nil
}

func (s *Service) acquireKDF(ctx context.Context) error {
	select {
	case s.kdfSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) limiterHash(scope, value string) string {
	mac := hmac.New(sha256.New, s.limitKey)
	_, _ = mac.Write([]byte(scope))
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func sessionRedisKey(token string) string {
	digest := sha256.Sum256([]byte(token))
	return "qracon:auth:session:" + hex.EncodeToString(digest[:])
}

func validRole(role string) bool {
	return role == "attendee" || role == "worker" || role == "admin"
}

// RateLimitError reports the wait time for an exhausted IP token bucket.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string { return "login rate limited" }

type argonParameters struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
}

func parsePasswordHash(encoded string) (argonParameters, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return argonParameters{}, nil, nil, errors.New("unsupported password hash")
	}
	values := make(map[string]string, 3)
	for _, item := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(item, "=", 2)
		if len(pair) != 2 || (pair[0] != "m" && pair[0] != "t" && pair[0] != "p") {
			return argonParameters{}, nil, nil, errors.New("invalid password hash parameters")
		}
		if _, exists := values[pair[0]]; exists {
			return argonParameters{}, nil, nil, errors.New("duplicate password hash parameter")
		}
		values[pair[0]] = pair[1]
	}
	memory, errMemory := strconv.ParseUint(values["m"], 10, 32)
	iterations, errIterations := strconv.ParseUint(values["t"], 10, 32)
	parallelism, errParallelism := strconv.ParseUint(values["p"], 10, 8)
	if errMemory != nil || errIterations != nil || errParallelism != nil ||
		uint32(memory) != argonMemoryKiB || uint32(iterations) != argonIterations || uint8(parallelism) != argonParallelism {
		return argonParameters{}, nil, nil, errors.New("unsupported password hash cost")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 16 || len(salt) > 32 {
		return argonParameters{}, nil, nil, errors.New("invalid password hash salt")
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) != int(argonKeyLength) {
		return argonParameters{}, nil, nil, errors.New("invalid password hash digest")
	}
	return argonParameters{memory: uint32(memory), iterations: uint32(iterations), parallelism: uint8(parallelism)}, salt, hash, nil
}

// BearerToken extracts a syntactically valid opaque token from Authorization.
func BearerToken(header string) string {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(decoded) != 32 {
		return ""
	}
	return parts[1]
}

type principalContextKey struct{}

// PrincipalFromRequest returns the principal previously attached by RequireRoles.
func PrincipalFromRequest(r *http.Request) (Principal, bool) {
	principal, ok := r.Context().Value(principalContextKey{}).(Principal)
	return principal, ok
}

// ClientIP resolves an address using the configured trusted proxy policy.
func (s *Service) ClientIP(r *http.Request) (string, bool) { return s.clientIP.Resolve(r) }

// RequireRoles authenticates the bearer token on every request, revalidates
// the current database role, and then calls the protected handler.
func (s *Service) RequireRoles(roles []string, next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		token := BearerToken(r.Header.Get("Authorization"))
		if token == "" {
			writeAuthError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		principal, valid, err := s.Authenticate(r.Context(), token)
		if err != nil {
			writeAuthError(w, http.StatusServiceUnavailable, "authentication_unavailable")
			return
		}
		if !valid {
			writeAuthError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if len(allowed) != 0 {
			if !principal.allows(allowed) {
				writeAuthError(w, http.StatusForbidden, "forbidden")
				return
			}
		}
		r = r.WithContext(context.WithValue(r.Context(), principalContextKey{}, principal))
		if r.Method != http.MethodGet && r.Method != http.MethodHead && (principal.Role == "admin" || principal.Role == "worker" || principal.Crew) && s.db != nil {
			s.auditWrite(principal, r, next, w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// OptionalAuthentication allows anonymous requests but attaches a verified
// principal when a valid bearer token is supplied. A supplied invalid token
// still fails closed rather than silently falling back to anonymous access.
func (s *Service) OptionalAuthentication(next http.Handler, unavailableCode string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Add("Vary", "Authorization")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}
		token := BearerToken(header)
		if token == "" {
			writeAuthError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if s == nil {
			writeAuthError(w, http.StatusServiceUnavailable, unavailableCode)
			return
		}
		principal, valid, err := s.Authenticate(r.Context(), token)
		if err != nil {
			writeAuthError(w, http.StatusServiceUnavailable, unavailableCode)
			return
		}
		if !valid {
			writeAuthError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalContextKey{}, principal)))
	})
}

// SessionIdentity reads only a principal attached by RequireRoles.
func SessionIdentity(r *http.Request) (string, bool) {
	principal, ok := PrincipalFromRequest(r)
	return principal.ID, ok && principal.ID != ""
}

// RoleIdentity reads a principal attached by RequireRoles and checks roles.
func RoleIdentity(roles ...string) func(*http.Request) (string, bool) {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(r *http.Request) (string, bool) {
		principal, ok := PrincipalFromRequest(r)
		if !ok || principal.ID == "" {
			return "", false
		}
		if !principal.allows(allowed) {
			return "", false
		}
		return principal.ID, true
	}
}

func writeAuthError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":%q}`+"\n", code)
}
