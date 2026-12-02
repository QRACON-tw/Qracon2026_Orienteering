// Package results serves the authenticated participant's post-event recap.
package results

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrUnavailable     = errors.New("results are unavailable")
	ErrUnauthenticated = errors.New("results require an authenticated attendee")
	ErrFeatureClosed   = errors.New("post-event results are closed")
	ErrNotReady        = errors.New("post-event results are not ready")
	ErrNotFound        = errors.New("participant result snapshot is unavailable")
)

type UserID string

type Result struct {
	DisplayName             string    `json:"displayName"`
	AvatarID                string    `json:"avatarId"`
	Level                   string    `json:"level"`
	QualifyingActivityCount int64     `json:"qualifyingActivityCount"`
	QXP                     int64     `json:"qxp"`
	LotteryTicketCount      int64     `json:"lotteryTicketCount"`
	SnapshotVersion         int64     `json:"snapshotVersion"`
	CutoffAt                time.Time `json:"cutoffAt"`
	SnapshotCreatedAt       time.Time `json:"snapshotCreatedAt"`
}

type Repository interface {
	LoadResult(context.Context, UserID) (Result, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) GetResult(ctx context.Context, userID UserID) (Result, error) {
	userID = UserID(strings.TrimSpace(string(userID)))
	if userID == "" {
		return Result{}, ErrUnauthenticated
	}
	if s == nil || s.repository == nil {
		return Result{}, ErrUnavailable
	}
	result, err := s.repository.LoadResult(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrUnauthenticated) ||
			errors.Is(err, ErrFeatureClosed) || errors.Is(err, ErrNotReady) || errors.Is(err, ErrNotFound) {
			return Result{}, err
		}
		return Result{}, fmt.Errorf("load participant results: %w", err)
	}
	if result.DisplayName == "" || result.AvatarID == "" || result.Level == "" ||
		result.QualifyingActivityCount < 0 || result.QXP < 0 || result.LotteryTicketCount < 0 ||
		result.SnapshotVersion <= 0 || result.CutoffAt.IsZero() || result.SnapshotCreatedAt.IsZero() {
		return Result{}, fmt.Errorf("load participant results: invalid read model: %w", ErrUnavailable)
	}
	result.CutoffAt = result.CutoffAt.UTC()
	result.SnapshotCreatedAt = result.SnapshotCreatedAt.UTC()
	return result, nil
}
