package checkins

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// pendingNotificationPushLoop sends the phone push for notifications flagged push_pending, then clears the flag.
// The flag is cleared when the row is claimed, so a restart never sends the same message twice.
func (h *handler) pendingNotificationPushLoop() {
	for {
		time.Sleep(5 * time.Second)
		h.pushPendingNotifications()
	}
}

func (h *handler) pushPendingNotifications() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rows, err := h.db.QueryContext(ctx, `UPDATE notifications SET push_pending=false WHERE id IN (
			SELECT id FROM notifications WHERE push_pending ORDER BY id LIMIT 200 FOR UPDATE SKIP LOCKED)
		RETURNING user_id, kind, title, body`)
	if err != nil {
		slog.Warn("pending notification pass failed", "error", err)
		return
	}
	type item struct{ user, kind, title, body string }
	var list []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.user, &it.kind, &it.title, &it.body) == nil {
			list = append(list, it)
		}
	}
	rows.Close()
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, it := range list {
		wg.Add(1)
		sem <- struct{}{}
		go func(it item) {
			defer wg.Done()
			defer func() { <-sem }()
			h.sendPush(it.user, it.title, it.body, it.kind)
		}(it)
	}
	wg.Wait()
}
