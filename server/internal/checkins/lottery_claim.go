package checkins

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
)

type winnerCard struct {
	DrawID     int64      `json:"drawId"`
	Prize      string     `json:"prize"`
	Status     string     `json:"status"`
	ClaimedAt  *time.Time `json:"claimedAt,omitempty"`
	Name       string     `json:"name"`
	Avatar     string     `json:"avatar"`
	TicketType string     `json:"ticketType"`
	QXP        int        `json:"qxp"`
	Level      string     `json:"level"`
	Tickets    int        `json:"tickets"`
	Sessions   []string   `json:"sessions"`
	Games      []string   `json:"games"`
	Posters    int        `json:"posters"`
	Quizzes    int        `json:"quizzes"`
}

var gameNames = map[string]string{"game-tic-tac-toe": "量子圈圈叉叉", "game-logic-gates": "量子邏輯閘", "game-playground": "Quantum Cat's Playground"}

// drawCard returns the winner's personal card for one draw (stage screen polls it for the claim status).
func (h *handler) drawCard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var c winnerCard
	var user string
	var claimed sql.NullTime
	err := h.db.QueryRowContext(ctx, `SELECT d.id, p.name, d.status, d.claimed_at, d.user_id, COALESCE(NULLIF(u.nickname,''),u.display_name), COALESCE(u.avatar_id,''), COALESCE(k.ticket_type,''),
			(SELECT COALESCE(sum(e.points),0) FROM score_events e WHERE e.user_id=u.id AND e.status='posted'),
			(SELECT count(*) FROM poster_scans ps WHERE ps.user_id=u.id),
			(SELECT count(*) FROM quiz_attempts q WHERE q.user_id=u.id)
		FROM lottery_draws d JOIN lottery_prizes p ON p.id=d.prize_id JOIN users u ON u.id=d.user_id
		LEFT JOIN kktix_tickets k ON k.user_id=u.id WHERE d.id=$1`, r.PathValue("id")).
		Scan(&c.DrawID, &c.Prize, &c.Status, &claimed, &user, &c.Name, &c.Avatar, &c.TicketType, &c.QXP, &c.Posters, &c.Quizzes)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "draw_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if claimed.Valid {
		c.ClaimedAt = &claimed.Time
	}
	var bonus int
	c.Level, bonus = levelOf(c.QXP)
	c.Tickets = c.QXP/150 + bonus
	c.Sessions, c.Games = []string{}, []string{}
	rows, err := h.db.QueryContext(ctx, `SELECT s.name FROM station_checkins sc JOIN stations s ON s.id=sc.station_id WHERE sc.user_id=$1 ORDER BY s.starts_at`, user)
	if err != nil {
		internal(w)
		return
	}
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			c.Sessions = append(c.Sessions, name)
		}
	}
	rows.Close()
	rows, err = h.db.QueryContext(ctx, `SELECT DISTINCT target FROM participation_logs WHERE user_id=$1 AND target LIKE 'game-%' ORDER BY 1`, user)
	if err != nil {
		internal(w)
		return
	}
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			if name, ok := gameNames[t]; ok {
				c.Games = append(c.Games, name)
			}
		}
	}
	rows.Close()
	respond(w, http.StatusOK, c)
}

// claimPrize: staff tap a lanyard; the newest unclaimed winning draw of that card's owner is confirmed.
func (h *handler) claimPrize(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Scan string `json:"scan"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	user, ok, err := h.participantFromScan(r, strings.TrimSpace(in.Scan))
	if err != nil {
		internal(w)
		return
	}
	if !ok {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	actor, _ := auth.SessionIdentity(r)
	var prize, name string
	err = h.db.QueryRowContext(r.Context(), `UPDATE lottery_draws d SET claimed_at=clock_timestamp(), claimed_by=$2
		FROM lottery_prizes p, users u WHERE p.id=d.prize_id AND u.id=d.user_id AND d.status='won' AND d.claimed_at IS NULL AND d.id=(
			SELECT id FROM lottery_draws WHERE user_id=$1 AND status='won' AND claimed_at IS NULL ORDER BY drawn_at DESC LIMIT 1)
		RETURNING p.name, u.display_name`, user, actor).Scan(&prize, &name)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusConflict, "not_winner")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]string{"prize": prize, "name": name})
}

// myWins lets an attendee's phone show "you won" (newest first, with claim status).
func (h *handler) myWins(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	rows, err := h.db.QueryContext(r.Context(), `SELECT d.id, p.id, p.name, p.image IS NOT NULL, d.claimed_at IS NOT NULL
		FROM lottery_draws d JOIN lottery_prizes p ON p.id=d.prize_id WHERE d.user_id=$1 AND d.status='won' ORDER BY d.drawn_at DESC`, user)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type win struct {
		DrawID   int64  `json:"drawId"`
		PrizeID  int64  `json:"prizeId"`
		Prize    string `json:"prize"`
		HasImage bool   `json:"hasImage"`
		Claimed  bool   `json:"claimed"`
	}
	out := []win{}
	for rows.Next() {
		var x win
		if rows.Scan(&x.DrawID, &x.PrizeID, &x.Prize, &x.HasImage, &x.Claimed) != nil {
			internal(w)
			return
		}
		out = append(out, x)
	}
	respond(w, http.StatusOK, out)
}
