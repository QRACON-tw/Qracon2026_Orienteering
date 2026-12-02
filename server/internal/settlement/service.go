// Package settlement implements the post-cutoff ledger correction and lottery
// snapshot lock workflow.
package settlement

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrUnavailable           = errors.New("settlement is unavailable")
	ErrUnauthenticated       = errors.New("settlement requires an authenticated administrator")
	ErrForbidden             = errors.New("settlement requires an active administrator")
	ErrInvalidInput          = errors.New("settlement input is invalid")
	ErrCutoffNotReached      = errors.New("settlement cutoff has not been reached")
	ErrScoringLocked         = errors.New("lottery has started; settlement is locked")
	ErrEventNotReversible    = errors.New("score event is unavailable for correction")
	ErrAlreadyReversed       = errors.New("score event has already been reversed")
	ErrInitialSnapshot       = errors.New("initial settlement snapshot is required")
	ErrSnapshotNotFound      = errors.New("settlement snapshot is unavailable")
	ErrSnapshotStale         = errors.New("settlement snapshot source data has changed")
	ErrLedgerInvalid         = errors.New("score ledger cannot produce a valid settlement")
	ErrLotteryAlreadyStarted = errors.New("lottery has already started")
	ErrBackfillDuplicate     = errors.New("physical task scan already exists")
	ErrBackfillNotEligible   = errors.New("physical task event is not eligible for backfill")
)

type Clock interface {
	Now() time.Time
}

type Snapshot struct {
	ID                string     `json:"id"`
	Version           int64      `json:"version"`
	Status            string     `json:"status"`
	CutoffAt          time.Time  `json:"cutoffAt"`
	ScoreEventCount   int64      `json:"scoreEventCount"`
	SourceFingerprint string     `json:"-"`
	AttendeeCount     int64      `json:"attendeeCount"`
	TicketCount       int64      `json:"ticketCount"`
	SupersedesID      *string    `json:"supersedesId,omitempty"`
	CreatedBy         string     `json:"createdBy"`
	CreatedAt         time.Time  `json:"createdAt"`
	LockedBy          *string    `json:"lockedBy,omitempty"`
	LockedAt          *time.Time `json:"lockedAt,omitempty"`
}

type Reversal struct {
	EventID         string    `json:"eventId"`
	OriginalEventID string    `json:"originalEventId"`
	ParticipantID   string    `json:"participantId"`
	Points          int       `json:"points"`
	Reason          string    `json:"reason"`
	CreatedAt       time.Time `json:"createdAt"`
	AlreadyReversed bool      `json:"alreadyReversed"`
	Snapshot        Snapshot  `json:"snapshot"`
}

type BackfillInput struct {
	ParticipantID string
	TaskID        string
	Stage         string
	OccurredAt    time.Time
	Reason        string
	EvidenceRef   string
}

type Backfill struct {
	EventID       string    `json:"eventId"`
	ParticipantID string    `json:"participantId"`
	TaskID        string    `json:"taskId"`
	Stage         string    `json:"stage"`
	Points        int       `json:"points"`
	OccurredAt    time.Time `json:"occurredAt"`
	CreatedAt     time.Time `json:"createdAt"`
	Reason        string    `json:"reason"`
	EvidenceRef   string    `json:"evidenceRef"`
	Snapshot      Snapshot  `json:"snapshot"`
}

type LotteryLock struct {
	SnapshotID  string    `json:"snapshotId"`
	LockedBy    string    `json:"lockedBy"`
	LockedAt    time.Time `json:"lockedAt"`
	TicketCount int64     `json:"ticketCount"`
}

type ExportRoster struct {
	SnapshotID      string
	SnapshotVersion int64
	Finalized       bool
	Attendees       []ExportAttendee
}

type ExportAttendee struct {
	DisplayName    string
	Token          string
	Level          string
	AccessoryCount *int
}

type ScoreEventQuery struct {
	Limit        int
	Before       string
	TicketNumber string
}

