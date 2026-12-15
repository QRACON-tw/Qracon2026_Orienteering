package profile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// PostgresRepository reads only the authenticated attendee's current summary.
// At and after the configured cutoff it uses the newest settlement revision,
// so post-cutoff corrections change the profile only through a new snapshot.
type PostgresRepository struct {
	db *sql.DB
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) LoadProfile(ctx context.Context, userID UserID) (Snapshot, error) {
	if r == nil || r.db == nil || userID == "" {
		return Snapshot{}, ErrUnavailable
	}

	var snapshot Snapshot
	var school sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(NULLIF(u.nickname,''),u.display_name),
			u.school,
			u.avatar_id,
			CASE WHEN clock.now_at < cutoff.cutoff_at OR u.role <> 'attendee' THEN live_activity.qualifying_activity_count
			     ELSE frozen.qualifying_activity_count END,
			CASE WHEN clock.now_at < cutoff.cutoff_at OR u.role <> 'attendee' THEN live_score.qxp
			     ELSE frozen.qxp END
		FROM users AS u
		CROSS JOIN LATERAL (
			SELECT (value #>> '{}')::timestamptz AS cutoff_at
			FROM config
			WHERE key = 'scoring.cutoff_at'
		) AS cutoff
		CROSS JOIN LATERAL (SELECT clock_timestamp() AS now_at) AS clock
		LEFT JOIN LATERAL (
			SELECT COALESCE(SUM(se.points), 0)::bigint AS qxp
			FROM score_events AS se
			WHERE se.user_id = u.id AND se.status = 'posted'
		) AS live_score ON TRUE
		LEFT JOIN LATERAL (
			WITH task_counts AS (
				SELECT COUNT(DISTINCT ts.task_id)::bigint AS task_count
				FROM task_scans AS ts
				JOIN score_events AS se ON se.id = ts.id AND se.user_id = ts.user_id
				WHERE ts.user_id = u.id
				  AND ts.stage = 'complete'
				  AND se.status = 'posted'
				  AND se.points > 0
				  AND NOT EXISTS (
				      SELECT 1 FROM score_events AS reversal
				      WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
				  )
			), question_counts AS (
				SELECT COUNT(*)::bigint AS question_count
				FROM score_events AS se
				WHERE se.user_id = u.id
				  AND se.rule_id = 'ask_question'
				  AND se.points > 0
				  AND se.status = 'posted'
				  AND se.reverses_event_id IS NULL
				  AND NOT EXISTS (
				      SELECT 1 FROM score_events AS reversal
				      WHERE reversal.reverses_event_id = se.id AND reversal.status = 'posted'
				  )
			)
			SELECT (task_counts.task_count + question_counts.question_count)::bigint AS qualifying_activity_count
			FROM task_counts CROSS JOIN question_counts
		) AS live_activity ON TRUE
		LEFT JOIN LATERAL (
			SELECT snapshot_user.qxp, snapshot_user.qualifying_activity_count
			FROM settlement_snapshots AS settlement
			JOIN settlement_snapshot_users AS snapshot_user ON snapshot_user.snapshot_id = settlement.id
			WHERE snapshot_user.user_id = u.id
			ORDER BY settlement.version DESC
			LIMIT 1
		) AS frozen ON TRUE
		WHERE u.id = $1
		  AND u.status = 'active'
		  AND u.role IN ('attendee', 'worker', 'admin')
		  AND (clock.now_at < cutoff.cutoff_at OR u.role <> 'attendee' OR frozen.qxp IS NOT NULL)`, string(userID)).Scan(
		&snapshot.DisplayName,
		&school,
		&snapshot.AvatarID,
		&snapshot.QualifyingActivityCount,
		&snapshot.QXP,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrUnavailable
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("query participant profile: %w", err)
	}
	if school.Valid {
		value := school.String
		snapshot.School = &value
	}
	return snapshot, nil
}

func (r *PostgresRepository) SaveAvatar(ctx context.Context, userID UserID, avatarID string) error {
	if r == nil || r.db == nil {
		return ErrUnavailable
	}
	if userID == "" {
		return ErrUnauthenticated
	}
	if !IsSystemAvatar(avatarID) {
		return ErrInvalidAvatar
	}

	result, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET avatar_id = $1
		WHERE id = $2
		  AND status = 'active'
		  AND role IN ('attendee', 'worker', 'admin')`, avatarID, string(userID))
	if err != nil {
		return fmt.Errorf("update participant avatar: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check participant avatar update: %w", err)
	}
	if rowsAffected != 1 {
		return ErrUnauthenticated
	}
	return nil
}
