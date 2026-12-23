package settlement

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

// The shared key is also used by the score award transaction. A settlement
// transaction takes the exclusive form so it waits for scans already in
// flight and prevents new scans from crossing the snapshot boundary.
const scoringSettlementLockKey int64 = 727241026114

const (
	levelThresholdsConfigKey = "game.level_task_thresholds"
	scoringCutoffConfigKey   = "scoring.cutoff_at"
)

type PostgresRepository struct {
	db *sql.DB
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) CreateSnapshot(ctx context.Context, actorID string, now time.Time) (Snapshot, error) {
	if r == nil || r.db == nil || strings.TrimSpace(actorID) == "" || now.IsZero() {
		return Snapshot{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Snapshot{}, fmt.Errorf("begin settlement snapshot transaction: %w", err)
	}
	defer tx.Rollback()

	if err := lockSettlement(ctx, tx); err != nil {
		return Snapshot{}, err
	}
	if err := requireAdmin(ctx, tx, actorID); err != nil {
		return Snapshot{}, err
	}
	cutoffAt, dbNow, err := loadCutoff(ctx, tx)
	if err != nil {
		return Snapshot{}, err
	}
	if dbNow.Before(cutoffAt) {
		return Snapshot{}, ErrCutoffNotReached
	}
	locked, err := lotteryLocked(ctx, tx)
	if err != nil {
		return Snapshot{}, err
	}
	if locked {
		return Snapshot{}, ErrScoringLocked
	}

	snapshot, err := createSnapshotTx(ctx, tx, actorID, now.UTC(), cutoffAt)
	if err != nil {
		return Snapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return Snapshot{}, fmt.Errorf("commit settlement snapshot transaction: %w", err)
	}
	return snapshot, nil
}

func (r *PostgresRepository) ListSnapshots(ctx context.Context, actorID string) ([]Snapshot, error) {
	if r == nil || r.db == nil || strings.TrimSpace(actorID) == "" {
		return nil, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin settlement snapshot listing: %w", err)
	}
	defer tx.Rollback()
	if err := requireAdmin(ctx, tx, actorID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, version, status, cutoff_at, score_event_count,
		       attendee_count, ticket_count, supersedes_id, created_by,
		       created_at, locked_by, locked_at
		FROM settlement_snapshots
		ORDER BY version DESC`)
	if err != nil {
		return nil, fmt.Errorf("query settlement snapshots: %w", err)
	}
	defer rows.Close()

	snapshots := make([]Snapshot, 0)
	for rows.Next() {
		var snapshot Snapshot
		var supersedesID, lockedBy sql.NullString
		var lockedAt sql.NullTime
		if err := rows.Scan(
			&snapshot.ID, &snapshot.Version, &snapshot.Status, &snapshot.CutoffAt,
			&snapshot.ScoreEventCount, &snapshot.AttendeeCount, &snapshot.TicketCount,
			&supersedesID, &snapshot.CreatedBy, &snapshot.CreatedAt, &lockedBy, &lockedAt,
		); err != nil {
			return nil, fmt.Errorf("read settlement snapshot: %w", err)
		}
		snapshot.CutoffAt = snapshot.CutoffAt.UTC()
		snapshot.CreatedAt = snapshot.CreatedAt.UTC()
		if supersedesID.Valid {
			snapshot.SupersedesID = &supersedesID.String
		}
		if lockedBy.Valid {
			snapshot.LockedBy = &lockedBy.String
		}
		if lockedAt.Valid {
			value := lockedAt.Time.UTC()
			snapshot.LockedAt = &value
		}
		snapshots = append(snapshots, snapshot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate settlement snapshots: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit settlement snapshot listing: %w", err)
	}
	return snapshots, nil
}

func (r *PostgresRepository) ListScoreEvents(ctx context.Context, actorID string, query ScoreEventQuery) (ScoreEventPage, error) {
	if r == nil || r.db == nil || strings.TrimSpace(actorID) == "" || query.Limit < 1 || query.Limit > 100 {
		return ScoreEventPage{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ScoreEventPage{}, fmt.Errorf("begin score event listing: %w", err)
	}
	defer tx.Rollback()
	if err := requireAdmin(ctx, tx, actorID); err != nil {
		return ScoreEventPage{}, err
	}
	if query.Before != "" {
		var cursorExists bool
		err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM score_events AS cursor_event
				JOIN users AS cursor_user ON cursor_user.id = cursor_event.user_id
				WHERE cursor_event.id = $1
				  AND ($2 = '' OR cursor_user.ticket_number = $2)
			)`, query.Before, query.TicketNumber).Scan(&cursorExists)
		if err != nil {
			return ScoreEventPage{}, fmt.Errorf("validate score event cursor: %w", err)
		}
		if !cursorExists {
			return ScoreEventPage{}, ErrInvalidInput
		}
	}

	conditions := []string{"TRUE"}
	args := make([]any, 0, 3)
	if query.TicketNumber != "" {
		args = append(args, query.TicketNumber)
		conditions = append(conditions, fmt.Sprintf("u.ticket_number = $%d", len(args)))
	}
	if query.Before != "" {
		args = append(args, query.Before)
		conditions = append(conditions, fmt.Sprintf(`
			(se.created_at, se.id) < (
				SELECT cursor_event.created_at, cursor_event.id
				FROM score_events AS cursor_event
				WHERE cursor_event.id = $%d
			)`, len(args)))
	}
	args = append(args, query.Limit+1)
	limitParameter := fmt.Sprintf("$%d", len(args))

	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT se.id, se.user_id, u.ticket_number, u.display_name,
		       se.rule_id, scoring_rule.label, se.points, se.status,
		       se.created_at, se.occurred_at, se.ref_type, se.ref_id,
		       se.reason, se.actor_id, se.reverses_event_id, reversal.id,
		       task_scan.task_id, physical_task.name, task_scan.stage
		FROM score_events AS se
		JOIN users AS u ON u.id = se.user_id
		JOIN scoring_rules AS scoring_rule ON scoring_rule.id = se.rule_id
		LEFT JOIN score_events AS reversal
		       ON reversal.reverses_event_id = se.id AND reversal.status = 'posted'
		LEFT JOIN task_scans AS task_scan
		       ON task_scan.id = se.id AND task_scan.user_id = se.user_id
		LEFT JOIN physical_tasks AS physical_task ON physical_task.id = task_scan.task_id
		WHERE %s
		ORDER BY se.created_at DESC, se.id DESC
		LIMIT %s`, strings.Join(conditions, " AND "), limitParameter), args...)
	if err != nil {
		return ScoreEventPage{}, fmt.Errorf("query score event listing: %w", err)
	}
	defer rows.Close()

	events := make([]ScoreEvent, 0, query.Limit+1)
	for rows.Next() {
		var event ScoreEvent
		var referenceType, referenceID, reason, actor, reversesEventID, reversedByEventID sql.NullString
		var taskID, taskTitle, stage sql.NullString
		if err := rows.Scan(
			&event.EventID, &event.ParticipantID, &event.TicketNumber, &event.DisplayName,
			&event.RuleID, &event.RuleLabel, &event.Points, &event.Status,
			&event.CreatedAt, &event.OccurredAt, &referenceType, &referenceID,
			&reason, &actor, &reversesEventID, &reversedByEventID,
			&taskID, &taskTitle, &stage,
		); err != nil {
			return ScoreEventPage{}, fmt.Errorf("read score event listing row: %w", err)
		}
		event.CreatedAt = event.CreatedAt.UTC()
		event.OccurredAt = event.OccurredAt.UTC()
		event.ReferenceType = nullableString(referenceType)
		event.ReferenceID = nullableString(referenceID)
		event.Reason = nullableString(reason)
		event.ActorID = nullableString(actor)
		event.ReversesEventID = nullableString(reversesEventID)
		event.ReversedByEventID = nullableString(reversedByEventID)
		event.TaskID = nullableString(taskID)
		event.TaskTitle = nullableString(taskTitle)
		event.Stage = nullableString(stage)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return ScoreEventPage{}, fmt.Errorf("iterate score event listing: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ScoreEventPage{}, fmt.Errorf("commit score event listing: %w", err)
	}

	page := ScoreEventPage{Events: events, NextCursor: nil}
	if len(events) > query.Limit {
		cursor := events[query.Limit-1].EventID
		page.Events = events[:query.Limit]
		page.NextCursor = &cursor
	}
	return page, nil
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func (r *PostgresRepository) ExportAttendees(ctx context.Context, actorID string) (ExportRoster, error) {
	if r == nil || r.db == nil || strings.TrimSpace(actorID) == "" {
		return ExportRoster{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return ExportRoster{}, fmt.Errorf("begin attendee export transaction: %w", err)
	}
	defer tx.Rollback()
	if err := lockSettlement(ctx, tx); err != nil {
		return ExportRoster{}, err
	}
	if err := requireAdmin(ctx, tx, actorID); err != nil {
		return ExportRoster{}, err
	}

	roster := ExportRoster{Attendees: make([]ExportAttendee, 0)}
	var lockedSnapshotID string
	err = tx.QueryRowContext(ctx, `
		SELECT snapshot_id
		FROM lottery_draw_locks
		WHERE singleton = 'lottery'
		FOR SHARE`).Scan(&lockedSnapshotID)
	if err == nil {
		var status string
		var attendeeCount int64
		err = tx.QueryRowContext(ctx, `
			SELECT id, version, status, attendee_count
			FROM settlement_snapshots
			WHERE id = $1
			FOR SHARE`, lockedSnapshotID).Scan(
			&roster.SnapshotID, &roster.SnapshotVersion, &status, &attendeeCount,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return ExportRoster{}, ErrUnavailable
		}
		if err != nil {
			return ExportRoster{}, fmt.Errorf("load locked attendee export snapshot: %w", err)
		}
		if status != "locked" {
			return ExportRoster{}, ErrUnavailable
		}
		roster.Finalized = true
		roster.Attendees, err = loadSnapshotExportAttendees(ctx, tx, lockedSnapshotID, attendeeCount)
		if err != nil {
			return ExportRoster{}, err
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		latest, snapshotErr := latestSnapshotOptional(ctx, tx)
		if snapshotErr != nil {
			return ExportRoster{}, snapshotErr
		}
		if latest != nil {
			if latest.Status != "ready" {
				return ExportRoster{}, ErrUnavailable
			}
			current, currentErr := snapshotCurrentForExport(ctx, tx, *latest)
			if currentErr != nil {
				return ExportRoster{}, currentErr
			}
			if current {
				roster.SnapshotID = latest.ID
				roster.SnapshotVersion = latest.Version
				roster.Finalized = true
				roster.Attendees, err = loadSnapshotExportAttendees(ctx, tx, latest.ID, latest.AttendeeCount)
				if err != nil {
					return ExportRoster{}, err
				}
			}
		}
		if !roster.Finalized {
			roster.Attendees, err = loadCurrentExportAttendees(ctx, tx)
			if err != nil {
				return ExportRoster{}, err
			}
		}
	} else {
		return ExportRoster{}, fmt.Errorf("load lottery export lock: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return ExportRoster{}, fmt.Errorf("commit attendee export transaction: %w", err)
	}
	return roster, nil
}

func snapshotCurrentForExport(ctx context.Context, tx *sql.Tx, snapshot Snapshot) (bool, error) {
	cutoffAt, dbNow, err := loadCutoff(ctx, tx)
	if errors.Is(err, ErrUnavailable) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if dbNow.Before(cutoffAt) || !snapshot.CutoffAt.Equal(cutoffAt) {
		return false, nil
	}
	thresholds, err := loadLevelThresholds(ctx, tx)
	if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrLedgerInvalid) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	fingerprint, err := settlementSourceFingerprint(ctx, tx, cutoffAt, thresholds)
	if err != nil {
		return false, err
	}
	return snapshot.SourceFingerprint == fingerprint, nil
}

func loadSnapshotExportAttendees(ctx context.Context, tx *sql.Tx, snapshotID string, expectedCount int64) ([]ExportAttendee, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT u.display_name, b.token, su.level,
		       b.level_final, b.qxp_final, su.qxp
		FROM settlement_snapshot_users AS su
		JOIN users AS u ON u.id = su.user_id
		JOIN badges AS b ON b.user_id = su.user_id
		WHERE su.snapshot_id = $1
		ORDER BY u.id`, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("query snapshot attendee export: %w", err)
	}
	defer rows.Close()

	attendees := make([]ExportAttendee, 0)
	for rows.Next() {
		var attendee ExportAttendee
		var badgeLevel sql.NullString
		var badgeQXP sql.NullInt64
		var qxp int64
		if err := rows.Scan(
			&attendee.DisplayName, &attendee.Token, &attendee.Level,
			&badgeLevel, &badgeQXP, &qxp,
		); err != nil {
			return nil, fmt.Errorf("read snapshot attendee export: %w", err)
		}
		if !badgeLevel.Valid || !badgeQXP.Valid || badgeLevel.String != attendee.Level || badgeQXP.Int64 != qxp {
			return nil, ErrUnavailable
		}
		accessories, err := accessoryCount(attendee.Level)
		if err != nil {
			return nil, err
		}
		attendee.AccessoryCount = &accessories
		attendees = append(attendees, attendee)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate snapshot attendee export: %w", err)
	}
	if int64(len(attendees)) != expectedCount {
		return nil, ErrUnavailable
	}
	return attendees, nil
}

