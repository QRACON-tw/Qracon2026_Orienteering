// Package tasks defines the authenticated task overview read contract.
//
// It does not contain task seeds, persistence queries, or schedule policy.
// Those must be supplied by an adapter using the verified server-side task
// catalog and opening schedule.
package tasks

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
)

var (
	ErrUnavailable      = errors.New("task overview is unavailable")
	ErrUnauthenticated  = errors.New("task overview requires an authenticated user")
	ErrInvalidReadModel = errors.New("task overview repository returned invalid data")
)

type UserID string

type AvailabilityStatus string

const (
	AvailabilityUpcoming  AvailabilityStatus = "upcoming"
	AvailabilityAvailable AvailabilityStatus = "available"
	AvailabilityClosed    AvailabilityStatus = "closed"
)

type ProgressStatus string

const (
	ProgressNotStarted ProgressStatus = "not_started"
	ProgressInProgress ProgressStatus = "in_progress"
	ProgressCompleted  ProgressStatus = "completed"
)

// Task is the response item described by GET /api/tasks/overview. Progress
// and open status are separate: completion never changes the task's schedule
// status. The repository must populate these values from authoritative server
// data; this package does not infer task definitions or time windows.
type Task struct {
	ID               string             `json:"id"`
	IconKey          string             `json:"iconKey"`
	Title            string             `json:"title"`
	QXPReward        int                `json:"qxpReward"`
	ListPosition     int                `json:"listPosition"`
	Description      string             `json:"description"`
	CompletionMethod string             `json:"completionMethod"`
	LocationLabel    string             `json:"locationLabel"`
	LocationDetail   string             `json:"locationDetail"`
	MapNodeID        *string            `json:"mapNodeId"`
	Difficulty       int                `json:"difficulty"`
	MethodIsSpoiler  bool               `json:"methodIsSpoiler"`
	OpenStatus       AvailabilityStatus `json:"openStatus"`
	Progress         ProgressStatus     `json:"progress"`
}

type Overview struct {
	ServerTime       time.Time  `json:"serverTime"`
	NextTransitionAt *time.Time `json:"nextTransitionAt"`
	Tasks            []Task     `json:"tasks"`
}

// OverviewSnapshot is a repository read model evaluated at the supplied
// server time. Configured must be true only when both the task catalog and its
// server-side opening schedule are available. A repository must return
// ErrUnavailable when either source is absent or cannot be resolved; an empty
// task slice must never stand in for missing configuration.
//
// NextTransitionAt is the earliest future time at which any returned task's
// open status changes, or nil when no later status transition is scheduled.
//
// User-specific data must be scoped strictly to UserID. This interface has no
// way to request or return another participant's progress.
type OverviewSnapshot struct {
	Configured       bool
	NextTransitionAt *time.Time
	Tasks            []Task
}

// Repository loads task definitions, authoritative open statuses, and only
// the specified user's progress. asOf is supplied by the service's server
// clock and must be the time basis for status and next-transition calculation.
// The repository must not accept client-provided task IDs, statuses, or times.
type Repository interface {
	LoadOverview(context.Context, UserID, time.Time) (OverviewSnapshot, error)
}

// Clock supplies the server time used both in the response and in repository
// status evaluation.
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

func (s *Service) GetOverview(ctx context.Context, authenticatedUserID UserID) (Overview, error) {
	if authenticatedUserID == "" {
		return Overview{}, ErrUnauthenticated
	}
	if s == nil || s.repository == nil || s.clock == nil {
		return Overview{}, ErrUnavailable
	}

	serverTime := s.clock.Now().UTC()
	if serverTime.IsZero() {
		return Overview{}, ErrUnavailable
	}

	snapshot, err := s.repository.LoadOverview(ctx, authenticatedUserID, serverTime)
	if err != nil {
		if errors.Is(err, ErrUnavailable) {
			return Overview{}, ErrUnavailable
		}
		return Overview{}, fmt.Errorf("load task overview: %w", err)
	}
	if !snapshot.Configured || len(snapshot.Tasks) == 0 {
		return Overview{}, ErrUnavailable
	}
	if snapshot.NextTransitionAt != nil && !snapshot.NextTransitionAt.After(serverTime) {
		return Overview{}, ErrInvalidReadModel
	}

	tasks := append([]Task(nil), snapshot.Tasks...)
	seen := make(map[string]struct{}, len(tasks))
	for _, task := range tasks {
		if err := validateTask(task); err != nil {
			return Overview{}, err
		}
		if _, exists := seen[task.ID]; exists {
			return Overview{}, ErrInvalidReadModel
		}
		seen[task.ID] = struct{}{}
	}

	// Keep unfinished tasks first, ordered by difficulty and then their
	// configured list position. Completed tasks follow, preserving that list
	// order regardless of difficulty.
	sort.SliceStable(tasks, func(i, j int) bool {
		iCompleted := tasks[i].Progress == ProgressCompleted
		jCompleted := tasks[j].Progress == ProgressCompleted
		if iCompleted != jCompleted {
			return !iCompleted
		}
		if !iCompleted && tasks[i].Difficulty != tasks[j].Difficulty {
			return tasks[i].Difficulty < tasks[j].Difficulty
		}
		return tasks[i].ListPosition < tasks[j].ListPosition
	})

	var nextTransitionAt *time.Time
	if snapshot.NextTransitionAt != nil {
		next := snapshot.NextTransitionAt.UTC()
		nextTransitionAt = &next
	}

	return Overview{
		ServerTime:       serverTime,
		NextTransitionAt: nextTransitionAt,
		Tasks:            tasks,
	}, nil
}

func validateTask(task Task) error {
	if task.ID == "" || task.IconKey == "" || task.Title == "" || task.QXPReward < 0 || task.Difficulty < 1 || task.Difficulty > 3 {
		return ErrInvalidReadModel
	}
	switch task.OpenStatus {
	case AvailabilityUpcoming, AvailabilityAvailable, AvailabilityClosed:
	default:
		return ErrInvalidReadModel
	}
	switch task.Progress {
	case ProgressNotStarted, ProgressInProgress, ProgressCompleted:
	default:
		return ErrInvalidReadModel
	}
	return nil
}
