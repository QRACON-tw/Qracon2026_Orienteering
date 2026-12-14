package announcements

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

func (r *PostgresRepository) ListPublic(ctx context.Context) ([]PublicAnnouncement, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT a.id, a.category, a.title, a.body_markdown, u.display_name,
		       a.published_at, a.is_pinned
		FROM announcements AS a
		JOIN users AS u ON u.id = a.published_by
		WHERE a.is_published = TRUE
		  AND (a.unpublish_at IS NULL OR a.unpublish_at > clock_timestamp())
		ORDER BY a.is_pinned DESC, a.published_at DESC, a.id`)
	if err != nil {
		return nil, databaseError("list public announcements", err)
	}
	defer rows.Close()

	items := make([]PublicAnnouncement, 0)
	for rows.Next() {
		var item PublicAnnouncement
		var category sql.NullString
		if err := rows.Scan(
			&item.ID, &category, &item.Title, &item.BodyMarkdown,
			&item.PublishedByDisplayName, &item.PublishedAt, &item.IsPinned,
		); err != nil {
			return nil, databaseError("read public announcements", err)
		}
		item.Category = stringPointer(category)
		item.PublishedAt = item.PublishedAt.UTC()
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, databaseError("iterate public announcements", err)
	}
	return items, nil
}

func (r *PostgresRepository) ListStaff(ctx context.Context, actorID string) ([]StaffAnnouncement, error) {
	if r == nil || r.db == nil {
		return nil, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, databaseError("begin staff announcement list", err)
	}
	defer tx.Rollback()
	if err := lockStaff(ctx, tx, actorID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, staffListQuery+` ORDER BY a.published_at DESC, a.id`, actorID)
	if err != nil {
		return nil, databaseError("list staff announcements", err)
	}
	items := make([]StaffAnnouncement, 0)
	for rows.Next() {
		item, err := scanStaffAnnouncement(rows)
		if err != nil {
			return nil, databaseErrorClosingRows("read staff announcements", rows, err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, databaseErrorClosingRows("iterate staff announcements", rows, err)
	}
	if err := rows.Close(); err != nil {
		return nil, databaseError("close staff announcements", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, databaseError("commit staff announcement list", err)
	}
	return items, nil
}

const staffListQuery = `
	SELECT a.id, a.category, a.title, a.body_markdown, a.published_by, u.display_name,
	       a.published_at, a.unpublish_at, a.is_published, a.is_pinned, a.updated_at
	FROM announcements AS a
	JOIN users AS u ON u.id = a.published_by
	WHERE EXISTS (
		SELECT 1 FROM users AS actor
		WHERE actor.id = $1 AND actor.status = 'active'
		  AND (actor.role IN ('worker', 'admin') OR cardinality(actor.teams) > 0)
	)`

func (r *PostgresRepository) Create(ctx context.Context, actorID string, input CreateInput) (StaffAnnouncement, error) {
	if r == nil || r.db == nil {
		return StaffAnnouncement{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return StaffAnnouncement{}, databaseError("begin announcement creation", err)
	}
	defer tx.Rollback()
	if err := lockStaff(ctx, tx, actorID); err != nil {
		return StaffAnnouncement{}, err
	}
	now, err := databaseNow(ctx, tx)
	if err != nil {
		return StaffAnnouncement{}, err
	}
	if input.UnpublishAt != nil && !input.UnpublishAt.After(now) {
		return StaffAnnouncement{}, ErrInvalid
	}
	id, err := newAnnouncementID()
	if err != nil {
		return StaffAnnouncement{}, databaseError("create announcement ID", err)
	}
	category := nullableString(input.Category)
	var publishedAt, updatedAt time.Time
	err = tx.QueryRowContext(ctx, `
		INSERT INTO announcements (
			id, category, title, body_markdown, published_by, published_at,
			unpublish_at, is_published, is_pinned, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE, $8, $6)
		RETURNING published_at, updated_at`,
		id, category, input.Title, input.BodyMarkdown, actorID, now, input.UnpublishAt, input.IsPinned,
	).Scan(&publishedAt, &updatedAt)
	if err != nil {
		return StaffAnnouncement{}, databaseError("insert announcement", err)
	}
	current, err := loadAnnouncement(ctx, tx, id, false)
	if err != nil {
		return StaffAnnouncement{}, err
	}
	if err := writeAudit(ctx, tx, actorID, "announcement_published", id, nil, &current); err != nil {
		return StaffAnnouncement{}, err
	}
	if err := tx.Commit(); err != nil {
		return StaffAnnouncement{}, databaseError("commit announcement creation", err)
	}
	return staffResponse(current), nil
}

func (r *PostgresRepository) Update(ctx context.Context, actorID, id string, input PatchInput) (StaffAnnouncement, error) {
	if r == nil || r.db == nil {
		return StaffAnnouncement{}, ErrUnavailable
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return StaffAnnouncement{}, databaseError("begin announcement update", err)
	}
	defer tx.Rollback()
	if err := lockStaff(ctx, tx, actorID); err != nil {
		return StaffAnnouncement{}, err
	}
	current, err := loadAnnouncement(ctx, tx, id, true)
	if errors.Is(err, sql.ErrNoRows) {
		return StaffAnnouncement{}, ErrNotFound
	}
	if err != nil {
		return StaffAnnouncement{}, err
	}
	now, err := databaseNow(ctx, tx)
	if err != nil {
		return StaffAnnouncement{}, err
	}
	expired := current.IsPublished && current.UnpublishAt != nil && !current.UnpublishAt.After(now)
	if expired {
		before := current
		current.IsPublished = false
		current.UpdatedAt = now
		if _, err := tx.ExecContext(ctx, `
			UPDATE announcements SET is_published = FALSE, updated_at = $2
			WHERE id = $1 AND is_published = TRUE`, id, now); err != nil {
			return StaffAnnouncement{}, databaseError("expire announcement before update", err)
		}
		if err := writeAudit(ctx, tx, "", "announcement_auto_unpublished", id, &before, &current); err != nil {
			return StaffAnnouncement{}, err
		}
	}
	if input.UnpublishSpecified && input.UnpublishAt != nil && !input.UnpublishAt.After(now) {
		return StaffAnnouncement{}, ErrInvalid
	}

	beforeUpdate := current
	if input.Title != nil {
		current.Title = *input.Title
	}
	if input.BodyMarkdown != nil {
		current.BodyMarkdown = *input.BodyMarkdown
	}
	if input.CategorySpecified {
		current.Category = cloneString(input.Category)
	}
	if input.UnpublishSpecified {
		current.UnpublishAt = cloneTime(input.UnpublishAt)
	}
	if input.IsPinned != nil {
		current.IsPinned = *input.IsPinned
	}
	if input.IsPublished != nil {
		if *input.IsPublished && !current.IsPublished {
			if current.UnpublishAt != nil && !current.UnpublishAt.After(now) {
				return StaffAnnouncement{}, ErrInvalid
			}
			current.PublishedAt = now
		}
		current.IsPublished = *input.IsPublished
	}
	if !sameAnnouncementState(beforeUpdate, current) {
		current.UpdatedAt = now
		if _, err := tx.ExecContext(ctx, `
			UPDATE announcements
			SET category = $2, title = $3, body_markdown = $4, published_at = $5,
			    unpublish_at = $6, is_published = $7, is_pinned = $8, updated_at = $9
			WHERE id = $1`, id, nullableString(current.Category), current.Title,
			current.BodyMarkdown, current.PublishedAt, nullableTime(current.UnpublishAt),
			current.IsPublished, current.IsPinned, current.UpdatedAt); err != nil {
			return StaffAnnouncement{}, databaseError("update announcement", err)
		}
		action := "announcement_updated"
		if !beforeUpdate.IsPublished && current.IsPublished {
			action = "announcement_published"
		} else if beforeUpdate.IsPublished && !current.IsPublished {
			action = "announcement_unpublished"
		}
		if err := writeAudit(ctx, tx, actorID, action, id, &beforeUpdate, &current); err != nil {
			return StaffAnnouncement{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return StaffAnnouncement{}, databaseError("commit announcement update", err)
	}
	return staffResponse(current), nil
}

func (r *PostgresRepository) ExpireDue(ctx context.Context, limit int) (int, error) {
	if r == nil || r.db == nil {
		return 0, ErrUnavailable
	}
	if limit < 1 || limit > maxListBatch {
		limit = maxListBatch
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, databaseError("begin announcement expiry", err)
	}
	defer tx.Rollback()
	now, err := databaseNow(ctx, tx)
	if err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id, a.category, a.title, a.body_markdown, a.published_by, u.display_name,
		       a.published_at, a.unpublish_at, a.is_published, a.is_pinned, a.updated_at
		FROM announcements AS a
		JOIN users AS u ON u.id = a.published_by
		WHERE a.is_published = TRUE AND a.unpublish_at <= $1
		ORDER BY a.unpublish_at, a.id
		LIMIT $2 FOR UPDATE OF a SKIP LOCKED`, now, limit)
	if err != nil {
		return 0, databaseError("select due announcements", err)
	}
	due := make([]announcementRecord, 0, limit)
	for rows.Next() {
		item, err := scanAnnouncementRecord(rows)
		if err != nil {
			return 0, databaseErrorClosingRows("read due announcements", rows, err)
		}
		due = append(due, item)
	}
	if err := rows.Err(); err != nil {
		return 0, databaseErrorClosingRows("iterate due announcements", rows, err)
	}
	if err := rows.Close(); err != nil {
		return 0, databaseError("close due announcements", err)
	}
	for index := range due {
		before := due[index]
		due[index].IsPublished = false
		due[index].UpdatedAt = now
		if _, err := tx.ExecContext(ctx, `
			UPDATE announcements SET is_published = FALSE, updated_at = $2
			WHERE id = $1 AND is_published = TRUE AND unpublish_at <= $2`, due[index].ID, now); err != nil {
			return 0, databaseError("mark announcement expired", err)
		}
		if err := writeAudit(ctx, tx, "", "announcement_auto_unpublished", due[index].ID, &before, &due[index]); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, databaseError("commit announcement expiry", err)
	}
	return len(due), nil
}

