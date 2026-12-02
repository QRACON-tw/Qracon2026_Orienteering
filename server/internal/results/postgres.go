package results

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type PostgresRepository struct {
	db *sql.DB
}

var _ Repository = (*PostgresRepository)(nil)

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) LoadResult(ctx context.Context, userID UserID) (Result, error) {
	if r == nil || r.db == nil || userID == "" {
		return Result{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, fmt.Errorf("begin participant results read: %w", err)
	}
	defer tx.Rollback()

	// The shared row lock makes a successful admin close wait for in-flight
	// reads, and makes new reads observe the disabled state after it commits.
	var enabled bool
	err = tx.QueryRowContext(ctx, `
		SELECT enabled
		FROM post_event_feature
		WHERE singleton_id = 1
		FOR SHARE`).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, ErrUnavailable
	}
	if err != nil {
		return Result{}, fmt.Errorf("read post-event feature state: %w", err)
	}
	if !enabled {
		return Result{}, ErrFeatureClosed
	}

	var role, status string
	err = tx.QueryRowContext(ctx, `
		SELECT role, status
		FROM users
		WHERE id = $1
		FOR SHARE`, string(userID)).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (role != "attendee" || status != "active")) {
		return Result{}, ErrUnauthenticated
	}
	if err != nil {
		return Result{}, fmt.Errorf("verify participant for results: %w", err)
	}

	var cutoffAt, databaseNow time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT (value #>> '{}')::timestamptz, clock_timestamp()
		FROM config
		WHERE key = 'scoring.cutoff_at'`).Scan(&cutoffAt, &databaseNow)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, ErrUnavailable
	}
	if err != nil {
		return Result{}, fmt.Errorf("read scoring cutoff for results: %w", err)
	}
	if databaseNow.Before(cutoffAt) {
		return Result{}, ErrNotReady
	}

	var result Result
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(NULLIF(u.nickname,''),u.display_name), u.avatar_id,
		       snapshot_user.level, snapshot_user.qualifying_activity_count,
		       snapshot_user.qxp, snapshot_user.lottery_ticket_count,
		       snapshot.version, snapshot.cutoff_at, snapshot.created_at
		FROM users AS u
		JOIN LATERAL (
		    SELECT ss.id, ss.version, ss.cutoff_at, ss.created_at
		    FROM settlement_snapshots AS ss
		    JOIN settlement_snapshot_users AS ssu ON ssu.snapshot_id = ss.id
		    WHERE ssu.user_id = u.id
		      AND ss.cutoff_at = $2
		    ORDER BY ss.version DESC
		    LIMIT 1
		) AS snapshot ON TRUE
		JOIN settlement_snapshot_users AS snapshot_user
		  ON snapshot_user.snapshot_id = snapshot.id AND snapshot_user.user_id = u.id
		WHERE u.id = $1 AND u.status = 'active' AND u.role = 'attendee'`,
		string(userID), cutoffAt).Scan(
		&result.DisplayName, &result.AvatarID, &result.Level,
		&result.QualifyingActivityCount, &result.QXP, &result.LotteryTicketCount,
		&result.SnapshotVersion, &result.CutoffAt, &result.SnapshotCreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, fmt.Errorf("query participant result snapshot: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Result{}, fmt.Errorf("commit participant results read: %w", err)
	}
	return result, nil
}
