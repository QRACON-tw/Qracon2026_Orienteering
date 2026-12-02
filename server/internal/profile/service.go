// Package profile builds the authenticated participant's personal summary.
package profile

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrUnavailable      = errors.New("profile is unavailable")
	ErrUnauthenticated  = errors.New("profile requires an authenticated attendee")
	ErrInvalidAvatar    = errors.New("avatar is not in the system catalog")
	ErrInvalidReadModel = errors.New("profile repository returned invalid data")
)

type UserID string

type Snapshot struct {
	DisplayName             string
	School                  *string
	AvatarID                string
	QualifyingActivityCount int64
	QXP                     int64
}

type Repository interface {
	LoadProfile(context.Context, UserID) (Snapshot, error)
	SaveAvatar(context.Context, UserID, string) error
}

type Profile struct {
	DisplayName             string  `json:"displayName"`
	School                  *string `json:"school"`
	AvatarID                string  `json:"avatarId"`
	Level                   string  `json:"level"`
	QualifyingActivityCount int64   `json:"qualifyingActivityCount"`
	NextLevel               *string `json:"nextLevel"`
	ActivitiesToNextLevel   int64   `json:"activitiesToNextLevel"`
	QXP                     int64   `json:"qxp"`
	LotteryTicketCount      int64   `json:"lotteryTicketCount"`
	QXPTowardNextTicket     int64   `json:"qxpTowardNextTicket"`
	QXPToNextTicket         int64   `json:"qxpToNextTicket"`
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) GetProfile(ctx context.Context, userID UserID) (Profile, error) {
	if userID == "" {
		return Profile{}, ErrUnauthenticated
	}
	if s == nil || s.repository == nil {
		return Profile{}, ErrUnavailable
	}

	snapshot, err := s.repository.LoadProfile(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrUnavailable) {
			return Profile{}, ErrUnavailable
		}
		return Profile{}, fmt.Errorf("load participant profile: %w", err)
	}
	if snapshot.DisplayName == "" || snapshot.AvatarID == "" || snapshot.QualifyingActivityCount < 0 || snapshot.QXP < 0 {
		return Profile{}, ErrInvalidReadModel
	}

	_, nextLevel, activitiesToNext := deriveLevel(snapshot.QualifyingActivityCount)
	// 2026-12-02: level follows QXP (Q 0, S 200, SS 600, SSS 1200) and tickets = QXP/150 + level bonus
	// (Q 1, S 3, SS 5, SSS 7), the same rule the lottery uses.
	level, bonus := "Q", int64(1)
	switch {
	case snapshot.QXP >= 1200:
		level, bonus = "SSS", 7
	case snapshot.QXP >= 600:
		level, bonus = "SS", 5
	case snapshot.QXP >= 200:
		level, bonus = "S", 3
	}
	tickets := snapshot.QXP/150 + bonus
	qxpTowardNextTicket := snapshot.QXP % 150

	return Profile{
		DisplayName:             snapshot.DisplayName,
		School:                  snapshot.School,
		AvatarID:                snapshot.AvatarID,
		Level:                   level,
		QualifyingActivityCount: snapshot.QualifyingActivityCount,
		NextLevel:               nextLevel,
		ActivitiesToNextLevel:   activitiesToNext,
		QXP:                     snapshot.QXP,
		LotteryTicketCount:      tickets,
		QXPTowardNextTicket:     qxpTowardNextTicket,
		QXPToNextTicket:         150 - qxpTowardNextTicket,
	}, nil
}

func (s *Service) UpdateAvatar(ctx context.Context, userID UserID, avatarID string) error {
	if userID == "" {
		return ErrUnauthenticated
	}
	if !IsSystemAvatar(avatarID) {
		return ErrInvalidAvatar
	}
	if s == nil || s.repository == nil {
		return ErrUnavailable
	}
	if err := s.repository.SaveAvatar(ctx, userID, avatarID); err != nil {
		if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrUnauthenticated) {
			return err
		}
		return fmt.Errorf("save participant avatar: %w", err)
	}
	return nil
}

func deriveLevel(count int64) (level string, nextLevel *string, activitiesToNext int64) {
	switch {
	case count >= 7:
		return "SSS", nil, 0
	case count >= 5:
		next := "SSS"
		return "SS", &next, 7 - count
	case count >= 3:
		next := "SS"
		return "S", &next, 5 - count
	default:
		next := "S"
		return "Q", &next, 3 - count
	}
}