type rowScanner interface {
	Scan(...any) error
}

type announcementRecord struct {
	ID                     string
	Category               *string
	Title                  string
	BodyMarkdown           string
	PublishedBy            string
	PublishedByDisplayName string
	PublishedAt            time.Time
	UnpublishAt            *time.Time
	IsPublished            bool
	IsPinned               bool
	UpdatedAt              time.Time
}

func loadAnnouncement(ctx context.Context, tx *sql.Tx, id string, lock bool) (announcementRecord, error) {
	query := `
		SELECT a.id, a.category, a.title, a.body_markdown, a.published_by, u.display_name,
		       a.published_at, a.unpublish_at, a.is_published, a.is_pinned, a.updated_at
		FROM announcements AS a
		JOIN users AS u ON u.id = a.published_by
		WHERE a.id = $1`
	if lock {
		query += ` FOR UPDATE OF a`
	}
	item, err := scanAnnouncementRecord(tx.QueryRowContext(ctx, query, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return announcementRecord{}, sql.ErrNoRows
		}
		return announcementRecord{}, databaseError("load announcement", err)
	}
	return item, nil
}

func scanAnnouncementRecord(row rowScanner) (announcementRecord, error) {
	var item announcementRecord
	var category sql.NullString
	var unpublishAt sql.NullTime
	if err := row.Scan(
		&item.ID, &category, &item.Title, &item.BodyMarkdown, &item.PublishedBy,
		&item.PublishedByDisplayName, &item.PublishedAt, &unpublishAt,
		&item.IsPublished, &item.IsPinned, &item.UpdatedAt,
	); err != nil {
		return announcementRecord{}, err
	}
	item.Category = stringPointer(category)
	item.PublishedAt = item.PublishedAt.UTC()
	item.UnpublishAt = timePointer(unpublishAt)
	item.UpdatedAt = item.UpdatedAt.UTC()
	if item.UnpublishAt != nil {
		*item.UnpublishAt = item.UnpublishAt.UTC()
	}
	return item, nil
}

