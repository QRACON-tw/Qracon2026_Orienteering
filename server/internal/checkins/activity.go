package checkins

import (
	"net/http"

	"qracon-orienteering/server/internal/auth"
)

// myActivity reports which per-station actions the caller has done, so the activity list can tick them off.
func (h *handler) myActivity(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	out := map[string][]string{"checkins": {}, "quizzes": {}, "reflections": {}, "notes": {}, "participation": {}}
	queries := map[string]string{
		"checkins":    "SELECT station_id FROM station_checkins WHERE user_id=$1",
		"quizzes":     "SELECT station_id FROM quiz_attempts WHERE user_id=$1",
		"reflections": "SELECT station_id FROM reflections WHERE user_id=$1",
		"notes":       "SELECT DISTINCT station_id FROM note_edit_minutes WHERE user_id=$1",
		// "target:action" pairs registered by staff, e.g. game-tic-tac-toe:first or <station>:question.
		"participation": "SELECT DISTINCT target || ':' || action FROM participation_logs WHERE user_id=$1",
	}
	for key, query := range queries {
		rows, err := h.db.QueryContext(r.Context(), query, user)
		if err != nil {
			internal(w)
			return
		}
		for rows.Next() {
			var id string
			if rows.Scan(&id) != nil {
				rows.Close()
				internal(w)
				return
			}
			out[key] = append(out[key], id)
		}
		failed := rows.Err() != nil
		rows.Close()
		if failed {
			internal(w)
			return
		}
	}
	respond(w, http.StatusOK, out)
}
