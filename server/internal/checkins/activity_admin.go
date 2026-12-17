package checkins

import (
	"net/http"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
)

// 活動紀錄 (admin): every attendee activity in one feed. A doubtful record can be deleted; deleting also
// removes the QXP that record earned. (Score corrections without deleting go through 參加者總表.)
type activityRow struct {
	Kind   string    `json:"kind"` // checkin | quiz | participation | poster | adjust
	Ref    string    `json:"ref"`  // station id, participation id, poster id or score event id
	UserID string    `json:"userId"`
	Name   string    `json:"name"`
	Label  string    `json:"label"`
	Detail string    `json:"detail"`
	Points int       `json:"points"`
	At     time.Time `json:"at"`
}

func (h *handler) listActivity(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	kind := r.URL.Query().Get("kind")
	rows, err := h.db.QueryContext(r.Context(), `
		WITH a AS (
			SELECT 'checkin' kind, sc.station_id ref, sc.user_id, '簽到' label, s.name detail, sc.created_at at,
				(SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=sc.user_id AND e.ref_type='station_checkin' AND e.ref_id=sc.station_id AND e.status='posted') points
			FROM station_checkins sc JOIN stations s ON s.id=sc.station_id
			UNION ALL
			SELECT 'quiz', qa.station_id, qa.user_id, '問答', s.name || '（答對 ' || qa.correct_count || ' 題）', qa.submitted_at,
				(SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=qa.user_id AND e.ref_type='quiz_question' AND e.slot_id=qa.station_id AND e.status='posted')
			FROM quiz_attempts qa JOIN stations s ON s.id=qa.station_id
			UNION ALL
			SELECT CASE WHEN p.target='game-logic-gates' AND p.actor_id=p.user_id THEN 'qgate' ELSE 'participation' END, p.id, p.user_id,
				CASE WHEN p.target='lunch' THEN '午餐' WHEN p.target='lunch-addon' THEN '餐券加購' WHEN p.target='walkin-ticket' THEN '現場購票' WHEN p.target='nvidia-workshop' THEN '工作坊報到' WHEN p.target LIKE 'game-%' THEN '遊戲' ELSE '講座提問' END,
				CASE p.target WHEN 'lunch' THEN '領取午餐' WHEN 'walkin-ticket' THEN '現場購票' WHEN 'lunch-addon' THEN '餐券加購' WHEN 'game-tic-tac-toe' THEN '量子圈圈叉叉' WHEN 'game-logic-gates' THEN '量子邏輯閘'
					WHEN 'game-playground' THEN 'Quantum Cat''s Playground' WHEN 'nvidia-workshop' THEN 'NVIDIA 工作坊到場' ELSE COALESCE((SELECT name FROM stations WHERE id=p.target), p.target) END
					|| CASE WHEN p.target='game-logic-gates' AND p.actor_id=p.user_id THEN '・過關'
						ELSE CASE p.action WHEN 'win' THEN '・戰勝敵人' WHEN 'first' THEN '・首次' WHEN 'complete' THEN '・完成運算' ELSE '' END END,
				p.created_at,
				CASE WHEN p.target='game-logic-gates' AND p.actor_id=p.user_id
					THEN (SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=p.user_id AND e.rule_id='game_quantum_gate' AND e.occurred_at=p.created_at AND e.status='posted')
					ELSE (SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.ref_type='participation' AND e.ref_id=p.id AND e.status='posted') END
			FROM participation_logs p
			UNION ALL
			SELECT 'poster', ps.poster_id, ps.user_id, '海報', '海報 ' || ps.poster_id, ps.scanned_at,
				(SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=ps.user_id AND e.ref_type='poster' AND e.ref_id=ps.poster_id AND e.status='posted')
			FROM poster_scans ps
			UNION ALL
			SELECT 'adjust', e.id, e.user_id, '分數調整', COALESCE(e.reason,''), e.created_at, e.points
			FROM score_events e WHERE e.rule_id='admin_adjust' AND e.status='posted'
		)
		SELECT a.kind, a.ref, a.user_id, CASE WHEN u.nickname<>'' THEN u.display_name||'（'||u.nickname||'）' ELSE u.display_name END,
			a.label, a.detail, a.points, a.at
		FROM a JOIN users u ON u.id=a.user_id AND u.role='attendee'
		WHERE ($1='' OR a.kind=$1)
			AND ($2='' OR u.display_name ILIKE '%'||$2||'%' OR u.nickname ILIKE '%'||$2||'%' OR u.ticket_number ILIKE '%'||$2||'%')
		ORDER BY a.at DESC LIMIT 500`, kind, q)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	out := []activityRow{}
	for rows.Next() {
		var x activityRow
		if err := rows.Scan(&x.Kind, &x.Ref, &x.UserID, &x.Name, &x.Label, &x.Detail, &x.Points, &x.At); err != nil {
			internal(w)
			return
		}
		out = append(out, x)
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, out)
}

