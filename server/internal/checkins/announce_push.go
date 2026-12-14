package checkins

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var markdownMarks = regexp.MustCompile("[#*_>`~|]|\\[([^\\]]*)\\]\\([^)]*\\)")

// listMarkers matches the "- ", "+ " and "1. " that start a list line (and an unchecked/checked "[ ] " box after it).
var listMarkers = regexp.MustCompile(`(?m)^[ \t]*(?:[-+]|\d+[.)])[ \t]+(?:\[[ xX]\][ \t]+)?`)

// plainSummary turns an announcement's markdown into one short line for a notification.
func plainSummary(markdown string, limit int) string {
	text := markdownMarks.ReplaceAllStringFunc(listMarkers.ReplaceAllString(markdown, ""), func(m string) string {
		if strings.HasPrefix(m, "[") {
			return m[1:strings.Index(m, "]")]
		}
		return ""
	})
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return text
}

func (h *handler) announcementPushLoop() {
	for {
		h.pushNewAnnouncements()
		time.Sleep(5 * time.Second)
	}
}

func (h *handler) pushNewAnnouncements() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := h.enqueueAnnouncementNotifications(ctx); err != nil {
		slog.Warn("announcement enqueue failed", "error", err)
		return
	}
	var pending bool
	err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM announcement_push_deliveries WHERE next_attempt_at <= clock_timestamp())`).Scan(&pending)
	if err != nil || !pending {
		return
	}
	pub, priv, err := h.vapidKeys(ctx)
	if err != nil {
		slog.Warn("announcement push keys unavailable", "error", err)
		return
	}
	var workers sync.WaitGroup
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range 16 {
				more, err := h.deliverAnnouncementPush(ctx, pub, priv, sendWebPush)
				if err != nil {
					slog.Warn("announcement delivery queue failed", "error", err)
					return
				}
				if !more {
					return
				}
			}
		}()
	}
	workers.Wait()
}

// The marker, in-site notifications and pending device deliveries commit together.
func (h *handler) enqueueAnnouncementNotifications(ctx context.Context) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		UPDATE announcements SET pushed_at = clock_timestamp()
		WHERE is_published AND pushed_at IS NULL AND (unpublish_at IS NULL OR unpublish_at > clock_timestamp())
		RETURNING id, title, body_markdown`)
	if err != nil {
		return err
	}
	type notice struct{ id, title, body string }
	var notices []notice
	for rows.Next() {
		var item notice
		if err := rows.Scan(&item.id, &item.title, &item.body); err != nil {
			rows.Close()
			return err
		}
		notices = append(notices, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range notices {
		title, body := announcementPushText(item.title, item.body)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO notifications(user_id, kind, title, body, announcement_id)
			SELECT id, 'announcement', $1, $2, $3 FROM users WHERE status = 'active'`, title, body, item.id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO announcement_push_deliveries(announcement_id, endpoint, user_id)
			SELECT $1, s.endpoint, s.user_id
			FROM push_subscriptions s JOIN users u ON u.id = s.user_id
			WHERE u.status = 'active'`, item.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func announcementPushText(title, markdown string) (string, string) {
	title = "大會公告：" + title
	if runes := []rune(title); len(runes) > 40 {
		title = string(runes[:40]) + "…"
	}
	return title, plainSummary(markdown, 100)
}

type announcementPushSender func(context.Context, string, string, string, string, string, string, string, string) (int, error)

func (h *handler) deliverAnnouncementPush(ctx context.Context, pub, priv string, send announcementPushSender) (bool, error) {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var id, endpoint, title, body, p256dh, authKey string
	var eligible bool
	err = tx.QueryRowContext(ctx, `
		SELECT d.announcement_id, d.endpoint, a.title, a.body_markdown, s.p256dh, s.auth,
		       s.user_id = d.user_id AND u.status = 'active' AND a.is_published
		         AND (a.unpublish_at IS NULL OR a.unpublish_at > clock_timestamp())
		FROM announcement_push_deliveries d
		JOIN announcements a ON a.id = d.announcement_id
		JOIN push_subscriptions s ON s.endpoint = d.endpoint
		JOIN users u ON u.id = d.user_id
		WHERE d.next_attempt_at <= clock_timestamp()
		ORDER BY d.next_attempt_at, d.announcement_id, d.endpoint
		LIMIT 1 FOR UPDATE OF d SKIP LOCKED FOR NO KEY UPDATE OF s SKIP LOCKED`,
	).Scan(&id, &endpoint, &title, &body, &p256dh, &authKey, &eligible)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if eligible {
		title, body = announcementPushText(title, body)
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		status, sendErr := send(sendCtx, endpoint, p256dh, authKey, pub, priv, title, body, "announcement-"+id)
		cancel()
		switch {
		case sendErr == nil && (status == http.StatusNotFound || status == http.StatusGone):
			if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint); err != nil {
				return false, err
			}
			return true, tx.Commit()
		case sendErr == nil && status >= 200 && status < 300:
			if _, err := tx.ExecContext(ctx, `UPDATE push_subscriptions SET last_ok_at = clock_timestamp() WHERE endpoint = $1`, endpoint); err != nil {
				return false, err
			}
		default:
			if _, err := tx.ExecContext(ctx, `
				UPDATE announcement_push_deliveries
				SET next_attempt_at = clock_timestamp() + interval '1 minute' * (1 << LEAST(attempts, 5)),
				    attempts = LEAST(attempts + 1, 6)
				WHERE announcement_id = $1 AND endpoint = $2`, id, endpoint); err != nil {
				return false, err
			}
			slog.Warn("announcement push scheduled for retry", "announcement", id, "status", status, "error", pushError(sendErr), "host", pushHost(endpoint))
			return true, tx.Commit()
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM announcement_push_deliveries WHERE announcement_id = $1 AND endpoint = $2`, id, endpoint); err != nil {
		return false, fmt.Errorf("remove announcement delivery: %w", err)
	}
	return true, tx.Commit()
}

// pushHost names only the push service host (never the full endpoint, which identifies a device) for log lines.
func pushHost(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil {
		return u.Host
	}
	return ""
}

// pushError is the failure without the request URL, which is the device's push endpoint and must stay out of logs.
func pushError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err.Error()
	}
	if err == nil {
		return ""
	}
	return "send failed"
}
