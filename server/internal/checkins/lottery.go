package checkins

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"qracon-orienteering/server/internal/auth"
)

type entrant struct {
	UserID  string  `json:"-"`
	Name    string  `json:"name"`
	Account string  `json:"account"`
	Card    string  `json:"card"`
	Avatar  string  `json:"avatar"`
	QXP     int     `json:"qxp"`
	Level   string  `json:"level"`
	Tickets int     `json:"tickets"`
	Wins    int     `json:"wins"`
	Weight  float64 `json:"weight"`
}

func levelOf(qxp int) (string, int) {
	switch {
	case qxp >= 1200:
		return "SSS", 7
	case qxp >= 600:
		return "SS", 5
	case qxp >= 200:
		return "S", 3
	default:
		return "Q", 1
	}
}

func winFactor(wins int) float64 {
	switch {
	case wins <= 0:
		return 1
	case wins == 1:
		return .75
	case wins == 2:
		return .5
	default:
		return .25
	}
}

// listEntrants returns every active attendee with QXP, level, tickets, wins and current draw weight.
func (h *handler) queryEntrants(r *http.Request, tx *sql.Tx) ([]entrant, error) {
	query := `SELECT u.id, COALESCE(NULLIF(u.nickname,''),u.display_name), u.ticket_number, COALESCE(c.serial,''), COALESCE(u.avatar_id,''),
			(SELECT COALESCE(sum(e.points),0) FROM score_events e WHERE e.user_id=u.id AND e.status='posted'),
			(SELECT count(*) FROM lottery_draws d WHERE d.user_id=u.id AND d.status='won')
		FROM users u LEFT JOIN nfc_cards c ON c.user_id=u.id AND c.status='active'
		WHERE u.role='attendee' AND u.status='active' AND cardinality(u.teams)=0 ORDER BY u.display_name, u.id`
	var rows *sql.Rows
	var err error
	if tx != nil {
		rows, err = tx.QueryContext(r.Context(), query)
	} else {
		rows, err = h.db.QueryContext(r.Context(), query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []entrant{}
	for rows.Next() {
		var e entrant
		if err := rows.Scan(&e.UserID, &e.Name, &e.Account, &e.Card, &e.Avatar, &e.QXP, &e.Wins); err != nil {
			return nil, err
		}
		var bonus int
		e.Level, bonus = levelOf(e.QXP)
		e.Tickets = e.QXP/50 + bonus
		e.Weight = float64(e.Tickets) * winFactor(e.Wins)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (h *handler) listEntrants(w http.ResponseWriter, r *http.Request) {
	list, err := h.queryEntrants(r, nil)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, list)
}

type prizeView struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	Position int        `json:"position"`
	HasImage bool       `json:"hasImage"`
	Draws    []drawView `json:"draws"`
}

type drawView struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Card    string  `json:"card"`
	Status  string  `json:"status"`
	Weight  float64 `json:"weight"`
	Total   float64 `json:"totalWeight"`
	DrawnAt string  `json:"drawnAt"`
}

func (h *handler) listPrizes(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), "SELECT id, name, position, image IS NOT NULL FROM lottery_prizes ORDER BY position, id")
	if err != nil {
		internal(w)
		return
	}
	prizes := []prizeView{}
	for rows.Next() {
		var p prizeView
		if rows.Scan(&p.ID, &p.Name, &p.Position, &p.HasImage) != nil {
			rows.Close()
			internal(w)
			return
		}
		p.Draws = []drawView{}
		prizes = append(prizes, p)
	}
	rows.Close()
	draws, err := h.db.QueryContext(r.Context(), `SELECT d.prize_id, d.id, COALESCE(NULLIF(u.nickname,''),u.display_name), COALESCE(c.serial,''), d.status, d.weight, d.total_weight, to_char(d.drawn_at AT TIME ZONE 'Asia/Taipei','HH24:MI:SS')
		FROM lottery_draws d JOIN users u ON u.id=d.user_id LEFT JOIN nfc_cards c ON c.user_id=u.id AND c.status='active' ORDER BY d.drawn_at`)
	if err != nil {
		internal(w)
		return
	}
	defer draws.Close()
	for draws.Next() {
		var prize int64
		var d drawView
		if draws.Scan(&prize, &d.ID, &d.Name, &d.Card, &d.Status, &d.Weight, &d.Total, &d.DrawnAt) != nil {
			internal(w)
			return
		}
		for i := range prizes {
			if prizes[i].ID == prize {
				prizes[i].Draws = append(prizes[i].Draws, d)
			}
		}
	}
	respond(w, http.StatusOK, prizes)
}

