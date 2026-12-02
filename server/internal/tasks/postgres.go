package tasks

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// PostgresRepository reads the active task catalog, its server-side schedule,
// scoring rules, and only the requested participant's scan progress.
type PostgresRepository struct {
	db *sql.DB
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) LoadOverview(ctx context.Context, userID UserID, asOf time.Time) (OverviewSnapshot, error) {
	if r == nil || r.db == nil || userID == "" || asOf.IsZero() {
		return OverviewSnapshot{}, ErrUnavailable
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT
			t.id,
			t.icon_key,
			t.name,
			first_rule.points + complete_rule.points,
			t.list_position,
			t.description,
			t.completion_method,
			t.location_label,
			t.location_detail,
			t.map_node_id,
			t.difficulty,
			t.method_is_spoiler,
			t.opens_at,
			t.closes_at,
			COALESCE(progress.has_started, FALSE),
			COALESCE(progress.is_completed, FALSE)
		FROM physical_tasks AS t
		JOIN scoring_rules AS first_rule ON first_rule.id = t.first_rule_id
		JOIN scoring_rules AS complete_rule ON complete_rule.id = t.complete_rule_id
		LEFT JOIN (
			SELECT
				ts.task_id,
				BOOL_OR(ts.stage = 'first') AS has_started,
				BOOL_OR(ts.stage = 'complete') AS is_completed
			FROM task_scans AS ts
			JOIN score_events AS se ON se.id = ts.id AND se.user_id = ts.user_id
			WHERE ts.user_id = $1
			  AND se.status = 'posted'
			  AND NOT EXISTS (
			      SELECT 1 FROM score_events AS reversal
			      WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
			  )
			GROUP BY ts.task_id
		) AS progress ON progress.task_id = t.id
		WHERE t.active = TRUE
		ORDER BY t.list_position, t.id`, string(userID))
	if err != nil {
		return OverviewSnapshot{}, fmt.Errorf("query task overview: %w", err)
	}
	defer rows.Close()

	snapshot := OverviewSnapshot{Tasks: make([]Task, 0)}
	for rows.Next() {
		var task Task
		var mapNodeID sql.NullString
		var opensAt, closesAt sql.NullTime
		var hasStarted, isCompleted bool
		if err := rows.Scan(
			&task.ID,
			&task.IconKey,
			&task.Title,
			&task.QXPReward,
			&task.ListPosition,
			&task.Description,
			&task.CompletionMethod,
			&task.LocationLabel,
			&task.LocationDetail,
			&mapNodeID,
			&task.Difficulty,
			&task.MethodIsSpoiler,
			&opensAt,
			&closesAt,
			&hasStarted,
			&isCompleted,
		); err != nil {
			return OverviewSnapshot{}, fmt.Errorf("scan task overview row: %w", err)
		}

		if mapNodeID.Valid {
			value := mapNodeID.String
			task.MapNodeID = &value
		}
		if isCompleted {
			task.Progress = ProgressCompleted
		} else if hasStarted {
			task.Progress = ProgressInProgress
		} else {
			task.Progress = ProgressNotStarted
		}

		// A task without a fully configured, increasing window is not safe to
		// advertise as available. Keep the whole catalog unavailable until its
		// authoritative schedule is complete.
		if !opensAt.Valid || !closesAt.Valid || !closesAt.Time.After(opensAt.Time) {
			return OverviewSnapshot{}, ErrUnavailable
		}
		opensAtUTC := opensAt.Time.UTC()
		closesAtUTC := closesAt.Time.UTC()
		switch {
		case asOf.Before(opensAtUTC):
			task.OpenStatus = AvailabilityUpcoming
			snapshot = withEarlierTransition(snapshot, opensAtUTC, asOf)
		case asOf.Before(closesAtUTC):
			task.OpenStatus = AvailabilityAvailable
			snapshot = withEarlierTransition(snapshot, closesAtUTC, asOf)
		default:
			task.OpenStatus = AvailabilityClosed
		}

		snapshot.Tasks = append(snapshot.Tasks, task)
	}
	if err := rows.Err(); err != nil {
		return OverviewSnapshot{}, fmt.Errorf("read task overview rows: %w", err)
	}

	snapshot.Configured = len(snapshot.Tasks) > 0
	return snapshot, nil
}

func withEarlierTransition(snapshot OverviewSnapshot, candidate, asOf time.Time) OverviewSnapshot {
	if !candidate.After(asOf) {
		return snapshot
	}
	if snapshot.NextTransitionAt == nil || candidate.Before(*snapshot.NextTransitionAt) {
		transition := candidate.UTC()
		snapshot.NextTransitionAt = &transition
	}
	return snapshot
}
