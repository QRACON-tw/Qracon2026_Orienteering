package settlement

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"qracon-orienteering/server/internal/dbtest"
)

// The settlement snapshot must give the same level and ticket count as the lottery and the profile page
// (2026-12-02 rule, docs/15-scoring-rules-20261212.md).
// Needs a throwaway PostgreSQL: SETTLEMENT_TEST_DATABASE_URL=postgres://... go test ./internal/settlement -run Snapshot
func TestSnapshotUsesQXPRule(t *testing.T) {
	db := dbtest.Open(t, "SETTLEMENT_TEST_DATABASE_URL")
	ctx := context.Background()
	must := func(_ sql.Result, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var cutoff string
	if err := db.QueryRow(`SELECT value::text FROM config WHERE key='scoring.cutoff_at'`).Scan(&cutoff); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`UPDATE config SET value=$1::jsonb WHERE key='scoring.cutoff_at'`, cutoff) })
	must(db.Exec(`UPDATE config SET value=to_jsonb('2026-12-13T17:00:00+08:00'::text) WHERE key='scoring.cutoff_at'`))
	must(db.Exec(`INSERT INTO users(id,ticket_number,password_hash,display_name,avatar_id,role,status)
		VALUES('snap-admin','snap-admin','x','admin','quantum-scout','admin','active') ON CONFLICT DO NOTHING`))
	var rule string
	if err := db.QueryRow(`SELECT id FROM scoring_rules ORDER BY id LIMIT 1`).Scan(&rule); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		qxp     int
		level   string
		tickets int64
		token   string // badge token, Crockford base32
	}{
		"snap-q":   {120, "Q", 3, "SNAPTEST01"},
		"snap-s":   {200, "S", 7, "SNAPTEST02"},
		"snap-ss":  {650, "SS", 18, "SNAPTEST03"},
		"snap-sss": {1234, "SSS", 31, "SNAPTEST04"},
	}
	for id, c := range cases {
		must(db.Exec(`INSERT INTO users(id,ticket_number,password_hash,display_name,avatar_id,role,status)
			VALUES($1,$1,'x',$1,'quantum-scout','attendee','active') ON CONFLICT DO NOTHING`, id))
		must(db.Exec(`INSERT INTO badges(user_id,token) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, c.token))
		must(db.Exec(`INSERT INTO score_events(id,user_id,rule_id,points,dedupe_key,occurred_at)
			VALUES($1,$2,$3,$4,$1,'2026-12-13T10:00:00+08:00') ON CONFLICT DO NOTHING`, "ev-"+id, id, rule, c.qxp))
	}
	// A snapshot needs a badge row for every active attendee, including ones other tests created.
	must(db.Exec(`INSERT INTO badges(user_id,token)
		SELECT u.id, upper(substr(md5(u.id), 1, 10)) FROM users u
		WHERE u.role='attendee' AND u.status='active' AND NOT EXISTS (SELECT 1 FROM badges b WHERE b.user_id=u.id)`))
	repo := NewPostgresRepository(db)
	snap, err := repo.CreateSnapshot(ctx, "snap-admin", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for id, c := range cases {
		var level string
		var tickets int64
		if err := db.QueryRow(`SELECT level, lottery_ticket_count FROM settlement_snapshot_users WHERE snapshot_id=$1 AND user_id=$2`,
			snap.ID, id).Scan(&level, &tickets); err != nil {
			t.Fatal(fmt.Errorf("%s: %w", id, err))
		}
		if level != c.level || tickets != c.tickets {
			t.Errorf("%s (QXP %d): got %s/%d; want %s/%d", id, c.qxp, level, tickets, c.level, c.tickets)
		}
	}
}