type ScoreEvent struct {
	EventID           string    `json:"eventId"`
	ParticipantID     string    `json:"participantId"`
	TicketNumber      string    `json:"ticketNumber"`
	DisplayName       string    `json:"displayName"`
	RuleID            string    `json:"ruleId"`
	RuleLabel         string    `json:"ruleLabel"`
	Points            int       `json:"points"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"createdAt"`
	OccurredAt        time.Time `json:"occurredAt"`
	ReferenceType     *string   `json:"referenceType,omitempty"`
	ReferenceID       *string   `json:"referenceId,omitempty"`
	Reason            *string   `json:"reason,omitempty"`
	ActorID           *string   `json:"actorId,omitempty"`
	ReversesEventID   *string   `json:"reversesEventId,omitempty"`
	ReversedByEventID *string   `json:"reversedByEventId,omitempty"`
	TaskID            *string   `json:"taskId,omitempty"`
	TaskTitle         *string   `json:"taskTitle,omitempty"`
	Stage             *string   `json:"stage,omitempty"`
}

type ScoreEventPage struct {
	Events     []ScoreEvent `json:"events"`
	NextCursor *string      `json:"nextCursor"`
}

type Repository interface {
	CreateSnapshot(context.Context, string, time.Time) (Snapshot, error)
	ListSnapshots(context.Context, string) ([]Snapshot, error)
	ListScoreEvents(context.Context, string, ScoreEventQuery) (ScoreEventPage, error)
	ReverseEvent(context.Context, string, string, string, time.Time) (Reversal, error)
	BackfillScan(context.Context, string, BackfillInput, time.Time) (Backfill, error)
	LockLottery(context.Context, string, string, time.Time) (LotteryLock, error)
	ExportAttendees(context.Context, string) (ExportRoster, error)
}

type Service struct {
	repository Repository
	clock      Clock
}

func NewService(repository Repository, clock Clock) *Service {
	return &Service{repository: repository, clock: clock}
}

func (s *Service) CreateSnapshot(ctx context.Context, actorID string) (Snapshot, error) {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return Snapshot{}, ErrUnauthenticated
	}
	if s == nil || s.repository == nil {
		return Snapshot{}, ErrUnavailable
	}
	now, err := s.now()
	if err != nil {
		return Snapshot{}, err
	}
	snapshot, err := s.repository.CreateSnapshot(ctx, actorID, now)
	if err != nil {
		return Snapshot{}, fmt.Errorf("create settlement snapshot: %w", err)
	}
	return snapshot, nil
}

func (s *Service) ListSnapshots(ctx context.Context, actorID string) ([]Snapshot, error) {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return nil, ErrUnauthenticated
	}
	if s == nil || s.repository == nil {
		return nil, ErrUnavailable
	}
	snapshots, err := s.repository.ListSnapshots(ctx, actorID)
	if err != nil {
		return nil, fmt.Errorf("list settlement snapshots: %w", err)
	}
	return snapshots, nil
}

func (s *Service) ListScoreEvents(ctx context.Context, actorID string, query ScoreEventQuery) (ScoreEventPage, error) {
	actorID = strings.TrimSpace(actorID)
	query.Before = strings.TrimSpace(query.Before)
	query.TicketNumber = strings.TrimSpace(query.TicketNumber)
	if actorID == "" {
		return ScoreEventPage{}, ErrUnauthenticated
	}
	if query.Limit < 1 || query.Limit > 100 || len(query.Before) > 128 || len(query.TicketNumber) > 128 {
		return ScoreEventPage{}, ErrInvalidInput
	}
	if s == nil || s.repository == nil {
		return ScoreEventPage{}, ErrUnavailable
	}
	page, err := s.repository.ListScoreEvents(ctx, actorID, query)
	if err != nil {
		return ScoreEventPage{}, fmt.Errorf("list score events: %w", err)
	}
	return page, nil
}

