package checkins

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/scoring"
)

// quizWindowAfter keeps the quiz open this long after the scheduled end (docs/12 §4.2).
const quizWindowAfter = 30 * time.Minute

type quizQuestion struct {
	Position    int      `json:"position"`
	Prompt      string   `json:"prompt"`
	Options     []string `json:"options"`
	Selected    *int     `json:"selectedIndex,omitempty"`
	Correct     *bool    `json:"correct,omitempty"`
	Answer      *int     `json:"correctIndex,omitempty"`
	Explanation *string  `json:"explanation,omitempty"`
	HasExplain  bool     `json:"hasExplanation"`
	Viewed      bool     `json:"explanationViewed"`
	answer      int
	explain     string
}

type quizView struct {
	StationID string         `json:"stationId"`
	Status    string         `json:"status"` // unavailable | upcoming | open | closed
	CheckedIn bool           `json:"checkedIn"`
	Submitted *time.Time     `json:"submittedAt,omitempty"`
	CorrectN  int            `json:"correctCount"`
	Points    int            `json:"points"`
	OpensAt   time.Time      `json:"opensAt"`
	ClosesAt  time.Time      `json:"closesAt"`
	Questions []quizQuestion `json:"questions"`
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadQuestions(ctx context.Context, q queryer, station string) ([]quizQuestion, error) {
	rows, err := q.QueryContext(ctx, `SELECT position, prompt, options, correct_index, explanation
		FROM quiz_questions WHERE station_id=$1 ORDER BY position`, station)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []quizQuestion{}
	for rows.Next() {
		var x quizQuestion
		var raw []byte
		if err := rows.Scan(&x.Position, &x.Prompt, &raw, &x.answer, &x.explain); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &x.Options); err != nil {
			return nil, err
		}
		x.HasExplain = x.explain != ""
		items = append(items, x)
	}
	return items, rows.Err()
}

// quizStatus: the quiz opens by itself when the session's scheduled end time is reached (or earlier when staff
// press 閉幕 in the admin console) and stays open for everyone until the global scoring cutoff (17:00).
func quizStatus(displayState string, ends, now, cutoff time.Time, count int) string {
	switch {
	case count == 0:
		return "unavailable"
	case !now.Before(cutoff):
		return "closed"
	case displayState != "end" && now.Before(ends):
		return "upcoming"
	}
	return "open"
}

func (h *handler) getQuiz(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := auth.SessionIdentity(r)
	id := r.PathValue("id")
	var starts, ends, now, cutoff time.Time
	var displayState string
	v := quizView{StationID: id}
	var submitted sql.NullTime
	var correct sql.NullInt64
	err := h.db.QueryRowContext(ctx, `SELECT s.starts_at, s.ends_at, clock_timestamp(), (c.value #>> '{}')::timestamptz, s.display_state,
			EXISTS(SELECT 1 FROM station_checkins k WHERE k.user_id=$1 AND k.station_id=s.id),
			a.submitted_at, a.correct_count
		FROM stations s CROSS JOIN config c
		LEFT JOIN quiz_attempts a ON a.user_id=$1 AND a.station_id=s.id
		WHERE s.id=$2 AND c.key='scoring.cutoff_at'`, user, id).
		Scan(&starts, &ends, &now, &cutoff, &displayState, &v.CheckedIn, &submitted, &correct)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	questions, err := loadQuestions(ctx, h.db, id)
	if err != nil {
		internal(w)
		return
	}
	v.OpensAt, v.ClosesAt = ends, cutoff
	v.Status = quizStatus(displayState, ends, now, cutoff, len(questions))
	if submitted.Valid {
		v.Submitted, v.CorrectN = &submitted.Time, int(correct.Int64)
		if err := h.attachResults(ctx, user, id, questions); err != nil {
			internal(w)
			return
		}
		v.Points = quizPoints(questions)
	}
	if !v.CheckedIn || v.Status == "unavailable" || (v.Status != "open" && !submitted.Valid) {
		questions = []quizQuestion{}
	}
	v.Questions = questions
	respond(w, http.StatusOK, v)
}

