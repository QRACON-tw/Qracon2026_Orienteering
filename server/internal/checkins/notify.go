package checkins

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"qracon-orienteering/server/internal/auth"
)

// In-site notifications (always available while the page is open) plus Web Push (reaches the phone when the
// page is closed, after the person allowed notifications). Waitlist promotions, the workshop reminder and staff
// broadcasts all go through addNotification + sendPush.

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func addNotification(ctx context.Context, db execer, user, kind, title, body string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,title,body) VALUES($1,$2,$3,$4)`, user, kind, title, body)
	return err
}

type promotion struct{ user, title string }

// promoteWaitlist moves people from the waitlist to confirmed while seats are free, oldest first. The caller
// commits and then calls pushPromotions so the phone is only buzzed for changes that really happened.
func promoteWaitlist(ctx context.Context, tx *sql.Tx, eventID, title string) ([]promotion, error) {
	var out []promotion
	for {
		var capacity, taken int
		if err := tx.QueryRowContext(ctx, `SELECT e.capacity, (SELECT count(*) FROM signups s WHERE s.event_id=e.id AND s.status='confirmed')
			FROM signup_events e WHERE e.id=$1`, eventID).Scan(&capacity, &taken); err != nil {
			return nil, err
		}
		if taken >= capacity {
			return out, nil
		}
		var user string
		err := tx.QueryRowContext(ctx, `UPDATE signups SET status='confirmed', promoted_at=clock_timestamp()
			WHERE (event_id,user_id) = (SELECT event_id,user_id FROM signups WHERE event_id=$1 AND status='waitlist' ORDER BY created_at, user_id LIMIT 1 FOR UPDATE)
			RETURNING user_id`, eventID).Scan(&user)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if err := addNotification(ctx, tx, user, "promoted", "候補成功，你有名額了", fmt.Sprintf("「%s」有空位，你已從候補轉為正取。請盡快前往現場報到，逾時名額會釋出給下一位。", title)); err != nil {
			return nil, err
		}
		out = append(out, promotion{user, title})
	}
}

func (h *handler) pushPromotions(list []promotion) {
	for _, p := range list {
		go h.sendPush(p.user, "候補成功，你有名額了", fmt.Sprintf("「%s」有空位，請盡快前往現場報到。", p.title), "promoted")
	}
}

// --- Web Push ---

var (
	vapidMu   sync.Mutex
	vapidPub  string
	vapidPriv string
)

// vapidKeys returns the server's VAPID key pair, creating and storing it the first time (kept in config).
func (h *handler) vapidKeys(ctx context.Context) (string, string, error) {
	vapidMu.Lock()
	defer vapidMu.Unlock()
	if vapidPub != "" {
		return vapidPub, vapidPriv, nil
	}
	read := func() (string, string, bool, error) {
		var raw []byte
		err := h.db.QueryRowContext(ctx, `SELECT value FROM config WHERE key='push.vapid'`).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", false, nil
		}
		if err != nil {
			return "", "", false, err
		}
		var v struct{ Public, Private string }
		if err := json.Unmarshal(raw, &v); err != nil || v.Public == "" || v.Private == "" {
			return "", "", false, errors.New("push keys unreadable")
		}
		return v.Public, v.Private, true, nil
	}
	pub, priv, ok, err := read()
	if err != nil {
		return "", "", err
	}
	if !ok {
		priv, pub, err = webpush.GenerateVAPIDKeys()
		if err != nil {
			return "", "", err
		}
		encoded, _ := json.Marshal(map[string]string{"public": pub, "private": priv})
		if _, err := h.db.ExecContext(ctx, `INSERT INTO config(key,value) VALUES('push.vapid',$1::jsonb) ON CONFLICT (key) DO NOTHING`, string(encoded)); err != nil {
			return "", "", err
		}
		if pub, priv, ok, err = read(); err != nil || !ok {
			return "", "", errors.New("push keys unavailable")
		}
	}
	vapidPub, vapidPriv = pub, priv
	return pub, priv, nil
}

func (h *handler) pushKey(w http.ResponseWriter, r *http.Request) {
	pub, _, err := h.vapidKeys(r.Context())
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]string{"key": pub})
}

func (h *handler) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		Remove bool `json:"remove"`
	}
	if !decodeLimit(w, r, &in, 4096) {
		return
	}
	if len(in.Endpoint) > 1024 {
		failure(w, http.StatusBadRequest, "invalid_subscription")
		return
	}
	if in.Remove {
		if _, err := h.db.ExecContext(r.Context(), `DELETE FROM push_subscriptions WHERE endpoint=$1 AND user_id=$2`, in.Endpoint, user); err != nil {
			internal(w)
			return
		}
		respond(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	// The server later POSTs to this address, so only the browser vendors' push services are accepted.
	if !knownPushEndpoint(in.Endpoint) {
		failure(w, http.StatusBadRequest, "invalid_subscription")
		return
	}
	if in.Keys.P256dh == "" || in.Keys.Auth == "" || len(in.Keys.P256dh) > 200 || len(in.Keys.Auth) > 100 {
		failure(w, http.StatusBadRequest, "invalid_subscription")
		return
	}
	// One device endpoint belongs to whoever signed in last on it.
	if _, err := h.db.ExecContext(r.Context(), `INSERT INTO push_subscriptions(endpoint,user_id,p256dh,auth) VALUES($1,$2,$3,$4)
		ON CONFLICT (endpoint) DO UPDATE SET user_id=EXCLUDED.user_id, p256dh=EXCLUDED.p256dh, auth=EXCLUDED.auth`, in.Endpoint, user, in.Keys.P256dh, in.Keys.Auth); err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"ok": true})
}

// sendPush delivers one notification to every device the person subscribed; dead endpoints are dropped.
func (h *handler) sendPush(user, title, body, tag string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pub, priv, err := h.vapidKeys(ctx)
	if err != nil {
		slog.Warn("push keys unavailable", "error", err)
		return
	}
	rows, err := h.db.QueryContext(ctx, `SELECT endpoint,p256dh,auth FROM push_subscriptions WHERE user_id=$1`, user)
	if err != nil {
		slog.Warn("push subscriptions unreadable", "error", err)
		return
	}
	type sub struct{ endpoint, p256dh, auth string }
	var subs []sub
	for rows.Next() {
		var s sub
		if rows.Scan(&s.endpoint, &s.p256dh, &s.auth) == nil {
			subs = append(subs, s)
		}
	}
	rows.Close()
	for _, s := range subs {
		status, err := sendWebPush(ctx, s.endpoint, s.p256dh, s.auth, pub, priv, title, body, tag)
		if err != nil {
			slog.Warn("push send failed", "error", err)
			continue
		}
		switch {
		case status == http.StatusNotFound || status == http.StatusGone:
			h.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint=$1`, s.endpoint)
		case status >= 200 && status < 300:
			h.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_ok_at=clock_timestamp() WHERE endpoint=$1`, s.endpoint)
		default:
			slog.Warn("push rejected", "status", status)
		}
	}
}

func sendWebPush(ctx context.Context, endpoint, p256dh, authKey, pub, priv, title, body, tag string) (int, error) {
	payload, err := json.Marshal(map[string]string{"title": title, "body": body, "tag": tag})
	if err != nil {
		return 0, err
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload,
		&webpush.Subscription{Endpoint: endpoint, Keys: webpush.Keys{P256dh: p256dh, Auth: authKey}},
		&webpush.Options{
			Subscriber:      "https://qracon.entangletech.tw/2026/",
			VAPIDPublicKey:  pub,
			VAPIDPrivateKey: priv,
			TTL:             3600,
			Urgency:         webpush.UrgencyHigh,
			// The library pads every message up to the record size (default 4096), which with its header exceeds
			// Mozilla's 4096-byte body limit (HTTP 413). Our payloads are well under 1 KB.
			RecordSize: 2048,
		})
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}

// --- In-site notifications ---

func (h *handler) myNotifications(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	if r.Method == http.MethodPost {
		var in struct {
			IDs []int64 `json:"ids"`
			All bool    `json:"all"`
		}
		if !decodeLimit(w, r, &in, 2048) {
			return
		}
		var err error
		if in.All {
			_, err = h.db.ExecContext(r.Context(), `UPDATE notifications SET read_at=clock_timestamp() WHERE user_id=$1 AND read_at IS NULL`, user)
		} else if len(in.IDs) > 0 && len(in.IDs) <= 100 {
			for _, id := range in.IDs {
				if _, err = h.db.ExecContext(r.Context(), `UPDATE notifications SET read_at=clock_timestamp() WHERE user_id=$1 AND id=$2 AND read_at IS NULL`, user, id); err != nil {
					break
				}
			}
		}
		if err != nil {
			internal(w)
			return
		}
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT n.id,n.kind,n.title,n.body,n.created_at,n.read_at IS NOT NULL FROM notifications n WHERE n.user_id=$1
		AND (n.announcement_id IS NULL OR EXISTS(SELECT 1 FROM announcements a WHERE a.id=n.announcement_id AND a.is_published AND (a.unpublish_at IS NULL OR a.unpublish_at > clock_timestamp())))
		ORDER BY n.id DESC LIMIT 30`, user)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type item struct {
		ID        int64     `json:"id"`
		Kind      string    `json:"kind"`
		Title     string    `json:"title"`
		Body      string    `json:"body"`
		CreatedAt time.Time `json:"createdAt"`
		Read      bool      `json:"read"`
	}
	items := []item{}
	unread := 0
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Kind, &it.Title, &it.Body, &it.CreatedAt, &it.Read) == nil {
			items = append(items, it)
			if !it.Read {
				unread++
			}
		}
	}
	respond(w, http.StatusOK, map[string]any{"unread": unread, "items": items})
}

