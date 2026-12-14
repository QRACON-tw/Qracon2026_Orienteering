package checkins

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/scoring"
)

const (
	reflectionMaxBytes = 64 << 10
	reflectionMaxChars = 5000
	reflectionMinChars = 100
)

// reflectionPoints maps a non-whitespace character count to its score tier.
func reflectionPoints(chars int) int {
	switch {
	case chars >= 1000:
		return 10
	case chars >= 800:
		return 8
	case chars >= 500:
		return 6
	case chars >= 300:
		return 4
	case chars >= 100:
		return 2
	}
	return 0
}

func countChars(body string) int {
	n := 0
	for _, r := range body {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

type reflectionView struct {
	StationID string     `json:"stationId"`
	Body      string     `json:"body"`
	CharCount int        `json:"charCount"`
	Points    int        `json:"points"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	CheckedIn bool       `json:"checkedIn"`
	Editable  bool       `json:"editable"`
	CutoffAt  time.Time  `json:"cutoffAt"`
}

func (h *handler) getReflection(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	id := r.PathValue("id")
	v := reflectionView{StationID: id}
	var now time.Time
	var updated sql.NullTime
	var body sql.NullString
	var chars sql.NullInt64
	err := h.db.QueryRowContext(r.Context(), `SELECT clock_timestamp(), (c.value #>> '{}')::timestamptz,
			EXISTS(SELECT 1 FROM station_checkins k WHERE k.user_id=$1 AND k.station_id=s.id),
			f.body, f.char_count, f.updated_at
		FROM stations s CROSS JOIN config c
		LEFT JOIN reflections f ON f.user_id=$1 AND f.station_id=s.id
		WHERE s.id=$2 AND c.key='scoring.cutoff_at'`, user, id).
		Scan(&now, &v.CutoffAt, &v.CheckedIn, &body, &chars, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	v.Body, v.CharCount = body.String, int(chars.Int64)
	v.Points = reflectionPoints(v.CharCount)
	if updated.Valid {
		v.UpdatedAt = &updated.Time
	}
	v.Editable = v.CheckedIn && now.Before(v.CutoffAt)
	respond(w, http.StatusOK, v)
}

func (h *handler) putReflection(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Body string `json:"body"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, reflectionMaxBytes))
	decoder.DisallowUnknownFields()
	var trailing any
	if decoder.Decode(&in) != nil || !errors.Is(decoder.Decode(&trailing), io.EOF) || !utf8.ValidString(in.Body) {
		failure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	body := strings.TrimSpace(strings.ReplaceAll(in.Body, "\x00", ""))
	if utf8.RuneCountInString(body) > reflectionMaxChars {
		failure(w, http.StatusRequestEntityTooLarge, "reflection_too_long")
		return
	}
	chars := countChars(body)
	points := reflectionPoints(chars)
	if points == 0 {
		failure(w, http.StatusUnprocessableEntity, "reflection_too_short")
		return
	}
	ctx := r.Context()
	user, _ := auth.SessionIdentity(r)
	id := r.PathValue("id")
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
	var eligible bool
	err = tx.QueryRowContext(ctx, "SELECT role IN ('attendee','worker','admin') AND status='active' FROM users WHERE id=$1 FOR UPDATE", user).Scan(&eligible)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !eligible) {
		failure(w, http.StatusForbidden, "participant_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	var now, cutoff time.Time
	var checked bool
	err = tx.QueryRowContext(ctx, `SELECT clock_timestamp(), (value #>> '{}')::timestamptz,
			EXISTS(SELECT 1 FROM station_checkins WHERE user_id=$1 AND station_id=$2)
		FROM config WHERE key='scoring.cutoff_at' FOR SHARE`, user, id).Scan(&now, &cutoff, &checked)
	if err != nil {
		internal(w)
		return
	}
	if !checked {
		failure(w, http.StatusForbidden, "checkin_required")
		return
	}
	if !now.Before(cutoff) {
		failure(w, http.StatusLocked, "reflection_closed")
		return
	}
	var before sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT char_count FROM reflections WHERE user_id=$1 AND station_id=$2", user, id).Scan(&before); err != nil && !errors.Is(err, sql.ErrNoRows) {
		internal(w)
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO reflections(user_id,station_id,body,char_count,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$5)
		ON CONFLICT (user_id,station_id) DO UPDATE SET body=EXCLUDED.body, char_count=EXCLUDED.char_count, updated_at=EXCLUDED.updated_at`,
		user, id, body, chars, now); err != nil {
		internal(w)
		return
	}
	if err := settleReflection(ctx, tx, user, id, points, now); err != nil {
		internal(w)
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
		VALUES(gen_random_uuid()::text,$1,'reflection_saved',$2,to_jsonb($3::bigint),to_jsonb($4::int))`,
		user, id, before, chars); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, reflectionView{StationID: id, Body: body, CharCount: chars, Points: points,
		UpdatedAt: &now, CheckedIn: true, Editable: true, CutoffAt: cutoff})
}

// settleReflection keeps exactly one live reflection_words event per user and
// station: a changed tier reverses the previous event and posts a new one.
func settleReflection(ctx context.Context, tx *sql.Tx, user, station string, points int, now time.Time) error {
	var oldID string
	var oldPoints int
	err := tx.QueryRowContext(ctx, `SELECT e.id, e.points FROM score_events e
		WHERE e.user_id=$1 AND e.slot_id=$2 AND e.rule_id='reflection_words' AND e.status='posted'
			AND e.reverses_event_id IS NULL
			AND NOT EXISTS(SELECT 1 FROM score_events x WHERE x.reverses_event_id=e.id)
		ORDER BY e.created_at DESC LIMIT 1`, user, station).Scan(&oldID, &oldPoints)
	switch {
	case err == nil && oldPoints == points:
		return nil
	case err == nil:
		if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,reverses_event_id,reason,actor_id,created_at,occurred_at)
			VALUES(gen_random_uuid()::text,$1,'reflection_words',$2,$3,'station',$3,'reflection_words:reverse:'||$4,$4,'reflection_tier_changed',$1,$5,$5)`,
			user, -oldPoints, station, oldID, now); err != nil {
			return fmt.Errorf("reverse reflection event: %w", err)
		}
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,created_at,occurred_at)
		VALUES(gen_random_uuid()::text,$1,'reflection_words',$2,$3,'station',$3,'reflection_words:'||gen_random_uuid()::text,$4,$4)`,
		user, points, station, now)
	return err
}

