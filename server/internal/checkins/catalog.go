package checkins

import (
	"net/http"
	"time"

	"qracon-orienteering/server/internal/auth"
)

type catalogAcquisition struct {
	Method string    `json:"method"`
	At     time.Time `json:"at"`
}

func (h *handler) myCatalog(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	rows, err := h.db.QueryContext(r.Context(), `
		WITH attempts AS (
			SELECT station_id, submitted_at,
				row_number() OVER (ORDER BY submitted_at, station_id) AS completed_count
			FROM quiz_attempts WHERE user_id = $1
		)
		SELECT thresholds.badge_id, thresholds.method, attempts.submitted_at
		FROM (VALUES
			(1, 'quantum-quiz', '完成 1 場問答遊戲'),
			(3, 'quiz-trail', '完成 3 場不同講座的問答遊戲'),
			(5, 'knowledge-book', '完成 5 場不同講座的問答遊戲')
		) AS thresholds(required_count, badge_id, method)
		JOIN attempts ON attempts.completed_count = thresholds.required_count
		UNION ALL
		SELECT 'steady-steps', '同一場講座完成問答遊戲與個人心得',
			MIN(GREATEST(attempts.submitted_at, reflections.created_at))
		FROM attempts
		JOIN reflections ON reflections.user_id = $1 AND reflections.station_id = attempts.station_id
		HAVING COUNT(*) > 0`, user)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()

	records := make(map[string]catalogAcquisition)
	for rows.Next() {
		var id string
		var record catalogAcquisition
		if err := rows.Scan(&id, &record.Method, &record.At); err != nil {
			internal(w)
			return
		}
		records[id] = record
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respond(w, http.StatusOK, records)
}
