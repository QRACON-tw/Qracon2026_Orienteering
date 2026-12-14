// Package announcements implements authenticated announcement browsing and
// staff publishing controls.
package announcements

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrUnavailable = errors.New("announcements are unavailable")
	ErrForbidden   = errors.New("active staff access is required")
	ErrNotFound    = errors.New("announcement was not found")
	ErrInvalid     = errors.New("announcement request is invalid")
)

const (
	maxTitleRunes    = 200
	maxCategoryRunes = 64
	maxBodyBytes     = 48 << 10
	maxListBatch     = 100
)

type PublicAnnouncement struct {
	ID                     string    `json:"id"`
	Category               *string   `json:"category"`
	Title                  string    `json:"title"`
	BodyMarkdown           string    `json:"bodyMarkdown"`
	PublishedByDisplayName string    `json:"publishedByDisplayName"`
	PublishedAt            time.Time `json:"publishedAt"`
	IsPinned               bool      `json:"isPinned"`
}

type StaffAnnouncement struct {
	ID                     string     `json:"id"`
	Category               *string    `json:"category"`
	Title                  string     `json:"title"`
	BodyMarkdown           string     `json:"bodyMarkdown"`
	PublishedByDisplayName string     `json:"publishedByDisplayName"`
	PublishedAt            time.Time  `json:"publishedAt"`
	UnpublishAt            *time.Time `json:"unpublishAt"`
	IsPublished            bool       `json:"isPublished"`
	IsPinned               bool       `json:"isPinned"`
	UpdatedAt              time.Time  `json:"updatedAt"`
}

type CreateInput struct {
	Title        string
	BodyMarkdown string
	Category     *string
	UnpublishAt  *time.Time
	IsPinned     bool
}

// PatchInput keeps explicit nulls distinct from omitted fields for category
// and unpublishAt, which can both be cleared by staff.
type PatchInput struct {
	Title              *string
	BodyMarkdown       *string
	Category           *string
	CategorySpecified  bool
	UnpublishAt        *time.Time
	UnpublishSpecified bool
	IsPublished        *bool
	IsPinned           *bool
}

type Repository interface {
	ListPublic(context.Context) ([]PublicAnnouncement, error)
	ListStaff(context.Context, string) ([]StaffAnnouncement, error)
	Create(context.Context, string, CreateInput) (StaffAnnouncement, error)
	Update(context.Context, string, string, PatchInput) (StaffAnnouncement, error)
	ExpireDue(context.Context, int) (int, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) ListPublic(ctx context.Context) ([]PublicAnnouncement, error) {
	if s == nil || s.repository == nil {
		return nil, ErrUnavailable
	}
	return s.repository.ListPublic(ctx)
}

func (s *Service) ListStaff(ctx context.Context, actorID string) ([]StaffAnnouncement, error) {
	if s == nil || s.repository == nil {
		return nil, ErrUnavailable
	}
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return nil, ErrForbidden
	}
	return s.repository.ListStaff(ctx, actorID)
}

func (s *Service) Create(ctx context.Context, actorID string, input CreateInput) (StaffAnnouncement, error) {
	if s == nil || s.repository == nil {
		return StaffAnnouncement{}, ErrUnavailable
	}
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return StaffAnnouncement{}, ErrForbidden
	}
	var err error
	input.Title, err = normalizeRequired(input.Title, maxTitleRunes)
	if err != nil {
		return StaffAnnouncement{}, err
	}
	input.BodyMarkdown, err = normalizeBody(input.BodyMarkdown)
	if err != nil {
		return StaffAnnouncement{}, err
	}
	input.Category, err = normalizeCategory(input.Category)
	if err != nil {
		return StaffAnnouncement{}, err
	}
	if err := validateTaipeiTime(input.UnpublishAt); err != nil {
		return StaffAnnouncement{}, err
	}
	return s.repository.Create(ctx, actorID, input)
}

func (s *Service) Update(ctx context.Context, actorID, announcementID string, input PatchInput) (StaffAnnouncement, error) {
	if s == nil || s.repository == nil {
		return StaffAnnouncement{}, ErrUnavailable
	}
	actorID = strings.TrimSpace(actorID)
	announcementID = strings.TrimSpace(announcementID)
	if actorID == "" {
		return StaffAnnouncement{}, ErrForbidden
	}
	if !validID(announcementID) {
		return StaffAnnouncement{}, ErrNotFound
	}
	if input.Title == nil && input.BodyMarkdown == nil && !input.CategorySpecified &&
		!input.UnpublishSpecified && input.IsPublished == nil && input.IsPinned == nil {
		return StaffAnnouncement{}, ErrInvalid
	}
	if input.Title != nil {
		value, err := normalizeRequired(*input.Title, maxTitleRunes)
		if err != nil {
			return StaffAnnouncement{}, err
		}
		input.Title = &value
	}
	if input.BodyMarkdown != nil {
		value, err := normalizeBody(*input.BodyMarkdown)
		if err != nil {
			return StaffAnnouncement{}, err
		}
		input.BodyMarkdown = &value
	}
	if input.CategorySpecified {
		value, err := normalizeCategory(input.Category)
		if err != nil {
			return StaffAnnouncement{}, err
		}
		input.Category = value
	}
	if input.UnpublishSpecified {
		if err := validateTaipeiTime(input.UnpublishAt); err != nil {
			return StaffAnnouncement{}, err
		}
	}
	return s.repository.Update(ctx, actorID, announcementID, input)
}

func (s *Service) ExpireDue(ctx context.Context, limit int) (int, error) {
	if s == nil || s.repository == nil {
		return 0, ErrUnavailable
	}
	if limit < 1 || limit > maxListBatch {
		limit = maxListBatch
	}
	return s.repository.ExpireDue(ctx, limit)
}

func normalizeRequired(value string, maxRunes int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxRunes {
		return "", ErrInvalid
	}
	return value, nil
}

func normalizeBody(value string) (string, error) {
	if strings.TrimSpace(value) == "" || !utf8.ValidString(value) || len(value) > maxBodyBytes {
		return "", ErrInvalid
	}
	return value, nil
}

func normalizeCategory(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil, nil
	}
	if !utf8.ValidString(trimmed) || utf8.RuneCountInString(trimmed) > maxCategoryRunes {
		return nil, ErrInvalid
	}
	return &trimmed, nil
}

func validateTaipeiTime(value *time.Time) error {
	if value == nil {
		return nil
	}
	_, offset := value.Zone()
	if offset != 8*60*60 {
		return ErrInvalid
	}
	return nil
}

func validID(value string) bool {
	if len(value) < 12 || len(value) > 48 {
		return false
	}
	for _, char := range value {
		if !(char >= 'a' && char <= 'z') && !(char >= '0' && char <= '9') && char != '-' {
			return false
		}
	}
	return true
}