// --- Staff: mark no-show, broadcast ---

// adminNoShow: the person did not turn up. The seat is freed and the first person on the waitlist is told.
func (h *handler) adminNoShow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Event  string `json:"event"`
		UserID string `json:"userId"`
	}
	if !decodeLimit(w, r, &in, 512) {
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	var title string
	if err := tx.QueryRowContext(r.Context(), `SELECT title FROM signup_events WHERE id=$1 FOR UPDATE`, in.Event).Scan(&title); err != nil {
		failure(w, http.StatusNotFound, "event_unavailable")
		return
	}
	res, err := tx.ExecContext(r.Context(), `UPDATE signups SET status='no_show' WHERE event_id=$1 AND user_id=$2 AND status='confirmed'`, in.Event, in.UserID)
	if err != nil {
		internal(w)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		failure(w, http.StatusNotFound, "not_signed_up")
		return
	}
	promoted, err := promoteWaitlist(r.Context(), tx, in.Event, title)
	if err != nil || tx.Commit() != nil {
		internal(w)
		return
	}
	h.pushPromotions(promoted)
	respond(w, http.StatusOK, map[string]any{"promoted": len(promoted)})
}

// adminNotify: send one message to a group. Audience: "all" (every active attendee), "event:<id>" (confirmed)
// or "event:<id>:waitlist".
func (h *handler) adminNotify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Audience string `json:"audience"`
		Title    string `json:"title"`
		Body     string `json:"body"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if in.Title == "" || len([]rune(in.Title)) > 40 || len([]rune(in.Body)) > 200 {
		failure(w, http.StatusBadRequest, "invalid_message")
		return
	}
	var rows *sql.Rows
	var err error
	switch parts := strings.Split(in.Audience, ":"); {
	case in.Audience == "all":
		rows, err = h.db.QueryContext(r.Context(), `SELECT id FROM users WHERE status='active' AND role='attendee'`)
	case len(parts) == 2 && parts[0] == "event":
		rows, err = h.db.QueryContext(r.Context(), `SELECT user_id FROM signups WHERE event_id=$1 AND status='confirmed'`, parts[1])
	case len(parts) == 3 && parts[0] == "event" && parts[2] == "waitlist":
		rows, err = h.db.QueryContext(r.Context(), `SELECT user_id FROM signups WHERE event_id=$1 AND status='waitlist' ORDER BY created_at`, parts[1])
	default:
		failure(w, http.StatusBadRequest, "invalid_audience")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	var users []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			users = append(users, id)
		}
	}
	rows.Close()
	for _, id := range users {
		if err := addNotification(r.Context(), h.db, id, "broadcast", in.Title, in.Body); err != nil {
			internal(w)
			return
		}
	}
	title, body := in.Title, in.Body
	go func() {
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for _, id := range users {
			wg.Add(1)
			sem <- struct{}{}
			go func(id string) {
				defer wg.Done()
				defer func() { <-sem }()
				h.sendPush(id, title, body, "broadcast")
			}(id)
		}
		wg.Wait()
	}()
	respond(w, http.StatusOK, map[string]int{"recipients": len(users)})
}

// gatherPoint is where people sign up for an event meet before it starts.
func gatherPoint(kind, place string) string {
	switch kind {
	case "workshop":
		return "學人會館 2 樓 多功能會議室 2"
	case "lab":
		return "關鍵中心外面門口"
	}
	if place == "" {
		return "活動現場"
	}
	return place
}

// reminderLoop reminds people signed up for a workshop or lab tour twice: 1 hour before the start, and 10 minutes
// before, telling them where to gather. Waitlisted people are told to wait nearby. Each reminder is sent once.
func (h *handler) reminderLoop() {
	for {
		time.Sleep(time.Minute)
		h.sendReminders("reminded_at", "e.starts_at - interval '60 minutes'", "e.starts_at - interval '10 minutes'", false)
		h.sendReminders("reminded10_at", "e.starts_at - interval '10 minutes'", "COALESCE(e.ends_at, e.starts_at + interval '1 hour')", true)
	}
}

func (h *handler) sendReminders(column, from, until string, final bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rows, err := h.db.QueryContext(ctx, `UPDATE signups s SET `+column+`=clock_timestamp() FROM signup_events e
		WHERE s.event_id=e.id AND e.kind IN ('workshop','lab') AND e.starts_at IS NOT NULL AND s.`+column+` IS NULL AND s.status IN ('confirmed','waitlist')
			AND clock_timestamp() >= `+from+` AND clock_timestamp() < `+until+`
		RETURNING s.user_id, s.status, e.kind, e.title, e.place, e.starts_at`)
	if err != nil {
		slog.Warn("reminder pass failed", "error", err)
		return
	}
	type due struct {
		user, status, kind, title, place string
		starts                           time.Time
	}
	var list []due
	for rows.Next() {
		var d due
		if rows.Scan(&d.user, &d.status, &d.kind, &d.title, &d.place, &d.starts) == nil {
			list = append(list, d)
		}
	}
	rows.Close()
	for _, d := range list {
		at := d.starts.In(taipei).Format("15:04")
		gather := gatherPoint(d.kind, d.place)
		var title, body, kind string
		switch {
		case d.status == "waitlist":
			title, body, kind = "候補提醒", fmt.Sprintf("「%s」%s 開始，你仍在候補。請到%s附近等候，有缺額會立刻通知你。", d.title, at, gather), "reminder-waitlist"
		case final:
			title, body, kind = "10 分鐘後開始，請到集合地點", fmt.Sprintf("「%s」%s 開始，請現在前往%s集合；逾時名額會釋出。", d.title, at, gather), "reminder-10"
		default:
			title, body, kind = "1 小時後開始", fmt.Sprintf("「%s」%s 開始，請預留時間，開始前 10 分鐘到%s集合。", d.title, at, gather), "reminder"
		}
		if err := addNotification(ctx, h.db, d.user, kind, title, body); err != nil {
			slog.Warn("reminder not stored", "error", err)
			continue
		}
		go h.sendPush(d.user, title, body, kind)
	}
}

// knownPushEndpoint accepts only https endpoints on the Web Push services of Chrome/Edge/Android (FCM), Firefox,
// Safari/iOS and Windows (WNS). A subscription pointing anywhere else would turn the server into an HTTP client for
// whatever address a signed-in user typed in.
func knownPushEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "fcm.googleapis.com", host == "android.googleapis.com":
		return true
	}
	for _, suffix := range []string{".push.services.mozilla.com", ".push.apple.com", ".notify.windows.com"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}
