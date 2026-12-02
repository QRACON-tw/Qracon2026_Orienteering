package scoring

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrQuestionSlotUnavailable = errors.New("question slot is unavailable")
	ErrQuestionSlotClosed      = errors.New("question slot is not open")
)

// QuestionSlot must come from a trusted agenda resolver. The request body is
// never authoritative for a slot's canonical ID or availability window.
type QuestionSlot struct {
	ID       string
	OpensAt  time.Time
	ClosesAt time.Time
}

type QuestionSlotResolver func(context.Context, string) (QuestionSlot, error)

type QuestionInput struct {
	WorkerID      string
	ParticipantID string
	Slot          QuestionSlot
}

type QuestionAwardResult struct {
	SlotID          string
	Points          int
	AlreadyAwarded  bool
	AlreadyRecorded bool
}

type QuestionRepository interface {
	AwardQuestion(context.Context, QuestionInput, time.Time) (QuestionAwardResult, error)
}

type QuestionService struct {
	repository QuestionRepository
	clock      Clock
}

func NewQuestionService(repository QuestionRepository, clock Clock) *QuestionService {
	return &QuestionService{repository: repository, clock: clock}
}

func (s *QuestionService) AwardQuestion(ctx context.Context, input QuestionInput) (QuestionAwardResult, error) {
	input.WorkerID = strings.TrimSpace(input.WorkerID)
	input.ParticipantID = strings.TrimSpace(input.ParticipantID)
	if input.WorkerID == "" || input.ParticipantID == "" || !validQuestionSlot(input.Slot) {
		return QuestionAwardResult{}, ErrInvalidInput
	}
	if s == nil || s.repository == nil || s.clock == nil {
		return QuestionAwardResult{}, ErrUnavailable
	}
	now := s.clock.Now().UTC()
	if now.IsZero() {
		return QuestionAwardResult{}, ErrUnavailable
	}
	result, err := s.repository.AwardQuestion(ctx, input, now)
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("award qualifying question: %w", err)
	}
	return result, nil
}

func validQuestionSlot(slot QuestionSlot) bool {
	return slot.ID != "" && slot.ID == strings.TrimSpace(slot.ID) && len(slot.ID) <= 128 &&
		!slot.OpensAt.IsZero() && !slot.ClosesAt.IsZero() && slot.ClosesAt.After(slot.OpensAt)
}