func quizPoints(questions []quizQuestion) int {
	n := 0
	for _, q := range questions {
		if q.Correct != nil && *q.Correct {
			n += 2
		} else if q.Viewed {
			n++
		}
	}
	return n
}

// attachResults fills per-question outcomes; explanations are revealed for
// correct answers and for wrong answers whose explanation was opened.
func (h *handler) attachResults(ctx context.Context, user, station string, questions []quizQuestion) error {
	rows, err := h.db.QueryContext(ctx, `SELECT position, selected_index, is_correct, explanation_viewed_at IS NOT NULL
		FROM quiz_answers WHERE user_id=$1 AND station_id=$2`, user, station)
	if err != nil {
		return err
	}
	defer rows.Close()
	byPos := map[int]int{}
	for i, q := range questions {
		byPos[q.Position] = i
	}
	for rows.Next() {
		var pos, sel int
		var ok, viewed bool
		if err := rows.Scan(&pos, &sel, &ok, &viewed); err != nil {
			return err
		}
		i, found := byPos[pos]
		if !found {
			continue
		}
		q := &questions[i]
		q.Selected, q.Correct, q.Viewed = &sel, &ok, viewed && !ok
		answer := q.answer
		q.Answer = &answer
		if ok || viewed {
			explain := q.explain
			q.Explanation = &explain
		}
	}
	return rows.Err()
}

// beginAttendeeTx opens a scoring transaction and checks the caller may earn QXP.
func (h *handler) beginAttendeeTx(w http.ResponseWriter, r *http.Request) (*sql.Tx, string, time.Time, time.Time, bool) {
	return h.beginScoringTx(w, r, "attendee", "worker", "admin")
}