func (h *handler) deleteActivity(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind   string `json:"kind"`
		Ref    string `json:"ref"`
		UserID string `json:"userId"`
	}
	if !decodeLimit(w, r, &in, 1024) {
		return
	}
	var steps []string
	switch in.Kind {
	case "checkin":
		steps = []string{
			`DELETE FROM score_events WHERE user_id=$1 AND ref_type='station_checkin' AND ref_id=$2`,
			`DELETE FROM station_checkins WHERE user_id=$1 AND station_id=$2`,
		}
	case "quiz":
		steps = []string{
			`DELETE FROM score_events WHERE user_id=$1 AND ref_type='quiz_question' AND slot_id=$2`,
			`DELETE FROM quiz_answers WHERE user_id=$1 AND station_id=$2`,
			`DELETE FROM quiz_attempts WHERE user_id=$1 AND station_id=$2`,
		}
	case "participation":
		steps = []string{
			`DELETE FROM score_events WHERE user_id=$1 AND ref_type='participation' AND ref_id=$2`,
			`DELETE FROM participation_logs WHERE user_id=$1 AND id=$2`,
		}
	case "qgate":
		// A logic-gate clear written by the qgate service: its score events share occurred_at with the log row.
		// Void (keep) the ledger rows, then remove the clear so the level can be replayed (dedupe keys keep it
		// from scoring again, as the qgate spec intends).
		steps = []string{
			`UPDATE score_events SET status='void', reason='admin removed logic-gate clear'
			WHERE user_id=$1 AND rule_id='game_quantum_gate' AND status='posted'
				AND occurred_at=(SELECT created_at FROM participation_logs WHERE id=$2 AND user_id=$1 AND target='game-logic-gates')`,
			`DELETE FROM qgate.completions WHERE user_id=$1
				AND created_at=(SELECT created_at FROM participation_logs WHERE id=$2 AND user_id=$1 AND target='game-logic-gates')`,
			`DELETE FROM participation_logs WHERE user_id=$1 AND id=$2 AND target='game-logic-gates'`,
		}
	case "poster":
		steps = []string{
			`DELETE FROM score_events WHERE user_id=$1 AND ref_type='poster' AND ref_id=$2`,
			`DELETE FROM poster_scans WHERE user_id=$1 AND poster_id=$2`,
		}
	case "adjust":
		steps = []string{`DELETE FROM score_events WHERE user_id=$1 AND id=$2 AND rule_id='admin_adjust'`}
	default:
		failure(w, http.StatusBadRequest, "invalid_kind")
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
	var removed int64
	for _, q := range steps {
		res, err := tx.ExecContext(ctx, q, in.UserID, in.Ref)
		if err != nil {
			internal(w)
			return
		}
		n, _ := res.RowsAffected()
		removed += n
	}
	if removed == 0 {
		failure(w, http.StatusNotFound, "activity_unavailable")
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
		VALUES(gen_random_uuid()::text,$1,'activity_deleted',$2,to_jsonb($3::text),NULL)`, actor, in.UserID, in.Kind+":"+in.Ref); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"ok": true})
}
