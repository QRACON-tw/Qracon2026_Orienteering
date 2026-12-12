package checkins

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/scoring"
)

func (h *handler) checkin(w http.ResponseWriter, r *http.Request) {
	var body codeRequest
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	user, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared($1)", scoring.SettlementLockKey); err != nil {
		internal(w)
		return
	}
	var eligible bool
	err = tx.QueryRowContext(ctx, "SELECT role IN ('attendee','worker','admin') AND status='active' FROM users WHERE id=$1 FOR UPDATE", user).Scan(&eligible)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !eligible) {
		failure(w, http.StatusForbidden, "participant_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	var now, cutoff time.Time
	err = tx.QueryRowContext(ctx, `SELECT clock_timestamp(), (value #>> '{}')::timestamptz
		FROM config WHERE key='scoring.cutoff_at' FOR SHARE`).Scan(&now, &cutoff)
	if err != nil {
		internal(w)
		return
	}
	id, valid := h.verify("qr", body.Code, now)
	if !valid && body.Receipt != "" {
		id, valid = h.verify("receipt", body.Receipt, now)
	}
	if !valid {
		failure(w, http.StatusGone, "code_expired")
		return
	}
	var s station
	err = tx.QueryRowContext(ctx, "SELECT "+stationFields+" FROM stations WHERE id=$1", id).
		Scan(&s.ID, &s.Name, &s.Place, &s.Starts, &s.Ends, &s.DisplayState)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	result := struct {
		station
		Created time.Time `json:"createdAt"`
		Already bool      `json:"alreadyRecorded"`
	}{station: s}
	err = tx.QueryRowContext(ctx, "SELECT created_at FROM station_checkins WHERE user_id=$1 AND station_id=$2", user, id).Scan(&result.Created)
	if err == nil {
		result.Already = true
		respond(w, http.StatusOK, result)
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		internal(w)
		return
	}
	if s.status(now, cutoff) != "open" {
		failure(w, http.StatusLocked, "checkin_closed")
		return
	}
	result.Created = now
	if _, err := tx.ExecContext(ctx, "INSERT INTO station_checkins(user_id, station_id, created_at) VALUES($1,$2,$3)", user, id, now); err != nil {
		internal(w)
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,created_at,occurred_at)
		VALUES(gen_random_uuid()::text,$1,'station_checkin',5,$2,'station_checkin',$2,'station_checkin:' || jsonb_build_array($1::text,$2::text)::text,$3,$3)`, user, id, now); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, result)
}
