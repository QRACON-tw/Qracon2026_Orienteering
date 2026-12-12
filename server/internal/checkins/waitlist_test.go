package checkins

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"qracon-orienteering/server/migrations"
)

// Needs a throwaway PostgreSQL: WAITLIST_TEST_DATABASE_URL=postgres://... go test ./internal/checkins -run Waitlist
func TestWaitlistFlow(t *testing.T) {
	url := os.Getenv("WAITLIST_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("WAITLIST_TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	h := &handler{db: db}
	for _, id := range []string{"a", "b", "c", "d"} {
		if _, err := db.Exec(`INSERT INTO users(id,ticket_number,password_hash,display_name,avatar_id,role,status) VALUES($1,$1,'x',$1,'quantum-scout','attendee','active') ON CONFLICT DO NOTHING`, id); err != nil {
			t.Fatal(err)
		}
	}
	db.Exec(`DELETE FROM signups WHERE event_id='nvidia-workshop'`)
	db.Exec(`DELETE FROM notifications`)
	db.Exec(`UPDATE signup_events SET capacity=2, waitlist_capacity=1, opens_at='2020-01-01', closes_at=NULL WHERE id='nvidia-workshop'`)
	status := func(u string) string {
		var s string
		if err := db.QueryRow(`SELECT status FROM signups WHERE event_id='nvidia-workshop' AND user_id=$1`, u).Scan(&s); err != nil {
			return "none"
		}
		return s
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(h.signUp(ctx, "a", "nvidia-workshop", "site", false, false))
	must(h.signUp(ctx, "b", "nvidia-workshop", "site", false, false))
	must(h.signUp(ctx, "c", "nvidia-workshop", "site", false, false)) // full -> waitlist
	if status("a") != "confirmed" || status("b") != "confirmed" || status("c") != "waitlist" {
		t.Fatalf("after fill: %s %s %s", status("a"), status("b"), status("c"))
	}
	if err := h.signUp(ctx, "d", "nvidia-workshop", "site", false, false); err == nil || err.Error() != "event_full" {
		t.Fatalf("waitlist full should reject, got %v", err)
	}
	// Staff marks "a" as no-show: seat freed, "c" promoted.
	tx, _ := db.BeginTx(ctx, nil)
	if _, err := tx.Exec(`UPDATE signups SET status='no_show' WHERE event_id='nvidia-workshop' AND user_id='a'`); err != nil {
		t.Fatal(err)
	}
	promoted, err := promoteWaitlist(ctx, tx, "nvidia-workshop", "x")
	must(err)
	must(tx.Commit())
	if len(promoted) != 1 || promoted[0].user != "c" || status("c") != "confirmed" || status("a") != "no_show" {
		t.Fatalf("no-show promotion: %v %s %s", promoted, status("c"), status("a"))
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM notifications WHERE user_id='c' AND kind='promoted'`).Scan(&n)
	if n != 1 {
		t.Fatalf("promotion notification missing: %d", n)
	}
	// d can now wait; b cancels -> d promoted.
	must(h.signUp(ctx, "d", "nvidia-workshop", "site", false, false))
	if status("d") != "waitlist" {
		t.Fatalf("d: %s", status("d"))
	}
	must(h.signUp(ctx, "b", "nvidia-workshop", "site", true, false))
	if status("d") != "confirmed" {
		t.Fatalf("cancel should promote d, got %s", status("d"))
	}
}
