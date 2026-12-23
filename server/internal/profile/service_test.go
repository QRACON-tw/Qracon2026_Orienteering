package profile

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	snapshot Snapshot
	err      error
}

func (f fakeRepository) LoadProfile(context.Context, UserID) (Snapshot, error) {
	return f.snapshot, f.err
}
func (f fakeRepository) SaveAvatar(context.Context, UserID, string) error { return nil }

// GetProfile shows the same level and ticket count the lottery uses (docs/15-scoring-rules-20261212.md).
func TestGetProfileLevelAndTickets(t *testing.T) {
	for _, c := range []struct {
		qxp          int64
		level        string
		tickets      int64
		towardNext   int64
		toNextTicket int64
	}{
		{0, "Q", 1, 0, 50},
		{120, "Q", 3, 20, 30},
		{200, "S", 7, 0, 50},
		{650, "SS", 18, 0, 50},
		{1234, "SSS", 31, 34, 16},
	} {
		svc := NewService(fakeRepository{snapshot: Snapshot{DisplayName: "測試", AvatarID: "a", QXP: c.qxp}})
		p, err := svc.GetProfile(context.Background(), "u1")
		if err != nil {
			t.Fatalf("qxp %d: %v", c.qxp, err)
		}
		if p.Level != c.level || p.LotteryTicketCount != c.tickets || p.QXPTowardNextTicket != c.towardNext || p.QXPToNextTicket != c.toNextTicket {
			t.Errorf("qxp %d: got %s/%d/%d/%d; want %s/%d/%d/%d", c.qxp, p.Level, p.LotteryTicketCount, p.QXPTowardNextTicket, p.QXPToNextTicket,
				c.level, c.tickets, c.towardNext, c.toNextTicket)
		}
	}
}

func TestGetProfileErrors(t *testing.T) {
	if _, err := NewService(fakeRepository{}).GetProfile(context.Background(), ""); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("empty user: %v", err)
	}
	if _, err := (*Service)(nil).GetProfile(context.Background(), "u1"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("nil service: %v", err)
	}
	if _, err := NewService(fakeRepository{snapshot: Snapshot{QXP: -1, DisplayName: "x", AvatarID: "a"}}).GetProfile(context.Background(), "u1"); !errors.Is(err, ErrInvalidReadModel) {
		t.Errorf("negative QXP: %v", err)
	}
}
