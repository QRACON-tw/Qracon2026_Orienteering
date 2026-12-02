// Package nfcfragments records and privately exposes each attendee's NFC
// fragment collection. Credential and card-format verification remain behind
// an adapter because those contracts are still being verified.
package nfcfragments

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const FragmentCount = 13

const (
	BadgeRewardID       = "nfc-collector"
	AchievementRewardID = "nfc-full-set"
)

const (
	fragmentAcquisitionMethod  = "nfc"
	badgeThresholdMethod       = "nfc_fragments_11_of_13"
	achievementThresholdMethod = "nfc_fragments_13_of_13"
)

var (
	ErrNotConfigured      = errors.New("NFC fragment collection is not configured")
	ErrUnknownUser        = errors.New("user does not exist")
	ErrInvalidUserID      = errors.New("invalid user ID")
	ErrInvalidCredential  = errors.New("invalid NFC credential")
	ErrCredentialRejected = errors.New("NFC credential could not be verified")
	ErrInvalidFragment    = errors.New("verified fragment ID is outside the configured set")
)

// FragmentID is an internal, server-resolved ordinal from 1 through 13. It is
// never accepted as a client-supplied collection command.
type FragmentID int16

// UserID must come from the authenticated server-side principal, not request
// JSON or an NFC credential.
type UserID string

// CredentialVerifier is the adapter boundary for the eventual NFC format.
// Implementations must validate a credential against the private card
// registry and return only its server-side fragment mapping. They must not log
// or persist credential bytes. The format is intentionally unspecified here.
type CredentialVerifier interface {
	Verify(context.Context, []byte) (FragmentID, error)
}

// FragmentAcquisition is the server-confirmed record for one fragment.
type FragmentAcquisition struct {
	FragmentID FragmentID
	Method     string
	AcquiredAt time.Time
}

// RewardAcquisition records one threshold reward independently from the
// fragment that happened to complete the threshold.
type RewardAcquisition struct {
	RewardID   string
	Method     string
	AcquiredAt time.Time
}

// CollectionSnapshot is a consistent read of one attendee's confirmed
// fragments and threshold rewards.
type CollectionSnapshot struct {
	CollectedCount int
	Fragments      []FragmentAcquisition
	Rewards        []RewardAcquisition
}

// CollectionResult describes the authenticated user's own collection. Newly
// awarded rewards are returned only on the request that first crosses a
// threshold; repeated scans remain idempotent.
type CollectionResult struct {
	Fragment       FragmentAcquisition
	CollectedCount int
	NewlyCollected bool
	NewlyAwarded   []RewardAcquisition
}

type acquisitionStore interface {
	record(context.Context, UserID, FragmentID) (CollectionResult, error)
	collection(context.Context, UserID) (CollectionSnapshot, error)
}

// Service combines a trusted credential verifier with the durable collection
// store. The HTTP layer should construct it only after authentication is in
// place and pass the authenticated user's ID to Collect.
type Service struct {
	store    acquisitionStore
	verifier CredentialVerifier
}

// NewService wires the domain operation to PostgreSQL and a trusted verifier.
// A nil dependency leaves the feature safely unavailable until integration.
func NewService(db *sql.DB, verifier CredentialVerifier) *Service {
	var store acquisitionStore
	if db != nil {
		store = postgresStore{db: db}
	}
	return &Service{store: store, verifier: verifier}
}

// GetCollection returns only the authenticated attendee's server-confirmed
// collection. It does not require the NFC credential verifier used by Collect.
func (s *Service) GetCollection(ctx context.Context, authenticatedUserID UserID) (CollectionSnapshot, error) {
	if authenticatedUserID == "" {
		return CollectionSnapshot{}, ErrInvalidUserID
	}
	if s == nil || s.store == nil {
		return CollectionSnapshot{}, ErrNotConfigured
	}
	return s.store.collection(ctx, authenticatedUserID)
}

// Collect verifies an opaque NFC credential before recording anything. It
// accepts no fragment ID or acquisition method from the caller. Credential
// bytes are handed only to the verifier and never included in results.
func (s *Service) Collect(ctx context.Context, authenticatedUserID UserID, credential []byte) (CollectionResult, error) {
	if authenticatedUserID == "" {
		return CollectionResult{}, ErrInvalidUserID
	}
	if s == nil || s.store == nil || s.verifier == nil {
		return CollectionResult{}, ErrNotConfigured
	}
	if len(credential) == 0 {
		return CollectionResult{}, ErrInvalidCredential
	}

	fragmentID, err := s.verifier.Verify(ctx, credential)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return CollectionResult{}, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return CollectionResult{}, context.DeadlineExceeded
		}
		// Do not forward verifier diagnostics: they may contain sensitive input.
		return CollectionResult{}, ErrCredentialRejected
	}
	if fragmentID < 1 || fragmentID > FragmentCount {
		return CollectionResult{}, ErrInvalidFragment
	}
	return s.store.record(ctx, authenticatedUserID, fragmentID)
}
