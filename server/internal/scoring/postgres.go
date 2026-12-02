package scoring

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

const crockfordBase32 = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// Keep in sync with settlement.scoringSettlementLockKey. Scan writes take the
// shared form; snapshot and lottery operations take the exclusive form.
const SettlementLockKey int64 = 727241026114

type PostgresRepository struct {
	db *sql.DB
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) AwardScan(ctx context.Context, input ScanInput, now time.Time) (AwardResult, error) {
	if r == nil || r.db == nil || input.WorkerID == "" || input.ParticipantID == "" || input.TaskID == "" || now.IsZero() {
		return AwardResult{}, ErrUnavailable
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return AwardResult{}, fmt.Errorf("begin scan award transaction: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, SettlementLockKey); err != nil {
		return AwardResult{}, fmt.Errorf("lock scan against settlement boundary: %w", err)
	}

	// Locking the participant row serializes concurrent awards and cap checks
	// for this attendee. The worker and attendee identities came from trusted
	// server-side resolvers; the request body never supplies either ID.
	var participantID string
	var participantRole, participantStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT id, role, status
		FROM users
		WHERE id = $1
		FOR UPDATE`, input.ParticipantID).Scan(&participantID, &participantRole, &participantStatus)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (participantRole != "attendee" || participantStatus != "active")) {
		return AwardResult{}, ErrUnknownParticipant
	}
	if err != nil {
		return AwardResult{}, fmt.Errorf("lock scan participant: %w", err)
	}

	var workerRole, workerStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT CASE WHEN cardinality(teams) > 0 THEN 'worker' ELSE role END, status
		FROM users
		WHERE id = $1
		FOR SHARE`, input.WorkerID).Scan(&workerRole, &workerStatus)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (workerStatus != "active" || (workerRole != "worker" && workerRole != "admin"))) {
		return AwardResult{}, ErrWorkerForbidden
	}
	if err != nil {
		return AwardResult{}, fmt.Errorf("verify scan worker: %w", err)
	}

	dedupeKey := fmt.Sprintf("scan:%s:%s:%s", input.TaskID, input.Stage, participantID)
	var existingPoints int
	err = tx.QueryRowContext(ctx, `
		SELECT points FROM task_scans WHERE dedupe_key = $1`, dedupeKey).Scan(&existingPoints)
	if err == nil {
		return AwardResult{TaskID: input.TaskID, Stage: input.Stage, Points: existingPoints, AlreadyAwarded: true}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return AwardResult{}, fmt.Errorf("check scan idempotency: %w", err)
	}

	var cutoffAt time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT (value #>> '{}')::timestamptz
		FROM config
		WHERE key = 'scoring.cutoff_at'
		FOR SHARE`).Scan(&cutoffAt)
	if errors.Is(err, sql.ErrNoRows) {
		return AwardResult{}, ErrUnavailable
	}
	if err != nil {
		return AwardResult{}, fmt.Errorf("load scoring cutoff: %w", err)
	}
	ruleColumn := "first_rule_id"
	if input.Stage == StageComplete {
		ruleColumn = "complete_rule_id"
	}
	query := fmt.Sprintf(`
		SELECT t.active, t.opens_at, t.closes_at, t.max_per_user,
		       r.id, r.points, r.max_per_slot, r.max_per_user, r.daily_cap, r.category
		FROM physical_tasks AS t
		JOIN scoring_rules AS r ON r.id = t.%s
		WHERE t.id = $1
		FOR SHARE OF t, r`, ruleColumn)
	var active bool
	var opensAt, closesAt sql.NullTime
	var taskMaxPerUser int
	var ruleID, category string
	var points int
	var maxPerSlot, maxPerUser, dailyCap sql.NullInt64
	err = tx.QueryRowContext(ctx, query, input.TaskID).Scan(
		&active, &opensAt, &closesAt, &taskMaxPerUser,
		&ruleID, &points, &maxPerSlot, &maxPerUser, &dailyCap, &category,
	)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!active || !opensAt.Valid || !closesAt.Valid)) {
		return AwardResult{}, ErrTaskUnavailable
	}
	if err != nil {
		return AwardResult{}, fmt.Errorf("load scan task and scoring rule: %w", err)
	}
	// Read the acceptance time only after all identity, cutoff, task, and rule
	// row locks have been acquired. A request that waited across the cutoff
	// must be rejected using the time at which it became eligible to proceed.
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return AwardResult{}, fmt.Errorf("load database time for scan: %w", err)
	}
	now = now.UTC()
	if !now.Before(cutoffAt.UTC()) {
		return AwardResult{}, ErrScoringClosed
	}
	if category != "physical" || points <= 0 || taskMaxPerUser < 1 || !closesAt.Time.After(opensAt.Time) {
		return AwardResult{}, ErrTaskUnavailable
	}
	if now.Before(opensAt.Time.UTC()) || !now.Before(closesAt.Time.UTC()) {
		return AwardResult{}, ErrTaskClosed
	}
	// max_per_slot is defined for agenda slots. A physical task has no agenda
	// slot identity in this slice, so refusing that policy is safer than
	// silently treating a task ID as an agenda slot.
	if maxPerSlot.Valid {
		return AwardResult{}, ErrUnsupportedPolicy
	}

	if maxPerUser.Valid {
		var awardedCount int64
		err = tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FILTER (WHERE reverses_event_id IS NULL)
			     - COUNT(*) FILTER (WHERE reverses_event_id IS NOT NULL)
			FROM score_events
			WHERE user_id = $1 AND rule_id = $2 AND status = 'posted'`, participantID, ruleID).Scan(&awardedCount)
		if err != nil {
			return AwardResult{}, fmt.Errorf("check per-user scoring cap: %w", err)
		}
		if awardedCount >= maxPerUser.Int64 {
			return AwardResult{}, ErrCapReached
		}
	}

	if dailyCap.Valid {
		var awardedPoints int64
		err = tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(se.points), 0)
			FROM score_events AS se
			LEFT JOIN score_events AS original
			  ON original.id = se.reverses_event_id
			 AND original.user_id = se.user_id
			 AND original.rule_id = se.rule_id
			WHERE se.user_id = $1 AND se.rule_id = $2 AND se.status = 'posted'
			  AND (COALESCE(original.occurred_at, se.occurred_at) AT TIME ZONE 'Asia/Taipei')::date = ($3 AT TIME ZONE 'Asia/Taipei')::date`, participantID, ruleID, now).Scan(&awardedPoints)
		if err != nil {
			return AwardResult{}, fmt.Errorf("check daily scoring cap: %w", err)
		}
		if awardedPoints+int64(points) > dailyCap.Int64 {
			return AwardResult{}, ErrCapReached
		}
	}

	var completedCount int
	if input.Stage == StageComplete {
		err = tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM task_scans
			WHERE user_id = $1 AND task_id = $2 AND stage = 'complete'`, participantID, input.TaskID).Scan(&completedCount)
		if err != nil {
			return AwardResult{}, fmt.Errorf("check task completion cap: %w", err)
		}
		if completedCount >= taskMaxPerUser {
			return AwardResult{}, ErrCapReached
		}
	}

	scanID, err := newULID(now)
	if err != nil {
		return AwardResult{}, fmt.Errorf("create scan event ID: %w", err)
	}
	auditID, err := newULID(now)
	if err != nil {
		return AwardResult{}, fmt.Errorf("create scan audit ID: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO score_events (id, user_id, rule_id, points, ref_type, ref_id, dedupe_key, actor_id, created_at, occurred_at)
		VALUES ($1, $2, $3, $4, 'scan', $5, $6, $7, $8, $8)`,
		scanID, participantID, ruleID, points, input.TaskID, dedupeKey, input.WorkerID, now)
	if err != nil {
		return AwardResult{}, fmt.Errorf("write scan score event: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO task_scans (id, user_id, task_id, stage, points, worker_id, dedupe_key, created_at, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)`,
		scanID, participantID, input.TaskID, string(input.Stage), points, input.WorkerID, dedupeKey, now)
	if err != nil {
		return AwardResult{}, fmt.Errorf("write task scan: %w", err)
	}

	afterState, err := json.Marshal(map[string]any{
		"userId":  participantID,
		"taskId":  input.TaskID,
		"stage":   input.Stage,
		"points":  points,
		"eventId": scanID,
	})
	if err != nil {
		return AwardResult{}, fmt.Errorf("encode scan audit state: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
		VALUES ($1, $2, 'award', $3, '{}'::jsonb, $4::jsonb)`,
		auditID, input.WorkerID, "task_scan:"+scanID, string(afterState))
	if err != nil {
		return AwardResult{}, fmt.Errorf("write scan audit row: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return AwardResult{}, fmt.Errorf("commit scan award transaction: %w", err)
	}
	return AwardResult{TaskID: input.TaskID, Stage: input.Stage, Points: points}, nil
}

func newULID(now time.Time) (string, error) {
	var entropy [10]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", err
	}
	value := new(big.Int).SetUint64(uint64(now.UTC().UnixMilli()))
	value.Lsh(value, 80)
	value.Or(value, new(big.Int).SetBytes(entropy[:]))
	encoded := make([]byte, 26)
	base := big.NewInt(32)
	quotient := new(big.Int)
	remainder := new(big.Int)
	for i := len(encoded) - 1; i >= 0; i-- {
		quotient.QuoRem(value, base, remainder)
		encoded[i] = crockfordBase32[remainder.Int64()]
		value.Set(quotient)
	}
	if strings.TrimSpace(string(encoded)) == "" {
		return "", fmt.Errorf("empty ULID")
	}
	return string(encoded), nil
}