// beginScoringTx is beginAttendeeTx for features that more roles may take part in (poster collection).
func (h *handler) beginScoringTx(w http.ResponseWriter, r *http.Request, roles ...string) (*sql.Tx, string, time.Time, time.Time, bool) {
	ctx := r.Context()
	user, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return nil, "", time.Time{}, time.Time{}, false
	}
	fail := func(status int, code string) (*sql.Tx, string, time.Time, time.Time, bool) {
		_ = tx.Rollback()
		if status == 0 {
			internal(w)
		} else {
			failure(w, status, code)
		}
		return nil, "", time.Time{}, time.Time{}, false
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared($1)", scoring.SettlementLockKey); err != nil {
		return fail(0, "")
	}
	var eligible bool
	err = tx.QueryRowContext(ctx, "SELECT role = ANY(string_to_array($2, ',')) AND status='active' FROM users WHERE id=$1 FOR UPDATE", user, strings.Join(roles, ",")).Scan(&eligible)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !eligible) {
		return fail(http.StatusForbidden, "participant_unavailable")
	}
	if err != nil {
		return fail(0, "")
	}
	var now, cutoff time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp(), (value #>> '{}')::timestamptz
		FROM config WHERE key='scoring.cutoff_at' FOR SHARE`).Scan(&now, &cutoff); err != nil {
		return fail(0, "")
	}
	return tx, user, now, cutoff, true
}

func (h *handler) submitQuiz(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Answers []int `json:"answers"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	tx, user, now, cutoff, ok := h.beginAttendeeTx(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	var displayState string
	var ends time.Time
	var checked bool
	err := tx.QueryRowContext(ctx, `SELECT display_state, ends_at,
		EXISTS(SELECT 1 FROM station_checkins WHERE user_id=$1 AND station_id=$2)
		FROM stations WHERE id=$2`, user, id).Scan(&displayState, &ends, &checked)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if !checked {
		failure(w, http.StatusForbidden, "checkin_required")
		return
	}
	questions, err := loadQuestions(ctx, tx, id)
	if err != nil {
		internal(w)
		return
	}
	if s := quizStatus(displayState, ends, now, cutoff, len(questions)); s != "open" {
		failure(w, http.StatusLocked, "quiz_"+s)
		return
	}
	if len(in.Answers) != len(questions) {
		failure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	for i, a := range in.Answers {
		if a < 0 || a >= len(questions[i].Options) {
			failure(w, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM quiz_attempts WHERE user_id=$1 AND station_id=$2)", user, id).Scan(&exists); err != nil {
		internal(w)
		return
	}
	if exists {
		failure(w, http.StatusConflict, "quiz_already_submitted")
		return
	}
	correct := 0
	for i, a := range in.Answers {
		if a == questions[i].answer {
			correct++
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO quiz_attempts(user_id,station_id,submitted_at,correct_count) VALUES($1,$2,$3,$4)", user, id, now, correct); err != nil {
		internal(w)
		return
	}
	for i, a := range in.Answers {
		q := questions[i]
		hit := a == q.answer
		if _, err := tx.ExecContext(ctx, "INSERT INTO quiz_answers(user_id,station_id,position,selected_index,is_correct) VALUES($1,$2,$3,$4,$5)", user, id, q.Position, a, hit); err != nil {
			internal(w)
			return
		}
		if hit {
			if err := postQuizEvent(ctx, tx, user, id, q.Position, 2, now); err != nil {
				internal(w)
				return
			}
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	h.getQuiz(w, r)
}

func postQuizEvent(ctx context.Context, tx *sql.Tx, user, station string, position, points int, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,created_at,occurred_at)
		VALUES(gen_random_uuid()::text,$1,'quiz_answer',$2,$3,'quiz_question',$3||'#'||($4::int)::text,
			'quiz_answer:'||jsonb_build_array($1::text,$3::text,$4::int)::text,$5,$5)`,
		user, points, station, position, now)
	return err
}

// viewExplanation records an opened explanation; a wrong answer earns 1 QXP
// when opened before the scoring cutoff (docs/12 §4.4).
func (h *handler) viewExplanation(w http.ResponseWriter, r *http.Request) {
	if _, err := io.Copy(io.Discard, io.LimitReader(r.Body, 1)); err != nil {
		failure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	pos, err := strconv.Atoi(r.PathValue("position"))
	if err != nil || pos < 1 || pos > 20 {
		failure(w, http.StatusNotFound, "question_unavailable")
		return
	}
	tx, user, now, cutoff, ok := h.beginAttendeeTx(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()
	var correct bool
	var viewed sql.NullTime
	var explain string
	err = tx.QueryRowContext(ctx, `SELECT a.is_correct, a.explanation_viewed_at, q.explanation
		FROM quiz_answers a JOIN quiz_questions q ON q.station_id=a.station_id AND q.position=a.position
		WHERE a.user_id=$1 AND a.station_id=$2 AND a.position=$3 FOR UPDATE OF a`, user, id, pos).Scan(&correct, &viewed, &explain)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "question_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if !viewed.Valid {
		if _, err := tx.ExecContext(ctx, "UPDATE quiz_answers SET explanation_viewed_at=$4 WHERE user_id=$1 AND station_id=$2 AND position=$3", user, id, pos, now); err != nil {
			internal(w)
			return
		}
		if !correct && now.Before(cutoff) {
			if err := postQuizEvent(ctx, tx, user, id, pos, 1, now); err != nil {
				internal(w)
				return
			}
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]any{"position": pos, "explanation": explain})
}

type quizImport struct {
	Questions []struct {
		Prompt      string   `json:"prompt"`
		Options     []string `json:"options"`
		Correct     int      `json:"correctIndex"`
		Explanation string   `json:"explanation"`
	} `json:"questions"`
}

// putQuiz replaces a station's question set; refused once anyone has answered.
func (h *handler) putQuiz(w http.ResponseWriter, r *http.Request) {
	var in quizImport
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	var trailing any
	if decoder.Decode(&in) != nil || !errors.Is(decoder.Decode(&trailing), io.EOF) || len(in.Questions) > 20 {
		failure(w, http.StatusBadRequest, "invalid_request")
		return
	}
	for _, q := range in.Questions {
		if strings.TrimSpace(q.Prompt) == "" || len(q.Options) < 2 || len(q.Options) > 4 || q.Correct < 0 || q.Correct >= len(q.Options) {
			failure(w, http.StatusBadRequest, "invalid_question")
			return
		}
		for _, o := range q.Options {
			if strings.TrimSpace(o) == "" {
				failure(w, http.StatusBadRequest, "invalid_question")
				return
			}
		}
	}
	ctx := r.Context()
	id := r.PathValue("id")
	actor, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	var answered bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM quiz_attempts WHERE station_id=s.id) FROM stations s WHERE s.id=$1 FOR UPDATE`, id).Scan(&answered)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	// Editing a quiz that people already answered resets it (?reset=1, confirmed in the admin): their answers
	// and the QXP those answers earned are removed so everyone answers the corrected questions again.
	reset := 0
	if answered {
		if r.URL.Query().Get("reset") != "1" {
			var n int
			_ = tx.QueryRowContext(ctx, "SELECT count(*) FROM quiz_attempts WHERE station_id=$1", id).Scan(&n)
			respond(w, http.StatusConflict, map[string]any{"error": "quiz_has_attempts", "attempts": n})
			return
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM score_events WHERE ref_type='quiz_question' AND slot_id=$1 AND reverses_event_id IS NULL AND id NOT IN (SELECT reverses_event_id FROM score_events WHERE reverses_event_id IS NOT NULL)", id)
		if err == nil {
			_, err = tx.ExecContext(ctx, "DELETE FROM quiz_answers WHERE station_id=$1", id)
		}
		var attempts sql.Result
		if err == nil {
			attempts, err = tx.ExecContext(ctx, "DELETE FROM quiz_attempts WHERE station_id=$1", id)
		}
		if err != nil {
			internal(w)
			return
		}
		_ = res
		n, _ := attempts.RowsAffected()
		reset = int(n)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM quiz_questions WHERE station_id=$1", id); err != nil {
		internal(w)
		return
	}
	for i, q := range in.Questions {
		options, _ := json.Marshal(q.Options)
		if _, err := tx.ExecContext(ctx, `INSERT INTO quiz_questions(station_id,position,prompt,options,correct_index,explanation)
			VALUES($1,$2,$3,$4,$5,$6)`, id, i+1, strings.TrimSpace(q.Prompt), options, q.Correct, strings.TrimSpace(q.Explanation)); err != nil {
			internal(w)
			return
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
		VALUES(gen_random_uuid()::text,$1,'quiz_replaced',$2,NULL,to_jsonb($3::int))`, actor, id, len(in.Questions)); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]int{"questionCount": len(in.Questions), "reset": reset})
}

// getQuizAdmin returns the full set including answers for the admin editor.
func (h *handler) getQuizAdmin(w http.ResponseWriter, r *http.Request) {
	questions, err := loadQuestions(r.Context(), h.db, r.PathValue("id"))
	if err != nil {
		internal(w)
		return
	}
	out := make([]map[string]any, 0, len(questions))
	for _, q := range questions {
		out = append(out, map[string]any{"prompt": q.Prompt, "options": q.Options, "correctIndex": q.answer, "explanation": q.explain})
	}
	respond(w, http.StatusOK, map[string]any{"questions": out})
}

// quizAttempts lists the stations whose quiz the caller has submitted; the encyclopedia unlocks the session
// page and every knowledge category its keywords cover (docs/12 §4.3).
func (h *handler) quizAttempts(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	rows, err := h.db.QueryContext(r.Context(), "SELECT station_id FROM quiz_attempts WHERE user_id=$1 ORDER BY submitted_at", user)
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
	if rows.Err() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, ids)
}
