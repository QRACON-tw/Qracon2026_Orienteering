package checkins

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"time"

	"qracon-orienteering/server/internal/auth"
)

const (
	noteUpdateMaxBytes = 48 << 10 // one Yjs update
	noteRoomMaxBytes   = 8 << 20  // whole history per station
	notePageLimit      = 500
)

type noteUpdate struct {
	Seq     int64  `json:"seq"`
	Payload string `json:"payload"`
}

type noteView struct {
	StationID string       `json:"stationId"`
	Name      string       `json:"name"`
	CanEdit   bool         `json:"canEdit"`
	Reason    string       `json:"reason,omitempty"`
	Updates   []noteUpdate `json:"updates"`
	More      bool         `json:"more"`
	Editors   int          `json:"activeEditors"`
}

// getNotes returns updates after ?after=<seq>. Logged-in users may read;
// anonymous readers only when the admin switch notes.public is on.
func (h *handler) getNotes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	after, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if r.URL.Query().Get("after") == "" {
		after, err = 0, nil
	}
	if err != nil || after < 0 {
		failure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	principal, signedIn := auth.PrincipalFromRequest(r)
	var public, checked bool
	var now, cutoff time.Time
	v := noteView{StationID: id, Updates: []noteUpdate{}}
	err = h.db.QueryRowContext(ctx, `SELECT s.name, clock_timestamp(), (c.value #>> '{}')::timestamptz,
			COALESCE((SELECT value = 'true'::jsonb FROM config WHERE key='notes.public'), false),
			EXISTS(SELECT 1 FROM station_checkins k WHERE k.user_id=$1 AND k.station_id=s.id),
			(SELECT count(DISTINCT user_id) FROM note_updates u WHERE u.station_id=s.id AND u.created_at > clock_timestamp() - interval '2 minutes')
		FROM stations s CROSS JOIN config c WHERE s.id=$2 AND c.key='scoring.cutoff_at'`, principal.ID, id).
		Scan(&v.Name, &now, &cutoff, &public, &checked, &v.Editors)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if !signedIn && !public {
		failure(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	v.CanEdit = signedIn && isParticipantRole(principal.Role) && checked
	switch {
	case !signedIn:
		v.Reason = "login_required"
	case !isParticipantRole(principal.Role):
		v.Reason = "attendee_only"
	case !checked:
		v.Reason = "checkin_required"
	}
	rows, err := h.db.QueryContext(ctx, `SELECT seq, payload FROM note_updates
		WHERE station_id=$1 AND seq>$2 ORDER BY seq LIMIT $3`, id, after, notePageLimit+1)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u noteUpdate
		var raw []byte
		if rows.Scan(&u.Seq, &raw) != nil {
			internal(w)
			return
		}
		u.Payload = base64.StdEncoding.EncodeToString(raw)
		v.Updates = append(v.Updates, u)
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	if len(v.Updates) > notePageLimit {
		v.Updates, v.More = v.Updates[:notePageLimit], true
	}
	respond(w, http.StatusOK, v)
}

// postNote stores one Yjs update from a checked-in attendee and credits each
// distinct editing minute: 5 QXP within the scheduled session, 3 afterwards.
func (h *handler) postNote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Payload string `json:"payload"`
	}
	if !decodeLimit(w, r, &in, noteUpdateMaxBytes*2) {
		return
	}
	payload, err := base64.StdEncoding.DecodeString(in.Payload)
	if err != nil || len(payload) == 0 || len(payload) > noteUpdateMaxBytes {
		failure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	tx, user, now, cutoff, ok := h.beginAttendeeTx(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	var starts, ends time.Time
	var checked bool
	var used int64
	err = tx.QueryRowContext(ctx, `SELECT starts_at, ends_at,
			EXISTS(SELECT 1 FROM station_checkins WHERE user_id=$1 AND station_id=$2),
			COALESCE((SELECT sum(octet_length(payload)) FROM note_updates WHERE station_id=$2), 0)
		FROM stations WHERE id=$2 FOR UPDATE`, user, id).Scan(&starts, &ends, &checked, &used)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if !checked {
		failure(w, http.StatusForbidden, "checkin_required")
		return
	}
	if used+int64(len(payload)) > noteRoomMaxBytes {
		failure(w, http.StatusRequestEntityTooLarge, "note_full")
		return
	}
	var seq int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO note_updates(station_id,user_id,payload,created_at) VALUES($1,$2,$3,$4) RETURNING seq`,
		id, user, payload, now).Scan(&seq); err != nil {
		internal(w)
		return
	}
	if now.Before(cutoff) {
		minute := now.Truncate(time.Minute)
		res, err := tx.ExecContext(ctx, `INSERT INTO note_edit_minutes(user_id,station_id,minute) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, user, id, minute)
		if err != nil {
			internal(w)
			return
		}
		if n, _ := res.RowsAffected(); n == 1 {
			points := 3
			if !now.Before(starts) && now.Before(ends) {
				points = 5
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,created_at,occurred_at)
				VALUES(gen_random_uuid()::text,$1,'note_contribution',$2,$3,'note_minute',$3,
					'note_contribution:'||jsonb_build_array($1::text,$3::text,$4::timestamptz)::text,$5,$5)`,
				user, points, id, minute, now); err != nil {
				internal(w)
				return
			}
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]int64{"seq": seq})
}

// setNotesPublic flips the admin switch that lets anonymous visitors read notes.
func (h *handler) setNotesPublic(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Public bool `json:"public"`
	}
	if !decode(w, r, &in) {
		return
	}
	actor, _ := auth.SessionIdentity(r)
	value := "false"
	if in.Public {
		value = "true"
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO config(key,value,updated_at) VALUES('notes.public',$1::jsonb,CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=EXCLUDED.updated_at`, value); err != nil {
		internal(w)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
		VALUES(gen_random_uuid()::text,$1,'notes_public','notes.public',NULL,$2::jsonb)`, actor, value); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, in)
}

func (h *handler) getNotesPublic(w http.ResponseWriter, r *http.Request) {
	var public bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT COALESCE((SELECT value = 'true'::jsonb FROM config WHERE key='notes.public'), false)`).Scan(&public); err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"public": public})
}

// isParticipantRole: staff take part like attendees (2026-12-13).
func isParticipantRole(role string) bool {
	return role == "attendee" || role == "worker" || role == "admin"
}
