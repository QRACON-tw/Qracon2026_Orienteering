package checkins

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"qracon-orienteering/server/internal/auth"
)

const posterPoints = 10

// scanPoster records an attendee tapping a poster tag. First scan of a poster earns 10 QXP (before cutoff).
func (h *handler) scanPoster(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tag string `json:"tag"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	match := cardURL.FindStringSubmatch(strings.TrimSpace(in.Tag))
	if match == nil {
		failure(w, http.StatusBadRequest, "invalid_tag")
		return
	}
	var fragment int
	if err := h.db.QueryRowContext(r.Context(), "SELECT fragment_id FROM fragment_tags WHERE serial=$1 AND status='active'", match[1]).Scan(&fragment); err == nil {
		h.scanFragment(w, r, fragment)
		return
	}
	var poster string
	err := h.db.QueryRowContext(r.Context(), "SELECT poster_id FROM poster_tags WHERE serial=$1 AND status='active'", match[1]).Scan(&poster)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "poster_unknown")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	tx, user, now, cutoff, ok := h.beginScoringTx(w, r, "attendee", "worker", "admin")
	if !ok {
		return
	}
	defer tx.Rollback()
	ctx := r.Context()
	res, err := tx.ExecContext(ctx, "INSERT INTO poster_scans(user_id,poster_id,scanned_at) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", user, poster, now)
	if err != nil {
		internal(w)
		return
	}
	first, _ := res.RowsAffected()
	points := 0
	if first == 1 && now.Before(cutoff) {
		points = posterPoints
		if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,ref_type,ref_id,dedupe_key,created_at,occurred_at)
			VALUES(gen_random_uuid()::text,$1,'poster_scan',$2,'poster',$3,'poster:'||$1||':'||$3,$4,$4)`, user, points, poster, now); err != nil {
			internal(w)
			return
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]any{"posterId": poster, "first": first == 1, "points": points})
}

func (h *handler) myPosters(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	rows, err := h.db.QueryContext(r.Context(), "SELECT poster_id FROM poster_scans WHERE user_id=$1 ORDER BY poster_id", user)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) != nil {
			internal(w)
			return
		}
		ids = append(ids, id)
	}
	respond(w, http.StatusOK, ids)
}

// posterTags lists tags; POST creates one new tag for each of the 15 posters (spares or replacements).
func (h *handler) posterTags(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method == http.MethodPost {
		for i := 1; i <= 15; i++ {
			for {
				buf := make([]byte, 10)
				if _, err := rand.Read(buf); err != nil {
					internal(w)
					return
				}
				var s strings.Builder
				for _, b := range buf {
					s.WriteByte(crockford[int(b)%len(crockford)])
				}
				res, err := h.db.ExecContext(ctx, "INSERT INTO poster_tags(serial,poster_id) VALUES($1,$2) ON CONFLICT DO NOTHING", s.String(), fmt.Sprintf("%02d", i))
				if err != nil {
					internal(w)
					return
				}
				if n, _ := res.RowsAffected(); n == 1 {
					break
				}
			}
		}
	}
	rows, err := h.db.QueryContext(ctx, "SELECT poster_id, serial FROM poster_tags WHERE status='active' ORDER BY poster_id, created_at")
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type tag struct {
		PosterID string `json:"posterId"`
		Serial   string `json:"serial"`
	}
	out := []tag{}
	for rows.Next() {
		var t tag
		if rows.Scan(&t.PosterID, &t.Serial) != nil {
			internal(w)
			return
		}
		out = append(out, t)
	}
	respond(w, http.StatusOK, out)
}
