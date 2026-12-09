package checkins

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/scoring"
)

// Online games: played inside the adventure site, reported by the game page itself. Same point ladder as
// staff registration (gameRules). Open from config games.online_open_at until the scoring cutoff.
// 量子邏輯閘 moved to its own service (/api/qgate/*, 2026-12-10); no game uses this path now.
var onlineGames = map[string]bool{}

// A completion reported again within this window is ignored, so a page cannot farm the ladder in a loop.
const onlineGameCooldown = 20 * time.Second

func (h *handler) onlineGameStatus(w http.ResponseWriter, r *http.Request) {
	game := r.PathValue("game")
	if !onlineGames[game] {
		failure(w, http.StatusNotFound, "game_unavailable")
		return
	}
	user, _ := auth.SessionIdentity(r)
	var openAt, now time.Time
	if err := h.db.QueryRowContext(r.Context(), `SELECT (value #>> '{}')::timestamptz, clock_timestamp() FROM config WHERE key='games.online_open_at'`).Scan(&openAt, &now); err != nil {
		internal(w)
		return
	}
	counts := map[string]int{}
	rows, err := h.db.QueryContext(r.Context(), `SELECT action, count(*) FROM participation_logs WHERE user_id=$1 AND target=$2 GROUP BY action`, user, game)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		var n int
		if rows.Scan(&a, &n) == nil {
			counts[a] = n
		}
	}
	respond(w, http.StatusOK, map[string]any{"openAt": openAt, "open": !now.Before(openAt), "counts": counts})
}

func (h *handler) onlineGameReport(w http.ResponseWriter, r *http.Request) {
	game := r.PathValue("game")
	actions, ok := gameRules[game]
	if !onlineGames[game] || !ok {
		failure(w, http.StatusNotFound, "game_unavailable")
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	if !decodeLimit(w, r, &in, 256) {
		return
	}
	rule, ok := actions[in.Action]
	if !ok {
		failure(w, http.StatusBadRequest, "invalid_action")
		return
	}
	user, _ := auth.SessionIdentity(r)
	ctx := r.Context()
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
	var active bool
	err = tx.QueryRowContext(ctx, "SELECT status='active' FROM users WHERE id=$1 FOR UPDATE", user).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	var now, openAt, cutoff time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp(),
			(SELECT (value #>> '{}')::timestamptz FROM config WHERE key='games.online_open_at'),
			(SELECT (value #>> '{}')::timestamptz FROM config WHERE key='scoring.cutoff_at')`).Scan(&now, &openAt, &cutoff); err != nil {
		internal(w)
		return
	}
	if now.Before(openAt) {
		failure(w, http.StatusForbidden, "game_not_open")
		return
	}
	var count int
	var last sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT count(*), max(created_at) FROM participation_logs WHERE user_id=$1 AND target=$2 AND action=$3`, user, game, in.Action).Scan(&count, &last); err != nil {
		internal(w)
		return
	}
	if rule.max > 0 && count >= rule.max {
		failure(w, http.StatusConflict, "limit_reached")
		return
	}
	if last.Valid && now.Sub(last.Time) < onlineGameCooldown {
		failure(w, http.StatusTooManyRequests, "too_soon")
		return
	}
	points := rule.points(count)
	if !now.Before(cutoff) {
		points = 0
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO participation_logs(id,user_id,target,action,points,actor_id,created_at)
		VALUES(gen_random_uuid()::text,$1,$2,$3,$4,'online',$5) RETURNING id`, user, game, in.Action, points, now).Scan(&id); err != nil {
		internal(w)
		return
	}
	if points > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,created_at,occurred_at)
			VALUES(gen_random_uuid()::text,$1,$2,$3,$4,'participation',$5,'participation:'||$5,$6,$6)`, user, rule.rule, points, game, id, now); err != nil {
			internal(w)
			return
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]any{"points": points, "count": count + 1, "max": rule.max})
}
