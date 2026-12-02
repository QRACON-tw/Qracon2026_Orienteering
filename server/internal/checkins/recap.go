package checkins

import (
	"context"
	"net/http"

	"qracon-orienteering/server/internal/auth"
)

// After the event (admin switch 會後成果回顧 = post_event_feature.enabled), tapping a card opens the holder's full
// conference record: nickname only, never real name / e-mail / ticket data.
func (h *handler) postEventEnabled(ctx context.Context) (bool, error) {
	var on bool
	err := h.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT enabled FROM post_event_feature WHERE singleton_id=1), false)`).Scan(&on)
	return on, err
}

func (h *handler) postEventStatus(w http.ResponseWriter, r *http.Request) {
	on, err := h.postEventEnabled(r.Context())
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"enabled": on})
}

type recapSession struct {
	Name       string `json:"name"`
	Quiz       *int   `json:"quizCorrect,omitempty"`
	Reflection bool   `json:"reflection"`
	Notes      bool   `json:"notes"`
}

func (h *handler) myRecap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	on, err := h.postEventEnabled(ctx)
	if err != nil {
		internal(w)
		return
	}
	if !on {
		failure(w, http.StatusForbidden, "post_event_feature_closed")
		return
	}
	user, _ := auth.SessionIdentity(r)
	var out struct {
		Nickname    string         `json:"nickname"`
		Avatar      string         `json:"avatar"`
		QXP         int            `json:"qxp"`
		Level       string         `json:"level"`
		Tickets     int            `json:"tickets"`
		Crew        bool           `json:"crew"`
		Sessions    []recapSession `json:"sessions"`
		Games       []string       `json:"games"`
		Posters     []string       `json:"posters"`
		Reflections int            `json:"reflections"`
		ReflChars   int            `json:"reflectionChars"`
		Wins        []string       `json:"wins"`
		Signups     []string       `json:"signups"`
	}
	err = h.db.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(u.nickname,''),'冒險者'), COALESCE(u.avatar_id,''), cardinality(u.teams) > 0,
			(SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=u.id AND e.status='posted'),
			(SELECT count(*) FROM reflections f WHERE f.user_id=u.id), (SELECT COALESCE(sum(char_count),0) FROM reflections f WHERE f.user_id=u.id)
		FROM users u WHERE u.id=$1`, user).Scan(&out.Nickname, &out.Avatar, &out.Crew, &out.QXP, &out.Reflections, &out.ReflChars)
	if err != nil {
		internal(w)
		return
	}
	var bonus int
	out.Level, bonus = levelOf(out.QXP)
	out.Tickets = out.QXP/150 + bonus
	list := func(q string) []string {
		res := []string{}
		rows, err := h.db.QueryContext(ctx, q, user)
		if err != nil {
			return res
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if rows.Scan(&s) == nil {
				res = append(res, s)
			}
		}
		return res
	}
	out.Sessions = []recapSession{}
	rows, err := h.db.QueryContext(ctx, `SELECT s.name, qa.correct_count,
			EXISTS(SELECT 1 FROM reflections f WHERE f.user_id=$1 AND f.station_id=s.id),
			EXISTS(SELECT 1 FROM note_edit_minutes n WHERE n.user_id=$1 AND n.station_id=s.id)
		FROM station_checkins sc JOIN stations s ON s.id=sc.station_id
		LEFT JOIN quiz_attempts qa ON qa.user_id=sc.user_id AND qa.station_id=sc.station_id
		WHERE sc.user_id=$1 ORDER BY s.starts_at`, user)
	if err != nil {
		internal(w)
		return
	}
	for rows.Next() {
		var s recapSession
		var quiz *int
		if rows.Scan(&s.Name, &quiz, &s.Reflection, &s.Notes) == nil {
			s.Quiz = quiz
			out.Sessions = append(out.Sessions, s)
		}
	}
	rows.Close()
	out.Games = []string{}
	for _, g := range list(`SELECT DISTINCT target FROM participation_logs WHERE user_id=$1 AND target LIKE 'game-%' ORDER BY 1`) {
		if name, ok := gameNames[g]; ok {
			out.Games = append(out.Games, name)
		}
	}
	out.Posters = list(`SELECT poster_id FROM poster_scans WHERE user_id=$1 ORDER BY poster_id`)
	out.Wins = list(`SELECT p.name FROM lottery_draws d JOIN lottery_prizes p ON p.id=d.prize_id WHERE d.user_id=$1 AND d.status='won' ORDER BY d.drawn_at`)
	out.Signups = list(`SELECT e.title FROM signups s JOIN signup_events e ON e.id=s.event_id WHERE s.user_id=$1 ORDER BY e.position`)
	respond(w, http.StatusOK, out)
}
