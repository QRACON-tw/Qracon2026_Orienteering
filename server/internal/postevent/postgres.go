package postevent

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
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

func (r *PostgresRepository) Load(ctx context.Context, actorID string) (FeatureState, error) {
	if r == nil || r.db == nil || actorID == "" {
		return FeatureState{}, ErrUnavailable
	}
	if err := verifyAdmin(ctx, r.db, actorID); err != nil {
		return FeatureState{}, err
	}
	state, err := loadState(ctx, r.db, nil)
	if err != nil {
		return FeatureState{}, err
	}
	return state, nil
}

func (r *PostgresRepository) Set(ctx context.Context, actorID string, enabled bool) (FeatureState, error) {
	if r == nil || r.db == nil || actorID == "" {
		return FeatureState{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return FeatureState{}, fmt.Errorf("begin post-event feature update: %w", err)
	}
	defer tx.Rollback()

	if err := lockAdmin(ctx, tx, actorID); err != nil {
		return FeatureState{}, err
	}
	state, err := loadState(ctx, tx, tx)
	if err != nil {
		return FeatureState{}, err
	}
	if state.Enabled == enabled {
		if err := tx.Commit(); err != nil {
			return FeatureState{}, fmt.Errorf("commit unchanged post-event feature state: %w", err)
		}
		return state, nil
	}

	var updatedAt time.Time
	err = tx.QueryRowContext(ctx, `
		UPDATE post_event_feature
		SET enabled = $1, updated_by = $2, updated_at = clock_timestamp()
		WHERE singleton_id = 1
		RETURNING updated_at`, enabled, actorID).Scan(&updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FeatureState{}, ErrUnavailable
	}
	if err != nil {
		return FeatureState{}, fmt.Errorf("update post-event feature state: %w", err)
	}

	beforeState, err := json.Marshal(map[string]bool{"enabled": state.Enabled})
	if err != nil {
		return FeatureState{}, fmt.Errorf("encode prior post-event feature state: %w", err)
	}
	afterState, err := json.Marshal(map[string]bool{"enabled": enabled})
	if err != nil {
		return FeatureState{}, fmt.Errorf("encode updated post-event feature state: %w", err)
	}
	auditID, err := newAuditID()
	if err != nil {
		return FeatureState{}, fmt.Errorf("create post-event feature audit ID: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state, created_at)
		VALUES ($1, $2, 'post_event_feature_changed', 'post_event_feature', $3::jsonb, $4::jsonb, $5)`,
		auditID, actorID, string(beforeState), string(afterState), updatedAt); err != nil {
		return FeatureState{}, fmt.Errorf("write post-event feature audit row: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return FeatureState{}, fmt.Errorf("commit post-event feature update: %w", err)
	}
	updatedAt = updatedAt.UTC()
	updatedBy := actorID
	return FeatureState{Enabled: enabled, UpdatedAt: &updatedAt, UpdatedBy: &updatedBy}, nil
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadState(ctx context.Context, queryer queryRower, tx *sql.Tx) (FeatureState, error) {
	query := `SELECT enabled, updated_by, updated_at FROM post_event_feature WHERE singleton_id = 1`
	if tx != nil {
		query += ` FOR UPDATE`
	}
	var state FeatureState
	var updatedBy sql.NullString
	var updatedAt sql.NullTime
	err := queryer.QueryRowContext(ctx, query).Scan(&state.Enabled, &updatedBy, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FeatureState{}, ErrUnavailable
	}
	if err != nil {
		return FeatureState{}, fmt.Errorf("load post-event feature state: %w", err)
	}
	if updatedBy.Valid {
		value := updatedBy.String
		state.UpdatedBy = &value
	}
	if updatedAt.Valid {
		value := updatedAt.Time.UTC()
		state.UpdatedAt = &value
	}
	return state, nil
}

func verifyAdmin(ctx context.Context, db *sql.DB, actorID string) error {
	var role, status string
	err := db.QueryRowContext(ctx, `SELECT CASE WHEN cardinality(teams) > 0 THEN 'admin' ELSE role END, status FROM users WHERE id = $1`, actorID).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (role != "admin" || status != "active")) {
		return ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("verify post-event administrator: %w", err)
	}
	return nil
}

func lockAdmin(ctx context.Context, tx *sql.Tx, actorID string) error {
	var role, status string
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN cardinality(teams) > 0 THEN 'admin' ELSE role END, status FROM users WHERE id = $1 FOR SHARE`, actorID).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (role != "admin" || status != "active")) {
		return ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("verify post-event administrator: %w", err)
	}
	return nil
}

func newAuditID() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return "post-event-" + hex.EncodeToString(random[:]), nil
}
