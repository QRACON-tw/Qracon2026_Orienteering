package scoring

import (
	"context"
	"errors"
	"testing"
	"time"

	"qracon-orienteering/server/internal/dbtest"
)

// The physical-task award rules end to end: points, idempotency, completion cap, worker and participant checks,
// task window and the scoring cutoff.
// Needs a throwaway PostgreSQL: SCORING_TEST_DATABASE_URL=postgres://... go test ./internal/scoring -run Postgres
func TestPostgresAwardScan(t *testing.T) {
	db := dbtest.Open(t, "SCORING_TEST_DATABASE_URL")
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	var cutoff string
	if err := db.QueryRow(`SELECT value::text FROM config WHERE key='scoring.cutoff_at'`).Scan(&cutoff); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`UPDATE config SET value=$1::jsonb WHERE key='scoring.cutoff_at'`, cutoff) })
	setCutoff := func(at string) { exec(`UPDATE config SET value=to_jsonb($1::text) WHERE key='scoring.cutoff_at'`, at) }
	setCutoff("2099-01-01T00:00:00+08:00")

	exec(`INSERT INTO scoring_rules(id,label,points,category) VALUES('t_first','test first',10,'physical'),('t_complete','test complete',30,'physical') ON CONFLICT DO NOTHING`)
	exec(`INSERT INTO physical_tasks(id,name,description,location_label,difficulty,first_rule_id,complete_rule_id,max_per_user,opens_at,closes_at)
		VALUES('t-open','open','d','l',1,'t_first','t_complete',1,'2020-01-01','2099-01-01'),
		      ('t-later','later','d','l',1,'t_first','t_complete',1,'2098-01-01','2099-01-01') ON CONFLICT DO NOTHING`)
	// Fresh accounts every run, so the test can be repeated on the same database.
	run := time.Now().Format("150405.000000")
	worker, player, player2, other := "t-worker-"+run, "t-player-"+run, "t-player2-"+run, "t-other-"+run
	for id, role := range map[string]string{worker: "worker", player: "attendee", player2: "attendee", other: "attendee"} {
		exec(`INSERT INTO users(id,ticket_number,password_hash,display_name,avatar_id,role,status) VALUES($1,$1,'x',$1,'quantum-scout',$2,'active')`, id, role)
	}

	repo := NewPostgresRepository(db)
	now := time.Now()
	scan := func(worker, player, task string, stage Stage) (AwardResult, error) {
		return repo.AwardScan(ctx, ScanInput{WorkerID: worker, ParticipantID: player, TaskID: task, Stage: stage}, now)
	}

	if r, err := scan(worker, player, "t-open", StageFirst); err != nil || r.Points != 10 || r.AlreadyAwarded {
		t.Fatalf("first stage: %+v %v", r, err)
	}
	if r, err := scan(worker, player, "t-open", StageFirst); err != nil || r.Points != 10 || !r.AlreadyAwarded {
		t.Fatalf("repeat scan must be idempotent: %+v %v", r, err)
	}
	if r, err := scan(worker, player, "t-open", StageComplete); err != nil || r.Points != 30 {
		t.Fatalf("complete stage: %+v %v", r, err)
	}
	var total int
	if err := db.QueryRow(`SELECT COALESCE(SUM(points),0) FROM score_events WHERE user_id=$1 AND status='posted'`, player).Scan(&total); err != nil || total != 40 {
		t.Fatalf("ledger total = %d (%v); want 40", total, err)
	}

	for name, c := range map[string]struct {
		worker, player, task string
		want                 error
	}{
		"attendee cannot score":  {other, player2, "t-open", ErrWorkerForbidden},
		"unknown participant":    {worker, "nobody", "t-open", ErrUnknownParticipant},
		"worker is not a player": {worker, worker, "t-open", ErrUnknownParticipant},
		"unknown task":           {worker, player2, "no-such-task", ErrTaskUnavailable},
		"task not yet open":      {worker, player2, "t-later", ErrTaskClosed},
	} {
		if _, err := scan(c.worker, c.player, c.task, StageFirst); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v; want %v", name, err, c.want)
		}
	}

	setCutoff("2020-01-01T00:00:00+08:00")
	if _, err := scan(worker, player2, "t-open", StageFirst); !errors.Is(err, ErrScoringClosed) {
		t.Errorf("after cutoff: got %v; want ErrScoringClosed", err)
	}
}
