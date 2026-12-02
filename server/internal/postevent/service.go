// Package postevent implements the manually controlled post-event feature switch.
package postevent

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("post-event feature is unavailable")
	ErrForbidden   = errors.New("administrator access is required")
)

type FeatureState struct {
	Enabled   bool       `json:"enabled"`
	UpdatedAt *time.Time `json:"updatedAt"`
	UpdatedBy *string    `json:"updatedBy"`
}

type Repository interface {
	Load(context.Context, string) (FeatureState, error)
	Set(context.Context, string, bool) (FeatureState, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Load(ctx context.Context, actorID string) (FeatureState, error) {
	if s == nil || s.repository == nil {
		return FeatureState{}, ErrUnavailable
	}
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return FeatureState{}, ErrForbidden
	}
	return s.repository.Load(ctx, actorID)
}

func (s *Service) Set(ctx context.Context, actorID string, enabled bool) (FeatureState, error) {
	if s == nil || s.repository == nil {
		return FeatureState{}, ErrUnavailable
	}
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return FeatureState{}, ErrForbidden
	}
	return s.repository.Set(ctx, actorID, enabled)
}
