// Package demomode contains the fixed, synthetic configuration used by the
// loopback-only local trial environment.
package demomode

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/url"
	"strings"
	"time"

	"qracon-orienteering/server/internal/scoring"
)

const (
	DatabaseAddress = "127.0.0.1:15432"
	DatabaseName    = "qracon_demo"
	DatabaseUser    = "qracon_demo"
	DatabasePass    = "qracon_demo_local_only"

	RedisAddress = "127.0.0.1:16379"
	RedisUser    = "default"
	RedisPass    = "qracon_demo_local_only"

	ListenAddress = "127.0.0.1:18080"
	WebOrigin     = "http://localhost:4323"

	ParticipantID   = "demo-attendee"
	ParticipantCode = "QRACON-DEMO-PARTICIPANT-001"
	AttendeeTicket  = "DEMO-ATTENDEE"
	AttendeePass    = "00000000"
	WorkerID        = "demo-worker"
	WorkerTicket    = "DEMO-WORKER"
	WorkerPass      = "11111111"
	QuestionSlotID  = "demo-slot-01"
)

// ValidateDatabaseURL refuses every database except the fixed local demo
// database. Both the API and fixture seeder call this before connecting.
func ValidateDatabaseURL(value string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Opaque != "" || parsed.User == nil ||
		(parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
		parsed.Hostname() != "127.0.0.1" || parsed.Port() != "15432" ||
		parsed.Path != "/"+DatabaseName || parsed.RawQuery != "sslmode=disable" ||
		parsed.Fragment != "" {
		return errors.New("local demo requires its fixed loopback PostgreSQL configuration")
	}
	username := parsed.User.Username()
	password, hasPassword := parsed.User.Password()
	if username != DatabaseUser || !hasPassword || password != DatabasePass {
		return errors.New("local demo requires its fixed loopback PostgreSQL configuration")
	}
	return nil
}

// ResolveParticipantCode accepts only the synthetic participant credential.
// The supplied value is compared in memory and is never persisted or logged.
func ResolveParticipantCode(_ context.Context, code string) (string, error) {
	if subtle.ConstantTimeCompare([]byte(code), []byte(ParticipantCode)) != 1 {
		return "", scoring.ErrInvalidParticipantCode
	}
	return ParticipantID, nil
}

// ResolveQuestionSlot accepts the single synthetic agenda slot used by the
// isolated loopback demo. Production mode does not inject this resolver.
func ResolveQuestionSlot(ctx context.Context, slotID string) (scoring.QuestionSlot, error) {
	if err := ctx.Err(); err != nil {
		return scoring.QuestionSlot{}, err
	}
	if slotID != QuestionSlotID {
		return scoring.QuestionSlot{}, scoring.ErrQuestionSlotUnavailable
	}
	return scoring.QuestionSlot{
		ID:       QuestionSlotID,
		OpensAt:  time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC),
		ClosesAt: time.Date(2099, time.December, 31, 23, 59, 59, 0, time.UTC),
	}, nil
}
