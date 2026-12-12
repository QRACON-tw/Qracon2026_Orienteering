package checkins

import (
	"net/http"
	"strconv"
)

const fragmentPoints = 5

// scanFragment records a venue fragment scan: first scan earns 5 QXP (before cutoff); the 11th fragment awards the
// 會場尋寶者 badge and the 13th the 碎片全收集 achievement.
func (h *handler) scanFragment(w http.ResponseWriter, r *http.Request, fragment int) {
	tx, user, now, cutoff, ok := h.beginScoringTx(w, r, "attendee", "worker", "admin")
	if !ok {
		return
	}
	defer tx.Rollback()
	ctx := r.Context()
	res, err := tx.ExecContext(ctx, `INSERT INTO user_nfc_fragment_acquisitions(user_id,fragment_id,acquisition_method,acquired_at)
		VALUES($1,$2,'nfc',$3) ON CONFLICT DO NOTHING`, user, fragment, now)
	if err != nil {
		internal(w)
		return
	}
	n, _ := res.RowsAffected()
	first := n == 1
	points := 0
	if first && now.Before(cutoff) {
		points = fragmentPoints
		if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,ref_type,ref_id,dedupe_key,created_at,occurred_at)
			VALUES(gen_random_uuid()::text,$1,'fragment_scan',$2,'fragment',$3,'fragment:'||$1||':'||$3,$4,$4)`, user, points, strconv.Itoa(fragment), now); err != nil {
			internal(w)
			return
		}
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM user_nfc_fragment_acquisitions WHERE user_id=$1`, user).Scan(&count); err != nil {
		internal(w)
		return
	}
	awards := []string{}
	for _, reward := range []struct {
		id, method string
		need       int
	}{{"nfc-collector", "nfc_fragments_11_of_13", 11}, {"nfc-full-set", "nfc_fragments_13_of_13", 13}} {
		if count < reward.need {
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO user_nfc_collection_rewards(user_id,reward_id,acquisition_method,acquired_at)
			VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, user, reward.id, reward.method, now)
		if err != nil {
			internal(w)
			return
		}
		if created, _ := res.RowsAffected(); created == 1 {
			awards = append(awards, reward.id)
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]any{"fragmentId": fragment, "first": first, "points": points, "count": count, "awards": awards})
}

// fragmentCheck tells the app whether a scanned serial is a venue fragment (public; serials are unguessable).
func (h *handler) fragmentCheck(w http.ResponseWriter, r *http.Request) {
	serial := r.URL.Query().Get("serial")
	var id int
	err := h.db.QueryRowContext(r.Context(), "SELECT fragment_id FROM fragment_tags WHERE serial=$1 AND status='active'", serial).Scan(&id)
	respond(w, http.StatusOK, map[string]bool{"fragment": err == nil})
}