func scanStaffAnnouncement(row rowScanner) (StaffAnnouncement, error) {
	item, err := scanAnnouncementRecord(row)
	if err != nil {
		return StaffAnnouncement{}, err
	}
	return staffResponse(item), nil
}

func staffResponse(item announcementRecord) StaffAnnouncement {
	return StaffAnnouncement{
		ID:                     item.ID,
		Category:               cloneString(item.Category),
		Title:                  item.Title,
		BodyMarkdown:           item.BodyMarkdown,
		PublishedByDisplayName: item.PublishedByDisplayName,
		PublishedAt:            item.PublishedAt.UTC(),
		UnpublishAt:            cloneTime(item.UnpublishAt),
		IsPublished:            item.IsPublished,
		IsPinned:               item.IsPinned,
		UpdatedAt:              item.UpdatedAt.UTC(),
	}
}

func lockStaff(ctx context.Context, tx *sql.Tx, actorID string) error {
	var role, status string
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN cardinality(teams) > 0 THEN 'admin' ELSE role END, status FROM users WHERE id = $1 FOR SHARE`, actorID).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (status != "active" || (role != "worker" && role != "admin"))) {
		return ErrForbidden
	}
	if err != nil {
		return databaseError("verify announcement staff identity", err)
	}
	return nil
}

func databaseNow(ctx context.Context, tx *sql.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return time.Time{}, databaseError("read database clock", err)
	}
	return now.UTC(), nil
}

type auditSnapshot struct {
	Category     *string    `json:"category"`
	Title        string     `json:"title"`
	BodyMarkdown string     `json:"bodyMarkdown"`
	PublishedBy  string     `json:"publishedBy"`
	PublishedAt  time.Time  `json:"publishedAt"`
	UnpublishAt  *time.Time `json:"unpublishAt"`
	IsPublished  bool       `json:"isPublished"`
	IsPinned     bool       `json:"isPinned"`
}

func writeAudit(ctx context.Context, tx *sql.Tx, actorID, action, target string, before, after *announcementRecord) error {
	var beforeJSON, afterJSON any
	if before != nil {
		encoded, err := json.Marshal(snapshot(*before))
		if err != nil {
			return databaseError("encode prior announcement audit state", err)
		}
		beforeJSON = string(encoded)
	}
	if after != nil {
		encoded, err := json.Marshal(snapshot(*after))
		if err != nil {
			return databaseError("encode updated announcement audit state", err)
		}
		afterJSON = string(encoded)
	}
	auditID, err := newAnnouncementID()
	if err != nil {
		return databaseError("create announcement audit ID", err)
	}
	var actor any
	if actorID != "" {
		actor = actorID
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_log (id, actor_id, action, target, before_state, after_state, created_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, clock_timestamp())`,
		auditID, actor, action, target, beforeJSON, afterJSON); err != nil {
		return databaseError("write announcement audit row", err)
	}
	return nil
}