func (h *handler) savePrize(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Position int    `json:"position"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 80 {
		failure(w, http.StatusBadRequest, "invalid_prize")
		return
	}
	var err error
	if in.ID > 0 {
		_, err = h.db.ExecContext(r.Context(), "UPDATE lottery_prizes SET name=$2, position=$3 WHERE id=$1", in.ID, in.Name, in.Position)
	} else {
		err = h.db.QueryRowContext(r.Context(), "INSERT INTO lottery_prizes(name, position) VALUES($1,$2) RETURNING id", in.Name, in.Position).Scan(&in.ID)
	}
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]int64{"id": in.ID})
}

func (h *handler) deletePrize(w http.ResponseWriter, r *http.Request) {
	if _, err := h.db.ExecContext(r.Context(), "DELETE FROM lottery_prizes WHERE id=$1", r.PathValue("id")); err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *handler) uploadPrizeImage(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err != nil {
		failure(w, http.StatusRequestEntityTooLarge, "image_too_large")
		return
	}
	kind := http.DetectContentType(data)
	if kind != "image/png" && kind != "image/jpeg" && kind != "image/webp" && kind != "image/gif" {
		failure(w, http.StatusBadRequest, "invalid_image")
		return
	}
	if _, err := h.db.ExecContext(r.Context(), "UPDATE lottery_prizes SET image=$2, image_type=$3 WHERE id=$1", r.PathValue("id"), data, kind); err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"saved": true})
}

// prizeImage is public: prize photos are shown on the stage screen.
func (h *handler) prizeImage(w http.ResponseWriter, r *http.Request) {
	var data []byte
	var kind string
	err := h.db.QueryRowContext(r.Context(), "SELECT image, image_type FROM lottery_prizes WHERE id=$1 AND image IS NOT NULL", r.PathValue("id")).Scan(&data, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "image_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// drawPrize picks one winner with crypto randomness, weighted by tickets × win factor.
func (h *handler) drawPrize(w http.ResponseWriter, r *http.Request) {
	prize, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		failure(w, http.StatusBadRequest, "invalid_prize")
		return
	}
	ctx := r.Context()
	actor, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	// Serialize draws so two clicks cannot pick from the same weights.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(7311019)"); err != nil {
		internal(w)
		return
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM lottery_prizes WHERE id=$1)", prize).Scan(&exists); err != nil || !exists {
		failure(w, http.StatusNotFound, "prize_unavailable")
		return
	}
	list, err := h.queryEntrants(r, tx)
	if err != nil {
		internal(w)
		return
	}
	// Integer weights in 1/100 ticket units keep the pick exact.
	var total int64
	for _, e := range list {
		total += int64(e.Weight*100 + .5)
	}
	if total == 0 {
		failure(w, http.StatusConflict, "no_entrants")
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(total))
	if err != nil {
		internal(w)
		return
	}
	pick := n.Int64()
	var winner entrant
	for _, e := range list {
		pick -= int64(e.Weight*100 + .5)
		if pick < 0 {
			winner = e
			break
		}
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO lottery_draws(prize_id,user_id,weight,total_weight,entrants,actor_id) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,
		prize, winner.UserID, winner.Weight, float64(total)/100, len(list), actor).Scan(&id); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	names := make([]string, 0, 40)
	for i, e := range list {
		if i >= 40 {
			break
		}
		names = append(names, e.Name)
	}
	respond(w, http.StatusOK, map[string]any{"drawId": id, "winner": winner, "totalWeight": float64(total) / 100, "entrants": len(list), "names": names})
}

func (h *handler) forfeitDraw(w http.ResponseWriter, r *http.Request) {
	res, err := h.db.ExecContext(r.Context(), "UPDATE lottery_draws SET status='forfeit' WHERE id=$1 AND status='won'", r.PathValue("id"))
	if err != nil {
		internal(w)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		failure(w, http.StatusNotFound, "draw_unavailable")
		return
	}
	respond(w, http.StatusOK, map[string]string{"status": "forfeit"})
}

// resetDraws starts a fresh round when the stage lottery page is opened: every earlier draw is copied to
// lottery_draws_archive and removed, so the page behaves as if nothing had been drawn.
func (h *handler) resetDraws(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(7311019)"); err != nil {
		internal(w)
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO lottery_draws_archive SELECT d.*, clock_timestamp() FROM lottery_draws d`); err != nil {
		internal(w)
		return
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM lottery_draws`)
	if err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	n, _ := res.RowsAffected()
	respond(w, http.StatusOK, map[string]int64{"cleared": n})
}