func loadCurrentExportAttendees(ctx context.Context, tx *sql.Tx) ([]ExportAttendee, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT u.display_name, b.token
		FROM users AS u
		LEFT JOIN badges AS b ON b.user_id = u.id
		WHERE u.role = 'attendee' AND u.status = 'active'
		ORDER BY u.id`)
	if err != nil {
		return nil, fmt.Errorf("query current attendee export: %w", err)
	}
	defer rows.Close()

	attendees := make([]ExportAttendee, 0)
	for rows.Next() {
		var attendee ExportAttendee
		var token sql.NullString
		if err := rows.Scan(&attendee.DisplayName, &token); err != nil {
			return nil, fmt.Errorf("read current attendee export: %w", err)
		}
		if !token.Valid || token.String == "" {
			return nil, ErrUnavailable
		}
		attendee.Token = token.String
		attendees = append(attendees, attendee)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate current attendee export: %w", err)
	}
	return attendees, nil
}

func accessoryCount(level string) (int, error) {
	switch level {
	case "Q":
		return 0, nil
	case "S":
		return 1, nil
	case "SS":
		return 2, nil
	case "SSS":
		return 3, nil
	default:
		return 0, ErrLedgerInvalid
	}
}

func (r *PostgresRepository) ReverseEvent(ctx context.Context, actorID, eventID, reason string, now time.Time) (Reversal, error) {
	if r == nil || r.db == nil || strings.TrimSpace(actorID) == "" || strings.TrimSpace(eventID) == "" || now.IsZero() {
		return Reversal{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Reversal{}, fmt.Errorf("begin score reversal transaction: %w", err)
	}
	defer tx.Rollback()

	if err := lockSettlement(ctx, tx); err != nil {
		return Reversal{}, err
	}
	if err := requireAdmin(ctx, tx, actorID); err != nil {
		return Reversal{}, err
	}
	cutoffAt, dbNow, err := loadCutoff(ctx, tx)
	if err != nil {
		return Reversal{}, err
	}
	if dbNow.Before(cutoffAt) {
		return Reversal{}, ErrCutoffNotReached
	}
	locked, err := lotteryLocked(ctx, tx)
	if err != nil {
		return Reversal{}, err
	}
	if locked {
		return Reversal{}, ErrScoringLocked
	}
	if err := requireInitialSnapshot(ctx, tx); err != nil {
		return Reversal{}, err
	}

	var participantID, ruleID, eventStatus string
	var originalPoints int
	var originalOccurredAt time.Time
	var originalReversalID sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, rule_id, points, status, occurred_at, reverses_event_id
		FROM score_events
		WHERE id = $1
		FOR UPDATE`, eventID).Scan(
		&participantID, &ruleID, &originalPoints, &eventStatus, &originalOccurredAt, &originalReversalID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Reversal{}, ErrEventNotReversible
	}
	if err != nil {
		return Reversal{}, fmt.Errorf("load original score event: %w", err)
	}
	if eventStatus != "posted" || originalReversalID.Valid || originalPoints <= 0 || !originalOccurredAt.Before(cutoffAt) {
		return Reversal{}, ErrEventNotReversible
	}

	var existing Reversal
	err = tx.QueryRowContext(ctx, `
		SELECT id, user_id, points, COALESCE(reason, ''), created_at
		FROM score_events
		WHERE reverses_event_id = $1`, eventID).Scan(
		&existing.EventID, &existing.ParticipantID, &existing.Points, &existing.Reason, &existing.CreatedAt,
	)
	if err == nil {
		snapshot, snapshotErr := createSnapshotTx(ctx, tx, actorID, now.UTC(), cutoffAt)
		if snapshotErr != nil {
			return Reversal{}, snapshotErr
		}
		existing.OriginalEventID = eventID
		existing.CreatedAt = existing.CreatedAt.UTC()
		existing.AlreadyReversed = true
		existing.Snapshot = snapshot
		if err := tx.Commit(); err != nil {
			return Reversal{}, fmt.Errorf("commit idempotent reversal read: %w", err)
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Reversal{}, fmt.Errorf("check existing score reversal: %w", err)
	}

	reversalID, err := newULID(now.UTC())
	if err != nil {
		return Reversal{}, fmt.Errorf("create reversal event ID: %w", err)
	}
	auditID, err := newULID(now.UTC())
	if err != nil {
		return Reversal{}, fmt.Errorf("create reversal audit ID: %w", err)
	}
	points := -originalPoints
	var createdAt time.Time
	err = tx.QueryRowContext(ctx, `
		INSERT INTO score_events
		    (id, user_id, rule_id, points, ref_type, ref_id, dedupe_key,
		     reason, actor_id, reverses_event_id)
		VALUES ($1, $2, $3, $4, 'reversal', $5, $6, $7, $8, $9)
		RETURNING created_at`,
		reversalID, participantID, ruleID, points, eventID, "reversal:"+eventID, reason, actorID, eventID,
	).Scan(&createdAt)
	if err != nil {
		return Reversal{}, fmt.Errorf("append score reversal: %w", err)
	}

	beforeState, err := json.Marshal(map[string]any{
		"eventId": eventID,
		"userId":  participantID,
		"points":  originalPoints,
	})
	if err != nil {
		return Reversal{}, fmt.Errorf("encode score reversal before state: %w", err)
	}
	afterState, err := json.Marshal(map[string]any{
		"eventId":         reversalID,
		"originalEventId": eventID,
		"userId":          participantID,
		"points":          points,
		"reason":          reason,
	})
	if err != nil {
		return Reversal{}, fmt.Errorf("encode score reversal after state: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
		VALUES ($1, $2, 'reverse_score_event', $3, $4::jsonb, $5::jsonb)`,
		auditID, actorID, "score_event:"+eventID, string(beforeState), string(afterState))
	if err != nil {
		return Reversal{}, fmt.Errorf("write score reversal audit row: %w", err)
	}

	snapshot, err := createSnapshotTx(ctx, tx, actorID, now.UTC(), cutoffAt)
	if err != nil {
		return Reversal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Reversal{}, fmt.Errorf("commit score reversal transaction: %w", err)
	}
	return Reversal{
		EventID:         reversalID,
		OriginalEventID: eventID,
		ParticipantID:   participantID,
		Points:          points,
		Reason:          reason,
		CreatedAt:       createdAt.UTC(),
		Snapshot:        snapshot,
	}, nil
}

func (r *PostgresRepository) BackfillScan(ctx context.Context, actorID string, input BackfillInput, now time.Time) (Backfill, error) {
	if r == nil || r.db == nil || strings.TrimSpace(actorID) == "" || input.ParticipantID == "" ||
		input.TaskID == "" || input.OccurredAt.IsZero() || now.IsZero() {
		return Backfill{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Backfill{}, fmt.Errorf("begin physical task backfill transaction: %w", err)
	}
	defer tx.Rollback()
	if err := lockSettlement(ctx, tx); err != nil {
		return Backfill{}, err
	}
	if err := requireAdmin(ctx, tx, actorID); err != nil {
		return Backfill{}, err
	}
	cutoffAt, dbNow, err := loadCutoff(ctx, tx)
	if err != nil {
		return Backfill{}, err
	}
	if dbNow.Before(cutoffAt) {
		return Backfill{}, ErrCutoffNotReached
	}
	locked, err := lotteryLocked(ctx, tx)
	if err != nil {
		return Backfill{}, err
	}
	if locked {
		return Backfill{}, ErrScoringLocked
	}
	if err := requireInitialSnapshot(ctx, tx); err != nil {
		return Backfill{}, err
	}

	var participantRole, participantStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT role, status
		FROM users
		WHERE id = $1
		FOR UPDATE`, input.ParticipantID).Scan(&participantRole, &participantStatus)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (participantRole != "attendee" || participantStatus != "active")) {
		return Backfill{}, ErrBackfillNotEligible
	}
	if err != nil {
		return Backfill{}, fmt.Errorf("lock backfill participant: %w", err)
	}

	ruleColumn := "first_rule_id"
	if input.Stage == "complete" {
		ruleColumn = "complete_rule_id"
	} else if input.Stage != "first" {
		return Backfill{}, ErrBackfillNotEligible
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
		return Backfill{}, ErrBackfillNotEligible
	}
	if err != nil {
		return Backfill{}, fmt.Errorf("load backfill task and scoring rule: %w", err)
	}
	if category != "physical" || points <= 0 || taskMaxPerUser < 1 || !closesAt.Time.After(opensAt.Time) || maxPerSlot.Valid {
		return Backfill{}, ErrBackfillNotEligible
	}

	var recordNow time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&recordNow); err != nil {
		return Backfill{}, fmt.Errorf("load database time for physical task backfill: %w", err)
	}
	recordNow = recordNow.UTC()
	if recordNow.Before(cutoffAt) {
		return Backfill{}, ErrCutoffNotReached
	}
	occurredAt := input.OccurredAt.UTC()
	if !occurredAt.Before(cutoffAt) || occurredAt.Before(opensAt.Time.UTC()) || !occurredAt.Before(closesAt.Time.UTC()) {
		return Backfill{}, ErrBackfillNotEligible
	}

	baseDedupeKey := fmt.Sprintf("scan:%s:%s:%s", input.TaskID, input.Stage, input.ParticipantID)
	var activeScanExists bool
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM task_scans AS ts
			JOIN score_events AS se ON se.id = ts.id AND se.user_id = ts.user_id
			WHERE ts.user_id = $1 AND ts.task_id = $2 AND ts.stage = $3
			  AND se.status = 'posted'
			  AND NOT EXISTS (
			      SELECT 1 FROM score_events AS reversal
			      WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
			  )
		)`, input.ParticipantID, input.TaskID, input.Stage).Scan(&activeScanExists)
	if err != nil {
		return Backfill{}, fmt.Errorf("check physical task backfill idempotency: %w", err)
	}
	if activeScanExists {
		return Backfill{}, ErrBackfillDuplicate
	}

	if maxPerUser.Valid {
		var awardedCount int64
		err = tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FILTER (WHERE reverses_event_id IS NULL)
			     - COUNT(*) FILTER (WHERE reverses_event_id IS NOT NULL)
			FROM score_events
			WHERE user_id = $1 AND rule_id = $2 AND status = 'posted'`, input.ParticipantID, ruleID).Scan(&awardedCount)
		if err != nil {
			return Backfill{}, fmt.Errorf("check backfill per-user scoring cap: %w", err)
		}
		if awardedCount >= maxPerUser.Int64 {
			return Backfill{}, ErrBackfillNotEligible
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
			  AND (COALESCE(original.occurred_at, se.occurred_at) AT TIME ZONE 'Asia/Taipei')::date = ($3 AT TIME ZONE 'Asia/Taipei')::date`,
			input.ParticipantID, ruleID, occurredAt).Scan(&awardedPoints)
		if err != nil {
			return Backfill{}, fmt.Errorf("check backfill daily scoring cap: %w", err)
		}
		if awardedPoints+int64(points) > dailyCap.Int64 {
			return Backfill{}, ErrBackfillNotEligible
		}
	}
	if input.Stage == "complete" {
		var completedCount int
		err = tx.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM task_scans AS ts
			JOIN score_events AS se ON se.id = ts.id AND se.user_id = ts.user_id
			WHERE ts.user_id = $1 AND ts.task_id = $2 AND ts.stage = 'complete'
			  AND se.status = 'posted'
			  AND NOT EXISTS (
			      SELECT 1 FROM score_events AS reversal
			      WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
			  )`, input.ParticipantID, input.TaskID).Scan(&completedCount)
		if err != nil {
			return Backfill{}, fmt.Errorf("check backfill task completion cap: %w", err)
		}
		if completedCount >= taskMaxPerUser {
			return Backfill{}, ErrBackfillNotEligible
		}
	}

	var createdAt time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&createdAt); err != nil {
		return Backfill{}, fmt.Errorf("load backfill recording time: %w", err)
	}
	createdAt = createdAt.UTC()
	if createdAt.Before(cutoffAt) {
		return Backfill{}, ErrCutoffNotReached
	}
	eventID, err := newULID(createdAt)
	if err != nil {
		return Backfill{}, fmt.Errorf("create backfill event ID: %w", err)
	}
	// Preserve the original dedupe key for the first scan. If that scan was
	// reversed, give the corrected replacement its own immutable ledger key.
	// Retries still find the active scan above and cannot award it twice.
	dedupeKey := baseDedupeKey
	var priorScanExists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM task_scans WHERE dedupe_key = $1)`,
		baseDedupeKey).Scan(&priorScanExists); err != nil {
		return Backfill{}, fmt.Errorf("check prior physical task backfill: %w", err)
	}
	if priorScanExists {
		dedupeKey += ":revision:" + eventID
	}
	auditID, err := newULID(createdAt)
	if err != nil {
		return Backfill{}, fmt.Errorf("create backfill audit ID: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO score_events
		    (id, user_id, rule_id, points, ref_type, ref_id, dedupe_key,
		     reason, actor_id, created_at, occurred_at)
		VALUES ($1, $2, $3, $4, 'manual_backfill', $5, $6, $7, $8, $9, $10)`,
		eventID, input.ParticipantID, ruleID, points, input.TaskID, dedupeKey,
		input.Reason, actorID, createdAt, occurredAt)
	if err != nil {
		return Backfill{}, fmt.Errorf("append physical task backfill score event: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO task_scans
		    (id, user_id, task_id, stage, points, worker_id, dedupe_key, created_at, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		eventID, input.ParticipantID, input.TaskID, input.Stage, points, actorID, dedupeKey, createdAt, occurredAt)
	if err != nil {
		return Backfill{}, fmt.Errorf("write physical task backfill scan: %w", err)
	}
	afterState, err := json.Marshal(map[string]any{
		"eventId":       eventID,
		"participantId": input.ParticipantID,
		"taskId":        input.TaskID,
		"stage":         input.Stage,
		"points":        points,
		"occurredAt":    occurredAt,
		"createdAt":     createdAt,
		"reason":        input.Reason,
		"evidenceRef":   input.EvidenceRef,
	})
	if err != nil {
		return Backfill{}, fmt.Errorf("encode physical task backfill audit state: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
		VALUES ($1, $2, 'backfill_task_scan', $3, '{}'::jsonb, $4::jsonb)`,
		auditID, actorID, "task_scan:"+eventID, string(afterState)); err != nil {
		return Backfill{}, fmt.Errorf("write physical task backfill audit row: %w", err)
	}
	snapshot, err := createSnapshotTx(ctx, tx, actorID, createdAt, cutoffAt)
	if err != nil {
		return Backfill{}, err
	}
	if err := tx.Commit(); err != nil {
		return Backfill{}, fmt.Errorf("commit physical task backfill transaction: %w", err)
	}
	return Backfill{
		EventID: eventID, ParticipantID: input.ParticipantID, TaskID: input.TaskID,
		Stage: input.Stage, Points: points, OccurredAt: occurredAt, CreatedAt: createdAt,
		Reason: input.Reason, EvidenceRef: input.EvidenceRef, Snapshot: snapshot,
	}, nil
}

func (r *PostgresRepository) LockLottery(ctx context.Context, actorID, snapshotID string, now time.Time) (LotteryLock, error) {
	if r == nil || r.db == nil || strings.TrimSpace(actorID) == "" || strings.TrimSpace(snapshotID) == "" || now.IsZero() {
		return LotteryLock{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return LotteryLock{}, fmt.Errorf("begin lottery lock transaction: %w", err)
	}
	defer tx.Rollback()

	if err := lockSettlement(ctx, tx); err != nil {
		return LotteryLock{}, err
	}
	if err := requireAdmin(ctx, tx, actorID); err != nil {
		return LotteryLock{}, err
	}
	cutoffAt, dbNow, err := loadCutoff(ctx, tx)
	if err != nil {
		return LotteryLock{}, err
	}
	if dbNow.Before(cutoffAt) {
		return LotteryLock{}, ErrCutoffNotReached
	}
	locked, err := lotteryLocked(ctx, tx)
	if err != nil {
		return LotteryLock{}, err
	}
	if locked {
		return LotteryLock{}, ErrLotteryAlreadyStarted
	}
	thresholds, err := loadLevelThresholds(ctx, tx)
	if err != nil {
		return LotteryLock{}, err
	}
	fingerprint, err := settlementSourceFingerprint(ctx, tx, cutoffAt, thresholds)
	if err != nil {
		return LotteryLock{}, err
	}

	var status, snapshotFingerprint string
	var snapshotCutoff time.Time
	var attendeeCount, ticketCount int64
	err = tx.QueryRowContext(ctx, `
		SELECT status, cutoff_at, attendee_count, ticket_count, source_fingerprint
		FROM settlement_snapshots
		WHERE id = $1
		FOR UPDATE`, snapshotID).Scan(&status, &snapshotCutoff, &attendeeCount, &ticketCount, &snapshotFingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		return LotteryLock{}, ErrSnapshotNotFound
	}
	if err != nil {
		return LotteryLock{}, fmt.Errorf("load lottery snapshot: %w", err)
	}
	if status != "ready" || !snapshotCutoff.Equal(cutoffAt) {
		return LotteryLock{}, ErrSnapshotNotFound
	}
	if snapshotFingerprint != fingerprint {
		return LotteryLock{}, ErrSnapshotStale
	}
	if _, err := syncSnapshotBadgeFinals(ctx, tx, snapshotID, attendeeCount); err != nil {
		return LotteryLock{}, err
	}

	var lockedAt time.Time
	err = tx.QueryRowContext(ctx, `
		UPDATE settlement_snapshots
		SET status = 'locked', locked_by = $2, locked_at = clock_timestamp()
		WHERE id = $1 AND status = 'ready'
		RETURNING locked_at`, snapshotID, actorID).Scan(&lockedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return LotteryLock{}, ErrSnapshotNotFound
	}
	if err != nil {
		return LotteryLock{}, fmt.Errorf("mark lottery snapshot locked: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO lottery_snapshot_tickets (snapshot_id, user_id, ticket_number)
		SELECT su.snapshot_id, su.user_id, ticket.ticket_number
		FROM settlement_snapshot_users AS su
		CROSS JOIN LATERAL generate_series(1::bigint, su.lottery_ticket_count) AS ticket(ticket_number)
		WHERE su.snapshot_id = $1`, snapshotID)
	if err != nil {
		return LotteryLock{}, fmt.Errorf("materialize lottery ticket roster: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO lottery_draw_locks (singleton, snapshot_id, locked_by, locked_at)
		VALUES ('lottery', $1, $2, $3)`, snapshotID, actorID, lockedAt)
	if err != nil {
		return LotteryLock{}, fmt.Errorf("write lottery draw lock: %w", err)
	}
	auditID, err := newULID(now.UTC())
	if err != nil {
		return LotteryLock{}, fmt.Errorf("create lottery lock audit ID: %w", err)
	}
	afterState, err := json.Marshal(map[string]any{
		"snapshotId":  snapshotID,
		"ticketCount": ticketCount,
		"lockedAt":    lockedAt.UTC(),
	})
	if err != nil {
		return LotteryLock{}, fmt.Errorf("encode lottery lock audit state: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
		VALUES ($1, $2, 'start_lottery', $3, '{}'::jsonb, $4::jsonb)`,
		auditID, actorID, "settlement_snapshot:"+snapshotID, string(afterState))
	if err != nil {
		return LotteryLock{}, fmt.Errorf("write lottery lock audit row: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return LotteryLock{}, fmt.Errorf("commit lottery lock transaction: %w", err)
	}
	return LotteryLock{
		SnapshotID:  snapshotID,
		LockedBy:    actorID,
		LockedAt:    lockedAt.UTC(),
		TicketCount: ticketCount,
	}, nil
}

func lockSettlement(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, scoringSettlementLockKey); err != nil {
		return fmt.Errorf("lock settlement and scoring boundary: %w", err)
	}
	return nil
}

func requireAdmin(ctx context.Context, tx *sql.Tx, actorID string) error {
	var role, status string
	err := tx.QueryRowContext(ctx, `
		SELECT CASE WHEN cardinality(teams) > 0 THEN 'admin' ELSE role END, status
		FROM users
		WHERE id = $1
		FOR SHARE`, actorID).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (role != "admin" || status != "active")) {
		return ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("verify settlement administrator: %w", err)
	}
	return nil
}

func loadCutoff(ctx context.Context, tx *sql.Tx) (time.Time, time.Time, error) {
	var cutoffAt, dbNow time.Time
	err := tx.QueryRowContext(ctx, `
		SELECT (value #>> '{}')::timestamptz, clock_timestamp()
		FROM config
		WHERE key = $1
		FOR SHARE`, scoringCutoffConfigKey).Scan(&cutoffAt, &dbNow)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, time.Time{}, ErrUnavailable
	}
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("load settlement cutoff: %w", err)
	}
	return cutoffAt.UTC(), dbNow.UTC(), nil
}