type exportEntry struct {
	Name, Place, Speaker, Body string
	Starts, Ends, Updated      time.Time
	Chars                      int
}

// reflectionSpeakers mirrors the non-empty speakers in src/data/agenda.json by station ID.
var reflectionSpeakers = map[string]string{
	"keynote-dialogue":     "柯忠廷、黃靜瑜",
	"quantum-annealing":    "歐家和",
	"quantum-basics":       "黃靜瑜",
	"talk-ke-zhong-ting":   "柯忠廷",
	"high-speed-computing": "李泰岳",
	"error-correction":     "郭高岳",
	"quantum-games":        "郭姝妤",
	"quantum-journey":      "青年百億分享",
	"game-experience":      "郭姝妤",
	"talk-huang-yi-de":     "黃亦得",
	"quantum-compilers":    "江介宏",
	"quantum-biology":      "陳麒升",
	"industry-and-study":   "張仁瑀",
	"quantum-radar":        "黃琮暐",
}

var taipei = time.FixedZone("Asia/Taipei", 8*3600)

// loadExport returns the caller's reflections and whether editing is still open.
func (h *handler) loadExport(r *http.Request) ([]exportEntry, bool, error) {
	user, _ := auth.SessionIdentity(r)
	var draft bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT clock_timestamp() < (value #>> '{}')::timestamptz
		FROM config WHERE key='scoring.cutoff_at'`).Scan(&draft); err != nil {
		return nil, false, err
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT s.id, s.name, s.place, s.starts_at, s.ends_at, f.body, f.char_count, f.updated_at
		FROM reflections f JOIN stations s ON s.id=f.station_id
		WHERE f.user_id=$1 ORDER BY s.starts_at, s.id`, user)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := []exportEntry{}
	for rows.Next() {
		var e exportEntry
		var stationID string
		if err := rows.Scan(&stationID, &e.Name, &e.Place, &e.Starts, &e.Ends, &e.Body, &e.Chars, &e.Updated); err != nil {
			return nil, false, err
		}
		e.Speaker = reflectionSpeakers[stationID]
		items = append(items, e)
	}
	return items, draft, rows.Err()
}

func (e exportEntry) scheduleMeta() string {
	return fmt.Sprintf("地點：%s　時間：%s–%s", e.Place,
		e.Starts.In(taipei).Format("01/02 15:04"), e.Ends.In(taipei).Format("15:04"))
}

func (e exportEntry) meta() string {
	if e.Speaker != "" {
		return "講者：" + e.Speaker + "　" + e.scheduleMeta()
	}
	return e.scheduleMeta()
}

// exportReflections renders the caller's reflections as Markdown.
func (h *handler) exportReflections(w http.ResponseWriter, r *http.Request) {
	items, draft, err := h.loadExport(r)
	if err != nil {
		internal(w)
		return
	}
	var out strings.Builder
	out.WriteString("# QRACON 2026 學習心得\n\n")
	if draft {
		out.WriteString("> 草稿：計分截止前內容仍可修改。\n\n")
	}
	if len(items) == 0 {
		out.WriteString("尚未撰寫任何心得。\n")
	}
	for _, e := range items {
		fmt.Fprintf(&out, "## %s\n\n%s　字數：%d（更新於 %s）\n\n%s\n\n", e.Name, e.scheduleMeta(),
			e.Chars, e.Updated.In(taipei).Format("01/02 15:04"), e.Body)
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="qracon-2026-reflections.md"`)
	_, _ = io.WriteString(w, out.String())
}