func (s *Service) ReverseEvent(ctx context.Context, actorID, eventID, reason string) (Reversal, error) {
	actorID = strings.TrimSpace(actorID)
	eventID = strings.TrimSpace(eventID)
	reason = strings.TrimSpace(reason)
	if actorID == "" {
		return Reversal{}, ErrUnauthenticated
	}
	if eventID == "" || len(eventID) > 128 || reason == "" || len(reason) > 1000 {
		return Reversal{}, ErrInvalidInput
	}
	if s == nil || s.repository == nil {
		return Reversal{}, ErrUnavailable
	}
	now, err := s.now()
	if err != nil {
		return Reversal{}, err
	}
	reversal, err := s.repository.ReverseEvent(ctx, actorID, eventID, reason, now)
	if err != nil {
		return Reversal{}, fmt.Errorf("reverse score event: %w", err)
	}
	return reversal, nil
}

func (s *Service) BackfillScan(ctx context.Context, actorID string, input BackfillInput) (Backfill, error) {
	actorID = strings.TrimSpace(actorID)
	input.ParticipantID = strings.TrimSpace(input.ParticipantID)
	input.TaskID = strings.TrimSpace(input.TaskID)
	input.Stage = strings.TrimSpace(input.Stage)
	input.Reason = strings.TrimSpace(input.Reason)
	input.EvidenceRef = strings.TrimSpace(input.EvidenceRef)
	if actorID == "" {
		return Backfill{}, ErrUnauthenticated
	}
	if input.ParticipantID == "" || len(input.ParticipantID) > 128 || input.TaskID == "" || len(input.TaskID) > 128 ||
		(input.Stage != "first" && input.Stage != "complete") || input.OccurredAt.IsZero() ||
		input.Reason == "" || len(input.Reason) > 1000 || input.EvidenceRef == "" || len(input.EvidenceRef) > 128 {
		return Backfill{}, ErrInvalidInput
	}
	if s == nil || s.repository == nil {
		return Backfill{}, ErrUnavailable
	}
	now, err := s.now()
	if err != nil {
		return Backfill{}, err
	}
	backfill, err := s.repository.BackfillScan(ctx, actorID, input, now)
	if err != nil {
		return Backfill{}, fmt.Errorf("backfill physical task scan: %w", err)
	}
	return backfill, nil
}

func (s *Service) LockLottery(ctx context.Context, actorID, snapshotID string) (LotteryLock, error) {
	actorID = strings.TrimSpace(actorID)
	snapshotID = strings.TrimSpace(snapshotID)
	if actorID == "" {
		return LotteryLock{}, ErrUnauthenticated
	}
	if snapshotID == "" || len(snapshotID) > 128 {
		return LotteryLock{}, ErrInvalidInput
	}
	if s == nil || s.repository == nil {
		return LotteryLock{}, ErrUnavailable
	}
	now, err := s.now()
	if err != nil {
		return LotteryLock{}, err
	}
	lock, err := s.repository.LockLottery(ctx, actorID, snapshotID, now)
	if err != nil {
		return LotteryLock{}, fmt.Errorf("lock lottery roster: %w", err)
	}
	return lock, nil
}

func (s *Service) ExportAttendees(ctx context.Context, actorID string) (ExportRoster, error) {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return ExportRoster{}, ErrUnauthenticated
	}
	if s == nil || s.repository == nil {
		return ExportRoster{}, ErrUnavailable
	}
	roster, err := s.repository.ExportAttendees(ctx, actorID)
	if err != nil {
		return ExportRoster{}, fmt.Errorf("export attendee roster: %w", err)
	}
	return roster, nil
}

func (s *Service) now() (time.Time, error) {
	if s == nil || s.repository == nil || s.clock == nil {
		return time.Time{}, ErrUnavailable
	}
	now := s.clock.Now().UTC()
	if now.IsZero() {
		return time.Time{}, ErrUnavailable
	}
	return now, nil
}