func snapshot(item announcementRecord) auditSnapshot {
	return auditSnapshot{
		Category:     cloneString(item.Category),
		Title:        item.Title,
		BodyMarkdown: item.BodyMarkdown,
		PublishedBy:  item.PublishedBy,
		PublishedAt:  item.PublishedAt.UTC(),
		UnpublishAt:  cloneTime(item.UnpublishAt),
		IsPublished:  item.IsPublished,
		IsPinned:     item.IsPinned,
	}
}

func sameAnnouncementState(left, right announcementRecord) bool {
	return stringValuesEqual(left.Category, right.Category) &&
		left.Title == right.Title && left.BodyMarkdown == right.BodyMarkdown &&
		timeValuesEqual(left.PublishedAt, right.PublishedAt) &&
		optionalTimesEqual(left.UnpublishAt, right.UnpublishAt) &&
		left.IsPublished == right.IsPublished && left.IsPinned == right.IsPinned
}

func stringValuesEqual(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func timeValuesEqual(left, right time.Time) bool {
	return left.Equal(right)
}

func optionalTimesEqual(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Equal(*right)
}

func stringPointer(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func timePointer(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time.UTC()
	return &result
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	result := value.UTC()
	return &result
}

func newAnnouncementID() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return "announcement-" + hex.EncodeToString(random[:]), nil
}

func databaseError(operation string, err error) error {
	return fmt.Errorf("%w: %s: %w", ErrUnavailable, operation, err)
}

func databaseErrorClosingRows(operation string, rows *sql.Rows, cause error) error {
	if closeErr := rows.Close(); closeErr != nil {
		cause = errors.Join(cause, fmt.Errorf("close rows: %w", closeErr))
	}
	return databaseError(operation, cause)
}
