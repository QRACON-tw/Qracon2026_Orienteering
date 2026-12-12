package checkins

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
)

var markdownMarks = regexp.MustCompile("[#*_>`~|]|\\[([^\\]]*)\\]\\([^)]*\\)")

// plainSummary turns an announcement's markdown into one short line for a notification.
func plainSummary(markdown string, limit int) string {
	text := markdownMarks.ReplaceAllStringFunc(markdown, func(m string) string {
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

// announcementPushLoop pushes each newly published announcement once to every active user (in-site notification
// plus Web Push for phones that allowed notifications). The row is claimed first, so a restart never repeats it.
func (h *handler) announcementPushLoop() {
	for {
		time.Sleep(5 * time.Second)
		h.pushNewAnnouncements()
	}
}

func (h *handler) pushNewAnnouncements() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	rows, err := h.db.QueryContext(ctx, `UPDATE announcements SET pushed_at=clock_timestamp()
		WHERE is_published AND pushed_at IS NULL AND (unpublish_at IS NULL OR unpublish_at > clock_timestamp())
		RETURNING title, body_markdown`)
	if err != nil {
		slog.Warn("announcement push claim failed", "error", err)
		return
	}
	type item struct{ title, body string }
	var items []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.title, &it.body) == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	if len(items) == 0 {
		return
	}
	ur, err := h.db.QueryContext(ctx, `SELECT id FROM users WHERE status='active'`)
	if err != nil {
		slog.Warn("announcement push audience failed", "error", err)
		return
	}
	var users []string
	for ur.Next() {
		var id string
		if ur.Scan(&id) == nil {
			users = append(users, id)
		}
	}
	ur.Close()
	for _, it := range items {
		title := "大會公告：" + it.title
		if r := []rune(title); len(r) > 40 {
			title = string(r[:40]) + "…"
		}
		body := plainSummary(it.body, 100)
		for _, id := range users {
			if err := addNotification(ctx, h.db, id, "announcement", title, body); err != nil {
				slog.Warn("announcement notification failed", "error", err)
				break
			}
		}
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for _, id := range users {
			wg.Add(1)
			sem <- struct{}{}
			go func(id string) {
				defer wg.Done()
				defer func() { <-sem }()
				h.sendPush(id, title, body, "announcement")
			}(id)
		}
		wg.Wait()
		slog.Info("announcement pushed", "title", it.title, "recipients", len(users))
	}
}
