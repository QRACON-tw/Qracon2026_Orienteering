package scoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var _ QuestionRepository = (*PostgresRepository)(nil)

func (r *PostgresRepository) AwardQuestion(ctx context.Context, input QuestionInput, now time.Time) (QuestionAwardResult, error) {
	if r == nil || r.db == nil || input.WorkerID == "" || input.ParticipantID == "" || !validQuestionSlot(input.Slot) || now.IsZero() {
		return QuestionAwardResult{}, ErrUnavailable
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("begin question award transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, SettlementLockKey); err != nil {
		return QuestionAwardResult{}, fmt.Errorf("lock question award against settlement boundary: %w", err)
	}

	var participantID string
	var participantRole, participantStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT id, role, status
		FROM users
		WHERE id = $1
		FOR UPDATE`, input.ParticipantID).Scan(&participantID, &participantRole, &participantStatus)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (participantRole != "attendee" || participantStatus != "active")) {
		return QuestionAwardResult{}, ErrUnknownParticipant
	}
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("lock question participant: %w", err)
	}

	var workerRole, workerStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT CASE WHEN cardinality(teams) > 0 THEN 'worker' ELSE role END, status
		FROM users
		WHERE id = $1
		FOR SHARE`, input.WorkerID).Scan(&workerRole, &workerStatus)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (workerStatus != "active" || (workerRole != "worker" && workerRole != "admin"))) {
		return QuestionAwardResult{}, ErrWorkerForbidden
	}
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("verify question worker: %w", err)
	}

	var existingID, existingStatus string
	var existingPoints int
	var reversed bool
	var existingCount int
	err = tx.QueryRowContext(ctx, `
		SELECT se.id, se.points, se.status,
		       EXISTS (
		           SELECT 1 FROM score_events AS reversal
		           WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
		       ),
		       COUNT(*) OVER ()
		FROM score_events AS se
		WHERE se.user_id = $1 AND se.rule_id = 'ask_question' AND se.slot_id = $2
	ORDER BY se.created_at, se.id
	LIMIT 1`, participantID, input.Slot.ID).Scan(
		&existingID, &existingPoints, &existingStatus, &reversed, &existingCount,
	)
	if err == nil {
		if existingCount != 1 {
			return QuestionAwardResult{}, ErrUnavailable
		}
		result := QuestionAwardResult{SlotID: input.Slot.ID, AlreadyRecorded: true}
		if existingStatus == "posted" && existingPoints > 0 && !reversed {
			result.Points = existingPoints
			result.AlreadyAwarded = true
			result.AlreadyRecorded = false
		}
		return result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return QuestionAwardResult{}, fmt.Errorf("check question award idempotency: %w", err)
	}

	var cutoffAt time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT (value #>> '{}')::timestamptz
		FROM config
		WHERE key = 'scoring.cutoff_at'
		FOR SHARE`).Scan(&cutoffAt)
	if errors.Is(err, sql.ErrNoRows) {
		return QuestionAwardResult{}, ErrUnavailable
	}
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("load question scoring cutoff: %w", err)
	}

	var rulePoints int
	var ruleCategory string
	var maxPerSlot, maxPerUser, dailyCap sql.NullInt64
	err = tx.QueryRowContext(ctx, `
		SELECT points, category, max_per_slot, max_per_user, daily_cap
		FROM scoring_rules
		WHERE id = 'ask_question'
		FOR SHARE`).Scan(&rulePoints, &ruleCategory, &maxPerSlot, &maxPerUser, &dailyCap)
	if errors.Is(err, sql.ErrNoRows) {
		return QuestionAwardResult{}, ErrUnsupportedPolicy
	}
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("load question scoring rule: %w", err)
	}
	if rulePoints != 10 || ruleCategory != "web" || !maxPerSlot.Valid || maxPerSlot.Int64 != 1 || maxPerUser.Valid || dailyCap.Valid {
		return QuestionAwardResult{}, ErrUnsupportedPolicy
	}

	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return QuestionAwardResult{}, fmt.Errorf("load database time for question award: %w", err)
	}
	now = now.UTC()
	if !now.Before(cutoffAt.UTC()) {
		return QuestionAwardResult{}, ErrScoringClosed
	}
	if now.Before(input.Slot.OpensAt.UTC()) || !now.Before(input.Slot.ClosesAt.UTC()) {
		return QuestionAwardResult{}, ErrQuestionSlotClosed
	}

	eventID, err := newULID(now)
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("create question score event ID: %w", err)
	}
	auditID, err := newULID(now)
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("create question audit ID: %w", err)
	}
	dedupeKey := "ask:" + input.Slot.ID + ":" + participantID
	_, err = tx.ExecContext(ctx, `
		INSERT INTO score_events
		    (id, user_id, rule_id, points, slot_id, ref_type, ref_id, dedupe_key, actor_id, created_at, occurred_at)
		VALUES ($1, $2, 'ask_question', $3, $4, 'agenda_question', $4, $5, $6, $7, $7)`,
		eventID, participantID, rulePoints, input.Slot.ID, dedupeKey, input.WorkerID, now)
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("write question score event: %w", err)
	}

	afterState, err := json.Marshal(map[string]any{
		"userId":  participantID,
		"slotId":  input.Slot.ID,
		"ruleId":  "ask_question",
		"points":  rulePoints,
		"eventId": eventID,
	})
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("encode question audit state: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
		VALUES ($1, $2, 'award', $3, '{}'::jsonb, $4::jsonb)`,
		auditID, input.WorkerID, "question_credit:"+eventID, string(afterState))
	if err != nil {
		return QuestionAwardResult{}, fmt.Errorf("write question audit row: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return QuestionAwardResult{}, fmt.Errorf("commit question award transaction: %w", err)
	}
	return QuestionAwardResult{SlotID: input.Slot.ID, Points: rulePoints}, nil
}
