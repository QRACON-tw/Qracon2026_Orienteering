// Package badges issues opaque tokens for NFC badge landing pages.
package badges

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

var (
	ErrUnavailable     = errors.New("badge service is unavailable")
	ErrUnauthenticated = errors.New("badge operation requires an authenticated administrator")
	ErrForbidden       = errors.New("badge operation requires an active administrator")
	ErrInvalidToken    = errors.New("badge token is invalid")
	ErrInvalidAction   = errors.New("badge status action is invalid")
	ErrNotWritten      = errors.New("badge must be written before handoff")
	ErrNotFound        = errors.New("badge token is unavailable")
	ErrFeatureClosed   = errors.New("post-event results are closed")
)

type StatusAction string

const (
	MarkWritten StatusAction = "written"
	MarkHanded  StatusAction = "handed"
)

// IdentityResolver must return the ID from an already-authenticated server-side
// principal. Authorization is checked again against the database.
type IdentityResolver func(*http.Request) (string, bool)

// Repository provides transactional badge token management.
type Repository interface {
	RotateToken(context.Context, string, string) (TokenRotation, error)
	UpdateStatus(context.Context, string, string, StatusAction) (BadgeStatus, error)
	LoadPublicSummary(context.Context, string, string) (PublicBadgeSummary, error)
}

// TokenRotation contains the replacement token to write to the NFC badge.
type TokenRotation struct {
	ReplacementToken string `json:"replacementToken"`
}

// BadgeStatus contains operational NFC lifecycle state and never exposes a token.
type BadgeStatus struct {
	NFCWritten bool       `json:"nfcWritten"`
	HandedAt   *time.Time `json:"handedAt"`
}

// PublicBadgeSummary contains only the aggregate values approved for the
// unauthenticated NFC landing page. IsOwner is true only for the active
// attendee authenticated by the request.
type PublicBadgeSummary struct {
	Level                   string `json:"level"`
	QXP                     int64  `json:"qxp"`
	QualifyingActivityCount int64  `json:"qualifyingActivityCount"`
	IsOwner                 bool   `json:"isOwner"`
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) RotateToken(ctx context.Context, actorID, currentToken string) (TokenRotation, error) {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return TokenRotation{}, ErrUnauthenticated
	}
	if !validToken(currentToken) {
		return TokenRotation{}, ErrInvalidToken
	}
	if s == nil || s.repository == nil {
		return TokenRotation{}, ErrUnavailable
	}
	rotation, err := s.repository.RotateToken(ctx, actorID, currentToken)
	if err != nil {
		return TokenRotation{}, err
	}
	return rotation, nil
}

func (s *Service) UpdateStatus(ctx context.Context, actorID, token string, action StatusAction) (BadgeStatus, error) {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return BadgeStatus{}, ErrUnauthenticated
	}
	if !validToken(token) {
		return BadgeStatus{}, ErrInvalidToken
	}
	if action != MarkWritten && action != MarkHanded {
		return BadgeStatus{}, ErrInvalidAction
	}
	if s == nil || s.repository == nil {
		return BadgeStatus{}, ErrUnavailable
	}
	return s.repository.UpdateStatus(ctx, actorID, token, action)
}

func (s *Service) GetPublicSummary(ctx context.Context, token, viewerID string) (PublicBadgeSummary, error) {
	if s == nil || s.repository == nil {
		return PublicBadgeSummary{}, ErrUnavailable
	}
	summary, err := s.repository.LoadPublicSummary(ctx, token, strings.TrimSpace(viewerID))
	if err != nil {
		if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrFeatureClosed) ||
			errors.Is(err, ErrNotFound) {
			return PublicBadgeSummary{}, err
		}
		return PublicBadgeSummary{}, errors.Join(ErrUnavailable, err)
	}
	switch summary.Level {
	case "Q", "S", "SS", "SSS":
	default:
		return PublicBadgeSummary{}, errors.Join(ErrUnavailable, errors.New("invalid public badge level"))
	}
	if summary.QXP < 0 || summary.QualifyingActivityCount < 0 {
		return PublicBadgeSummary{}, errors.Join(ErrUnavailable, errors.New("invalid public badge summary"))
	}
	return summary, nil
}

func validToken(token string) bool {
	if len(token) != 10 {
		return false
	}
	for index := 0; index < len(token); index++ {
		if !strings.ContainsRune(crockfordBase32, rune(token[index])) {
			return false
		}
	}
	return true
}
