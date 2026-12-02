package badges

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

func (r *PostgresRepository) RotateToken(ctx context.Context, actorID, currentToken string) (TokenRotation, error) {
	if r == nil || r.db == nil || actorID == "" {
		return TokenRotation{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return TokenRotation{}, fmt.Errorf("begin badge token rotation: %w", err)
	}
	defer tx.Rollback()

	if err := lockAdmin(ctx, tx, actorID); err != nil {
		return TokenRotation{}, err
	}

	var userID string
	var wasWritten bool
	var handedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, nfc_written, handed_at
		FROM badges
		WHERE token = $1
		FOR UPDATE`, currentToken).Scan(&userID, &wasWritten, &handedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return TokenRotation{}, ErrNotFound
	}
	if err != nil {
		return TokenRotation{}, fmt.Errorf("find badge for token rotation: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT badge_token_rotation`); err != nil {
		return TokenRotation{}, fmt.Errorf("create badge token rotation savepoint: %w", err)
	}
	var replacementToken string
	for attempt := 0; attempt < 5; attempt++ {
		replacementToken, err = NewToken()
		if err != nil {
			return TokenRotation{}, fmt.Errorf("generate replacement badge token: %w", err)
		}
		if replacementToken == currentToken {
			continue
		}
		result, updateErr := tx.ExecContext(ctx, `
			UPDATE badges
			SET token = $1, nfc_written = FALSE, handed_at = NULL
			WHERE user_id = $2 AND token = $3`, replacementToken, userID, currentToken)
		if updateErr == nil {
			updated, rowsErr := result.RowsAffected()
			if rowsErr != nil {
				return TokenRotation{}, fmt.Errorf("count replaced badge tokens: %w", rowsErr)
			}
			if updated != 1 {
				return TokenRotation{}, ErrNotFound
			}
			err = nil
			break
		}
		err = updateErr
		if !isUniqueViolation(err) {
			return TokenRotation{}, fmt.Errorf("replace badge token: %w", err)
		}
		if _, rollbackErr := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT badge_token_rotation`); rollbackErr != nil {
			return TokenRotation{}, fmt.Errorf("recover badge token rotation after collision: %w", rollbackErr)
		}
	}
	if err != nil {
		return TokenRotation{}, fmt.Errorf("generate unique replacement badge token: %w", err)
	}
	if replacementToken == "" || replacementToken == currentToken {
		return TokenRotation{}, errors.New("replacement badge token was not generated")
	}
	if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT badge_token_rotation`); err != nil {
		return TokenRotation{}, fmt.Errorf("release badge token rotation savepoint: %w", err)
	}

	beforeState, err := json.Marshal(map[string]any{
		"tokenChanged": true,
		"nfcWritten":   wasWritten,
		"handedAt":     nullableTime(handedAt),
	})
	if err != nil {
		return TokenRotation{}, fmt.Errorf("encode previous badge state: %w", err)
	}
	afterState, err := json.Marshal(map[string]any{
		"tokenChanged": true,
		"nfcWritten":   false,
		"handedAt":     nil,
	})
	if err != nil {
		return TokenRotation{}, fmt.Errorf("encode rotated badge state: %w", err)
	}
	auditID, err := newAuditID()
	if err != nil {
		return TokenRotation{}, fmt.Errorf("create badge token audit ID: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
		VALUES ($1, $2, 'badge_token_rotated', $3, $4::jsonb, $5::jsonb)`,
		auditID, actorID, "badge_user:"+userID, string(beforeState), string(afterState)); err != nil {
		return TokenRotation{}, fmt.Errorf("write badge token rotation audit row: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return TokenRotation{}, fmt.Errorf("commit badge token rotation: %w", err)
	}
	return TokenRotation{ReplacementToken: replacementToken}, nil
}

func (r *PostgresRepository) UpdateStatus(ctx context.Context, actorID, token string, action StatusAction) (BadgeStatus, error) {
	if r == nil || r.db == nil || actorID == "" {
		return BadgeStatus{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return BadgeStatus{}, fmt.Errorf("begin badge status update: %w", err)
	}
	defer tx.Rollback()

	if err := lockAdmin(ctx, tx, actorID); err != nil {
		return BadgeStatus{}, err
	}

	var userID string
	var beforeWritten bool
	var beforeHandedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, nfc_written, handed_at
		FROM badges
		WHERE token = $1
		FOR UPDATE`, token).Scan(&userID, &beforeWritten, &beforeHandedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return BadgeStatus{}, ErrNotFound
	}
	if err != nil {
		return BadgeStatus{}, fmt.Errorf("find badge for status update: %w", err)
	}

	changed := false
	auditAction := ""
	switch action {
	case MarkWritten:
		if !beforeWritten {
			result, updateErr := tx.ExecContext(ctx, `
				UPDATE badges
				SET nfc_written = TRUE
				WHERE user_id = $1 AND nfc_written = FALSE`, userID)
			if updateErr != nil {
				return BadgeStatus{}, fmt.Errorf("mark NFC badge as written: %w", updateErr)
			}
			if err := requireOneRow(result); err != nil {
				return BadgeStatus{}, err
			}
			changed = true
			auditAction = "badge_nfc_written"
		}
	case MarkHanded:
		if !beforeWritten {
			return BadgeStatus{}, ErrNotWritten
		}
		if !beforeHandedAt.Valid {
			var handedAt time.Time
			err := tx.QueryRowContext(ctx, `
				UPDATE badges
				SET handed_at = clock_timestamp()
				WHERE user_id = $1 AND nfc_written = TRUE AND handed_at IS NULL
				RETURNING handed_at`, userID).Scan(&handedAt)
			if err != nil {
				return BadgeStatus{}, fmt.Errorf("mark NFC badge as handed: %w", err)
			}
			changed = true
			auditAction = "badge_handed"
		}
	default:
		return BadgeStatus{}, ErrInvalidAction
	}

	var status BadgeStatus
	var afterHandedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT nfc_written, handed_at
		FROM badges
		WHERE user_id = $1`, userID).Scan(&status.NFCWritten, &afterHandedAt)
	if err != nil {
		return BadgeStatus{}, fmt.Errorf("read updated badge status: %w", err)
	}
	if afterHandedAt.Valid {
		handedAt := afterHandedAt.Time.UTC()
		status.HandedAt = &handedAt
	}

	if changed {
		beforeState, err := json.Marshal(map[string]any{
			"nfcWritten": beforeWritten,
			"handedAt":   nullableTime(beforeHandedAt),
		})
		if err != nil {
			return BadgeStatus{}, fmt.Errorf("encode previous badge status: %w", err)
		}
		afterState, err := json.Marshal(status)
		if err != nil {
			return BadgeStatus{}, fmt.Errorf("encode updated badge status: %w", err)
		}
		auditID, err := newAuditID()
		if err != nil {
			return BadgeStatus{}, fmt.Errorf("create badge status audit ID: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state)
			VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb)`,
			auditID, actorID, auditAction, "badge_user:"+userID, string(beforeState), string(afterState)); err != nil {
			return BadgeStatus{}, fmt.Errorf("write badge status audit row: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return BadgeStatus{}, fmt.Errorf("commit badge status update: %w", err)
	}
	return status, nil
}

func (r *PostgresRepository) LoadPublicSummary(ctx context.Context, token, viewerID string) (PublicBadgeSummary, error) {
	if r == nil || r.db == nil {
		return PublicBadgeSummary{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return PublicBadgeSummary{}, fmt.Errorf("begin public badge summary read: %w", err)
	}
	defer tx.Rollback()

	var enabled bool
	err = tx.QueryRowContext(ctx, `
		SELECT enabled
		FROM post_event_feature
		WHERE singleton_id = 1
		FOR SHARE`).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicBadgeSummary{}, ErrUnavailable
	}
	if err != nil {
		return PublicBadgeSummary{}, fmt.Errorf("read post-event feature for public badge: %w", err)
	}
	if !enabled {
		return PublicBadgeSummary{}, ErrFeatureClosed
	}
	if !validToken(token) {
		return PublicBadgeSummary{}, ErrNotFound
	}

	var summary PublicBadgeSummary
	err = tx.QueryRowContext(ctx, `
		SELECT snapshot_user.level,
		       snapshot_user.qxp,
		       snapshot_user.qualifying_activity_count,
		       CASE WHEN badge.user_id = NULLIF($2, '')
	                  AND badge_owner.role = 'attendee'
	                  AND badge_owner.status = 'active'
	            THEN TRUE ELSE FALSE END
		FROM badges AS badge
		JOIN lottery_draw_locks AS draw_lock
		  ON draw_lock.singleton = 'lottery'
		JOIN settlement_snapshots AS snapshot
		  ON snapshot.id = draw_lock.snapshot_id AND snapshot.status = 'locked'
		JOIN settlement_snapshot_users AS snapshot_user
		  ON snapshot_user.snapshot_id = snapshot.id AND snapshot_user.user_id = badge.user_id
		JOIN users AS badge_owner ON badge_owner.id = badge.user_id
		WHERE badge.token = $1
		  AND badge.nfc_written = TRUE
		  AND badge.handed_at IS NOT NULL`, token, viewerID).Scan(
		&summary.Level, &summary.QXP, &summary.QualifyingActivityCount, &summary.IsOwner,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicBadgeSummary{}, ErrNotFound
	}
	if err != nil {
		return PublicBadgeSummary{}, fmt.Errorf("load public badge summary: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return PublicBadgeSummary{}, fmt.Errorf("commit public badge summary read: %w", err)
	}
	return summary, nil
}

func requireOneRow(result sql.Result) error {
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count updated badge rows: %w", err)
	}
	if updated != 1 {
		return ErrNotFound
	}
	return nil
}

func lockAdmin(ctx context.Context, tx *sql.Tx, actorID string) error {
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
		return fmt.Errorf("verify badge administrator: %w", err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	type sqlStateError interface {
		SQLState() string
	}
	var stateErr sqlStateError
	return errors.As(err, &stateErr) && stateErr.SQLState() == "23505"
}

func nullableTime(value sql.NullTime) any {
	if !value.Valid {
		return nil
	}
	return value.Time.UTC()
}

func newAuditID() (string, error) {
	var randomBytes [16]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "", err
	}
	return "badge-" + hex.EncodeToString(randomBytes[:]), nil
}