func lotteryLocked(ctx context.Context, tx *sql.Tx) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM lottery_draw_locks WHERE singleton = 'lottery'
		)`).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check lottery draw lock: %w", err)
	}
	return exists, nil
}

func requireInitialSnapshot(ctx context.Context, tx *sql.Tx) error {
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM settlement_snapshots)`).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check initial settlement snapshot: %w", err)
	}
	if !exists {
		return ErrInitialSnapshot
	}
	return nil
}

func createSnapshotTx(ctx context.Context, tx *sql.Tx, actorID string, now, cutoffAt time.Time) (Snapshot, error) {
	thresholds, err := loadLevelThresholds(ctx, tx)
	if err != nil {
		return Snapshot{}, err
	}
	fingerprint, err := settlementSourceFingerprint(ctx, tx, cutoffAt, thresholds)
	if err != nil {
		return Snapshot{}, err
	}
	var invalidLedger bool
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT u.id
			FROM users AS u
			LEFT JOIN score_events AS se
			  ON se.user_id = u.id AND se.status = 'posted'
			WHERE u.role = 'attendee' AND u.status = 'active'
			GROUP BY u.id
			HAVING COALESCE(SUM(se.points), 0) < 0
		)`).Scan(&invalidLedger)
	if err != nil {
		return Snapshot{}, fmt.Errorf("validate settlement ledger: %w", err)
	}
	if invalidLedger {
		return Snapshot{}, ErrLedgerInvalid
	}

	var eventCount int64
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM score_events WHERE status = 'posted'`).Scan(&eventCount); err != nil {
		return Snapshot{}, fmt.Errorf("count posted score events: %w", err)
	}
	latest, err := latestSnapshotOptional(ctx, tx)
	if err != nil {
		return Snapshot{}, err
	}
	if latest != nil {
		if !latest.CutoffAt.Equal(cutoffAt) {
			return Snapshot{}, ErrLedgerInvalid
		}
		if latest.Status == "ready" && latest.ScoreEventCount == eventCount && latest.SourceFingerprint == fingerprint {
			if _, err := syncSnapshotBadgeFinals(ctx, tx, latest.ID, latest.AttendeeCount); err != nil {
				return Snapshot{}, err
			}
			return *latest, nil
		}
		if latest.Status != "ready" {
			return Snapshot{}, ErrScoringLocked
		}
	}

	id, err := newULID(now)
	if err != nil {
		return Snapshot{}, fmt.Errorf("create settlement snapshot ID: %w", err)
	}
	var supersedesID any
	if latest != nil {
		supersedesID = latest.ID
	}
	var snapshot Snapshot
	err = tx.QueryRowContext(ctx, `
		INSERT INTO settlement_snapshots (id, cutoff_at, score_event_count, source_fingerprint, supersedes_id, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, version, status, cutoff_at, score_event_count, created_by, created_at`,
		id, cutoffAt, eventCount, fingerprint, supersedesID, actorID).Scan(
		&snapshot.ID, &snapshot.Version, &snapshot.Status, &snapshot.CutoffAt,
		&snapshot.ScoreEventCount, &snapshot.CreatedBy, &snapshot.CreatedAt,
	)
	if err != nil {
		return Snapshot{}, fmt.Errorf("insert settlement snapshot: %w", err)
	}

	var attendeeCount, ticketCount int64
	_, err = tx.ExecContext(ctx, `
		WITH task_counts AS (
			SELECT ts.user_id, COUNT(DISTINCT ts.task_id)::integer AS task_count
			FROM task_scans AS ts
			JOIN score_events AS se ON se.id = ts.id AND se.user_id = ts.user_id
			WHERE ts.stage = 'complete'
			  AND se.status = 'posted'
			  AND se.points > 0
			  AND ts.occurred_at < $2
			  AND se.occurred_at < $2
			  AND NOT EXISTS (
			      SELECT 1 FROM score_events AS reversal
			      WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
			  )
			GROUP BY ts.user_id
		), question_counts AS (
			SELECT se.user_id, COUNT(*)::integer AS question_count
			FROM score_events AS se
			WHERE se.rule_id = 'ask_question'
			  AND se.points > 0
			  AND se.status = 'posted'
			  AND se.reverses_event_id IS NULL
			  AND se.occurred_at < $2
			  AND NOT EXISTS (
			      SELECT 1 FROM score_events AS reversal
			      WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
			  )
			GROUP BY se.user_id
		), user_scores AS (
			SELECT u.id AS user_id,
			       COALESCE(SUM(se.points), 0)::bigint AS qxp,
			       (COALESCE(tc.task_count, 0) + COALESCE(qc.question_count, 0))::integer
			           AS qualifying_activity_count
			FROM users AS u
			LEFT JOIN score_events AS se
			  ON se.user_id = u.id AND se.status = 'posted'
			 AND (se.occurred_at < $2 OR se.reverses_event_id IS NOT NULL)
			LEFT JOIN task_counts AS tc ON tc.user_id = u.id
			LEFT JOIN question_counts AS qc ON qc.user_id = u.id
			WHERE u.role = 'attendee' AND u.status = 'active'
			GROUP BY u.id, tc.task_count, qc.question_count
		), classified AS (
			SELECT user_id, qxp, qualifying_activity_count,
			       -- 2026-12-02 rule, the same as checkins/lottery.go and profile/service.go: level by QXP
			       -- (Q 0, S 200, SS 600, SSS 1200), tickets = floor(QXP / 50) + level bonus (1/3/5/7).
			       CASE
			         WHEN qxp >= 1200 THEN 'SSS'
			         WHEN qxp >= 600 THEN 'SS'
			         WHEN qxp >= 200 THEN 'S'
			         ELSE 'Q'
			       END AS level,
			       (FLOOR(GREATEST(qxp, 0)::numeric / 50)::bigint
			         + CASE WHEN qxp >= 1200 THEN 7 WHEN qxp >= 600 THEN 5 WHEN qxp >= 200 THEN 3 ELSE 1 END)
			           AS lottery_ticket_count
			FROM user_scores
		)
		INSERT INTO settlement_snapshot_users
		    (snapshot_id, user_id, qxp, qualifying_activity_count, level, lottery_ticket_count)
		SELECT $1, user_id, qxp, qualifying_activity_count, level, lottery_ticket_count
		FROM classified`,
		snapshot.ID, cutoffAt.UTC())
	if err != nil {
		return Snapshot{}, fmt.Errorf("write settlement user rows: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(lottery_ticket_count), 0)
		FROM settlement_snapshot_users WHERE snapshot_id = $1`, snapshot.ID).Scan(&attendeeCount, &ticketCount); err != nil {
		return Snapshot{}, fmt.Errorf("summarize settlement snapshot: %w", err)
	}
	badgeRecordsUpdated, err := syncSnapshotBadgeFinals(ctx, tx, snapshot.ID, attendeeCount)
	if err != nil {
		return Snapshot{}, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE settlement_snapshots
		SET attendee_count = $2, ticket_count = $3
		WHERE id = $1`, snapshot.ID, attendeeCount, ticketCount)
	if err != nil {
		return Snapshot{}, fmt.Errorf("update settlement snapshot totals: %w", err)
	}
	snapshot.AttendeeCount = attendeeCount
	snapshot.TicketCount = ticketCount
	auditID, err := newULID(now)
	if err != nil {
		return Snapshot{}, fmt.Errorf("create settlement audit ID: %w", err)
	}
	afterState, err := json.Marshal(map[string]any{
		"snapshotId":          snapshot.ID,
		"version":             snapshot.Version,
		"cutoffAt":            snapshot.CutoffAt.UTC(),
		"scoreEventCount":     snapshot.ScoreEventCount,
		"attendeeCount":       attendeeCount,
		"ticketCount":         ticketCount,
		"badgeRecordsUpdated": badgeRecordsUpdated,
	})
	if err != nil {
		return Snapshot{}, fmt.Errorf("encode settlement audit state: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
		VALUES ($1, $2, 'create_settlement_snapshot', $3, '{}'::jsonb, $4::jsonb)`,
		auditID, actorID, "settlement_snapshot:"+snapshot.ID, string(afterState))
	if err != nil {
		return Snapshot{}, fmt.Errorf("write settlement audit row: %w", err)
	}
	if latest != nil {
		snapshot.SupersedesID = &latest.ID
	}
	snapshot.CutoffAt = snapshot.CutoffAt.UTC()
	snapshot.CreatedAt = snapshot.CreatedAt.UTC()
	return snapshot, nil
}

func syncSnapshotBadgeFinals(ctx context.Context, tx *sql.Tx, snapshotID string, expectedCount int64) (int64, error) {
	result, err := tx.ExecContext(ctx, `
		UPDATE badges AS b
		SET level_final = su.level, qxp_final = su.qxp
		FROM settlement_snapshot_users AS su
		WHERE su.snapshot_id = $1 AND su.user_id = b.user_id`, snapshotID)
	if err != nil {
		return 0, fmt.Errorf("update final NFC badge fields: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count updated NFC badge fields: %w", err)
	}
	if updated != expectedCount {
		return 0, ErrUnavailable
	}
	return updated, nil
}

type levelThresholds struct {
	S   int `json:"S"`
	SS  int `json:"SS"`
	SSS int `json:"SSS"`
}

func loadLevelThresholds(ctx context.Context, tx *sql.Tx) (levelThresholds, error) {
	var encoded []byte
	err := tx.QueryRowContext(ctx, `
		SELECT value FROM config WHERE key = $1 FOR SHARE`, levelThresholdsConfigKey).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return levelThresholds{}, ErrUnavailable
	}
	if err != nil {
		return levelThresholds{}, fmt.Errorf("load game level thresholds: %w", err)
	}
	var thresholds levelThresholds
	if err := json.Unmarshal(encoded, &thresholds); err != nil || thresholds.S <= 0 || thresholds.SS <= thresholds.S || thresholds.SSS <= thresholds.SS {
		return levelThresholds{}, ErrLedgerInvalid
	}
	return thresholds, nil
}

func settlementSourceFingerprint(ctx context.Context, tx *sql.Tx, cutoffAt time.Time, thresholds levelThresholds) (string, error) {
	var fingerprint string
	err := tx.QueryRowContext(ctx, `
		SELECT md5(jsonb_build_object(
			'cutoffAt', to_char($1::timestamptz AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US'),
			'thresholds', jsonb_build_object('S', $2::integer, 'SS', $3::integer, 'SSS', $4::integer),
			'users', COALESCE((
				SELECT jsonb_agg(jsonb_build_array(u.id, u.role, u.status) ORDER BY u.id)
				FROM users AS u
			), '[]'::jsonb),
			'scoreEvents', COALESCE((
				SELECT jsonb_agg(jsonb_build_array(se.id, se.user_id, se.rule_id, se.points,
					se.status, se.reverses_event_id,
					to_char(se.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US'),
					to_char(se.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US')) ORDER BY se.id)
				FROM score_events AS se
			), '[]'::jsonb),
			'taskScans', COALESCE((
				SELECT jsonb_agg(jsonb_build_array(ts.id, ts.user_id, ts.task_id, ts.stage,
					ts.points, to_char(ts.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US'),
					to_char(ts.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US')) ORDER BY ts.id)
				FROM task_scans AS ts
			), '[]'::jsonb),
			'physicalTasks', COALESCE((
				SELECT jsonb_agg(jsonb_build_array(pt.id, pt.active, pt.is_outdoor_gate,
					pt.first_rule_id, pt.complete_rule_id) ORDER BY pt.id)
				FROM physical_tasks AS pt
			), '[]'::jsonb),
			'scoringRules', COALESCE((
				SELECT jsonb_agg(jsonb_build_array(sr.id, sr.category, sr.points) ORDER BY sr.id)
				FROM scoring_rules AS sr
			), '[]'::jsonb)
		)::text)`, cutoffAt, thresholds.S, thresholds.SS, thresholds.SSS).Scan(&fingerprint)
	if err != nil {
		return "", fmt.Errorf("fingerprint settlement source data: %w", err)
	}
	return fingerprint, nil
}

func latestSnapshot(ctx context.Context, tx *sql.Tx) (Snapshot, error) {
	snapshot, err := latestSnapshotOptional(ctx, tx)
	if err != nil {
		return Snapshot{}, err
	}
	if snapshot == nil {
		return Snapshot{}, ErrInitialSnapshot
	}
	return *snapshot, nil
}

func latestSnapshotOptional(ctx context.Context, tx *sql.Tx) (*Snapshot, error) {
	var snapshot Snapshot
	var supersedesID, lockedBy sql.NullString
	var lockedAt sql.NullTime
	err := tx.QueryRowContext(ctx, `
		SELECT id, version, status, cutoff_at, score_event_count, source_fingerprint,
		       attendee_count, ticket_count, supersedes_id, created_by,
		       created_at, locked_by, locked_at
		FROM settlement_snapshots
		ORDER BY version DESC
		LIMIT 1
		FOR UPDATE`).Scan(
		&snapshot.ID, &snapshot.Version, &snapshot.Status, &snapshot.CutoffAt,
		&snapshot.ScoreEventCount, &snapshot.SourceFingerprint, &snapshot.AttendeeCount, &snapshot.TicketCount,
		&supersedesID, &snapshot.CreatedBy, &snapshot.CreatedAt, &lockedBy, &lockedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load latest settlement snapshot: %w", err)
	}
	if supersedesID.Valid {
		snapshot.SupersedesID = &supersedesID.String
	}
	if lockedBy.Valid {
		snapshot.LockedBy = &lockedBy.String
	}
	if lockedAt.Valid {
		value := lockedAt.Time.UTC()
		snapshot.LockedAt = &value
	}
	snapshot.CutoffAt = snapshot.CutoffAt.UTC()
	snapshot.CreatedAt = snapshot.CreatedAt.UTC()
	return &snapshot, nil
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
	quotient, remainder := new(big.Int), new(big.Int)
	for i := len(encoded) - 1; i >= 0; i-- {
		quotient.QuoRem(value, base, remainder)
		encoded[i] = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"[remainder.Int64()]
		value.Set(quotient)
	}
	return string(encoded), nil
}
