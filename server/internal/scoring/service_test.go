package scoring

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

type recordingRepository struct {
	got ScanInput
	err error
}

func (r *recordingRepository) AwardScan(_ context.Context, in ScanInput, _ time.Time) (AwardResult, error) {
	r.got = in
	return AwardResult{TaskID: in.TaskID, Stage: in.Stage, Points: 10}, r.err
}

func TestAwardScanValidatesInput(t *testing.T) {
	clock := fixedClock(time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
	for name, in := range map[string]ScanInput{
		"no worker":      {ParticipantID: "p", TaskID: "t", Stage: StageFirst},
		"no participant": {WorkerID: "w", TaskID: "t", Stage: StageFirst},
		"blank task":     {WorkerID: "w", ParticipantID: "p", TaskID: "   ", Stage: StageFirst},
		"bad stage":      {WorkerID: "w", ParticipantID: "p", TaskID: "t", Stage: "bonus"},
	} {
		if _, err := NewService(&recordingRepository{}, clock).AwardScan(context.Background(), in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: got %v; want ErrInvalidInput", name, err)
		}
	}
	if _, err := NewService(nil, clock).AwardScan(context.Background(), ScanInput{WorkerID: "w", ParticipantID: "p", TaskID: "t", Stage: StageFirst}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("nil repository: %v", err)
	}
}

func TestAwardScanTrimsAndPassesErrorsThrough(t *testing.T) {
	repo := &recordingRepository{}
	svc := NewService(repo, fixedClock(time.Now()))
	if _, err := svc.AwardScan(context.Background(), ScanInput{WorkerID: " w ", ParticipantID: " p", TaskID: "t ", Stage: StageComplete}); err != nil {
		t.Fatal(err)
	}
	if repo.got.WorkerID != "w" || repo.got.ParticipantID != "p" || repo.got.TaskID != "t" {
		t.Errorf("input not trimmed: %+v", repo.got)
	}
	repo.err = ErrCapReached
	if _, err := svc.AwardScan(context.Background(), ScanInput{WorkerID: "w", ParticipantID: "p", TaskID: "t", Stage: StageFirst}); !errors.Is(err, ErrCapReached) {
		t.Errorf("repository error not wrapped: %v", err)
	}
}
