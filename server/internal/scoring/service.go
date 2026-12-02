// Package scoring contains the server-side physical task award flow.
package scoring

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrUnavailable            = errors.New("scoring is unavailable")
	ErrInvalidInput           = errors.New("invalid scan input")
	ErrInvalidParticipantCode = errors.New("participant code is invalid")
	ErrUnknownParticipant     = errors.New("participant is unavailable")
	ErrWorkerForbidden        = errors.New("worker is not authorized")
	ErrTaskUnavailable        = errors.New("task is unavailable")
	ErrTaskClosed             = errors.New("task is closed")
	ErrScoringClosed          = errors.New("scoring cutoff has passed")
	ErrCapReached             = errors.New("scoring cap reached")
	ErrUnsupportedPolicy      = errors.New("scoring policy is not supported")
)

type Stage string

const (
	StageFirst    Stage = "first"
	StageComplete Stage = "complete"
)

type ScanInput struct {
	WorkerID      string
	ParticipantID string
	TaskID        string
	Stage         Stage
}

type AwardResult struct {
	TaskID         string `json:"taskId"`
	Stage          Stage  `json:"stage"`
	Points         int    `json:"awardedPoints"`
	AlreadyAwarded bool   `json:"alreadyAwarded"`
}

// Repository must resolve task points from server-owned rules, enforce the
// configured cutoff and caps, and write the scan, ledger event, and audit row
// in one transaction. Client-supplied points are never accepted.
type Repository interface {
	AwardScan(context.Context, ScanInput, time.Time) (AwardResult, error)
}

type Clock interface {
	Now() time.Time
}

type Service struct {
	repository Repository
	clock      Clock
}

func NewService(repository Repository, clock Clock) *Service {
	return &Service{repository: repository, clock: clock}
}

func (s *Service) AwardScan(ctx context.Context, input ScanInput) (AwardResult, error) {
	input.WorkerID = strings.TrimSpace(input.WorkerID)
	input.ParticipantID = strings.TrimSpace(input.ParticipantID)
	input.TaskID = strings.TrimSpace(input.TaskID)
	if input.WorkerID == "" || input.ParticipantID == "" || input.TaskID == "" || (input.Stage != StageFirst && input.Stage != StageComplete) {
		return AwardResult{}, ErrInvalidInput
	}
	if s == nil || s.repository == nil || s.clock == nil {
		return AwardResult{}, ErrUnavailable
	}

	now := s.clock.Now().UTC()
	if now.IsZero() {
		return AwardResult{}, ErrUnavailable
	}
	result, err := s.repository.AwardScan(ctx, input, now)
	if err != nil {
		return AwardResult{}, fmt.Errorf("award physical task scan: %w", err)
	}
	return result, nil
}
