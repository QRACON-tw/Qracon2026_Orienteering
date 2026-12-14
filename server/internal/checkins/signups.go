package checkins

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
)

type signupEvent struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Group    string     `json:"group"`
	Title    string     `json:"title"`
	StartsAt *time.Time `json:"startsAt,omitempty"`
	EndsAt   *time.Time `json:"endsAt,omitempty"`
	Place    string     `json:"place"`
	Capacity int        `json:"capacity"`
	Taken    int        `json:"taken"`
	// WaitlistCapacity seats may queue once Taken reaches Capacity; Waitlisted is how many are queued now.
	WaitlistCapacity int        `json:"waitlistCapacity"`
	Waitlisted       int        `json:"waitlisted"`
	OpensAt          time.Time  `json:"opensAt"`
	ClosesAt         *time.Time `json:"closesAt,omitempty"`
	Note             string     `json:"note"`
	Open             bool       `json:"open"`
}

// loadSignupEvents lists the sign-up events. Private sessions (private_order set) are included only for the admin.
func (h *handler) loadSignupEvents(ctx context.Context, includePrivate bool) ([]signupEvent, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT e.id, e.kind, e.grp, e.title, e.starts_at, e.ends_at, e.place, e.capacity,
			(SELECT count(*) FROM signups s WHERE s.event_id=e.id AND s.status='confirmed'), e.waitlist_capacity,
			(SELECT count(*) FROM signups s WHERE s.event_id=e.id AND s.status='waitlist'), e.opens_at, e.closes_at, e.note,
			CASE WHEN e.kind='lab' THEN (e.starts_at IS NULL OR clock_timestamp() < e.starts_at - interval '15 minutes')
				ELSE clock_timestamp() >= e.opens_at AND (e.closes_at IS NULL OR clock_timestamp() < e.closes_at) END
		FROM signup_events e WHERE $1 OR e.private_order='' ORDER BY e.position, e.id`, includePrivate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []signupEvent{}
	for rows.Next() {
		var e signupEvent
		var starts, ends, closes sql.NullTime
		if err := rows.Scan(&e.ID, &e.Kind, &e.Group, &e.Title, &starts, &ends, &e.Place, &e.Capacity, &e.Taken, &e.WaitlistCapacity, &e.Waitlisted, &e.OpensAt, &closes, &e.Note, &e.Open); err != nil {
			return nil, err
		}
		if starts.Valid {
			e.StartsAt = &starts.Time
		}
		if ends.Valid {
			e.EndsAt = &ends.Time
		}
		if closes.Valid {
			e.ClosesAt = &closes.Time
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// publicSignupEvents: event info for the sign-up site and the in-game popup (no personal data).
func (h *handler) publicSignupEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.loadSignupEvents(r.Context(), false)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, events)
}

var errSignup = map[string]int{"event_unavailable": 404, "signup_closed": 409, "event_full": 409, "already_in_group": 409, "not_signed_up": 404}

type signupFailure string

func (e signupFailure) Error() string { return string(e) }

// signUp adds or removes one person's sign-up, enforcing the window, capacity and one-per-group. When the
// event is full a sign-up joins the waitlist (if it has room); a freed seat goes to the first person waiting.
func (h *handler) signUp(ctx context.Context, user, eventID, source string, cancel, force bool) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var grp, kind, title, privateOrder string
	var capacity, waitCapacity, taken, waiting int
	var open bool
	var lockedUser string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND status='active' FOR UPDATE`, user).Scan(&lockedUser); err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `SELECT grp, kind, title, capacity, waitlist_capacity, private_order,
			CASE WHEN kind='lab' THEN (starts_at IS NULL OR clock_timestamp() < starts_at - interval '15 minutes')
				ELSE clock_timestamp() >= opens_at AND (closes_at IS NULL OR clock_timestamp() < closes_at) END
		FROM signup_events e WHERE id=$1 FOR UPDATE`, eventID).Scan(&grp, &kind, &title, &capacity, &waitCapacity, &privateOrder, &open)
	if errors.Is(err, sql.ErrNoRows) {
		return signupFailure("event_unavailable")
	}
	if err != nil {
		return err
	}
	if privateOrder != "" && !force {
		var own bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM kktix_tickets WHERE user_id=$1 AND order_no=$2)`, user, privateOrder).Scan(&own); err != nil {
			return err
		}
		if !own {
			return signupFailure("event_unavailable")
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status='confirmed'), count(*) FILTER (WHERE status='waitlist')
		FROM signups WHERE event_id=$1`, eventID).Scan(&taken, &waiting); err != nil {
		return err
	}
	if !open && !force {
		return signupFailure("signup_closed")
	}
	if cancel {
		var was string
		err := tx.QueryRowContext(ctx, `DELETE FROM signups WHERE event_id=$1 AND user_id=$2 RETURNING status`, eventID, user).Scan(&was)
		if errors.Is(err, sql.ErrNoRows) {
			return signupFailure("not_signed_up")
		}
		if err != nil {
			return err
		}
		var promoted []promotion
		if was == "confirmed" {
			if promoted, err = promoteWaitlist(ctx, tx, eventID, title); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		h.pushPromotions(promoted)
		return nil
	}
	var mine, mineStatus string
	err = tx.QueryRowContext(ctx, `SELECT event_id, status FROM signups WHERE user_id=$1 AND grp=$2`, user, grp).Scan(&mine, &mineStatus)
	if err == nil {
		if mine == eventID {
			return tx.Commit() // already signed up (or waiting) for this one
		}
		return signupFailure("already_in_group")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	status := "confirmed"
	if taken >= capacity && !force {
		if waitCapacity <= 0 || waiting >= waitCapacity {
			return signupFailure("event_full")
		}
		status = "waitlist"
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO signups(event_id,grp,user_id,source,status) VALUES($1,$2,$3,$4,$5)`, eventID, grp, user, source, status); err != nil {
		return err
	}
	if status == "waitlist" {
		if err := addNotification(ctx, tx, user, "waitlist", "已加入候補", fmt.Sprintf("「%s」目前額滿，你是候補第 %d 位。有名額時會立刻通知你，請保持開啟通知。", title, waiting+1)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func signupError(w http.ResponseWriter, err error) {
	var f signupFailure
	if errors.As(err, &f) {
		failure(w, errSignup[string(f)], string(f))
		return
	}
	internal(w)
}

// --- Sign-up site: identity = KKTIX e-mail + order number (rate limited per IP) ---

// signupAllowed: at most 30 verify/sign-up attempts per client IP per 10 minutes, counted in the database
// (survives restarts, shared across processes). Fails closed if the database is unavailable.
func (h *handler) signupAllowed(r *http.Request) bool {
	ip, ok := h.authentication.ClientIP(r)
	if !ok {
		return false
	}
	sum := sha256.Sum256([]byte("signup:" + ip))
	key := hex.EncodeToString(sum[:])
	ctx := r.Context()
	if _, err := h.db.ExecContext(ctx, `DELETE FROM signup_attempts WHERE attempted_at < clock_timestamp() - interval '1 hour'`); err != nil {
		return false
	}
	var recent int
	if err := h.db.QueryRowContext(ctx, `WITH ins AS (INSERT INTO signup_attempts(ip_hash) VALUES($1))
		SELECT count(*) FROM signup_attempts WHERE ip_hash=$1 AND attempted_at > clock_timestamp() - interval '10 minutes'`, key).Scan(&recent); err != nil {
		return false
	}
	// The count does not include the row being inserted in the same statement.
	return recent < 30
}

type siteTicket struct {
	Index      int      `json:"index"`
	Label      string   `json:"label"`
	TicketType string   `json:"ticketType"`
	Signups    []string `json:"signups"`
	Waitlist   []string `json:"waitlist"`
	userID     string
}

func (h *handler) ticketsFor(ctx context.Context, email, order string) ([]siteTicket, error) {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(order) == "" {
		return []siteTicket{}, nil
	}
	rows, err := h.db.QueryContext(ctx, `SELECT k.user_id, k.ticket_type,
			COALESCE((SELECT array_to_string(array_agg(event_id ORDER BY event_id), ',') FROM signups s WHERE s.user_id=k.user_id AND s.status<>'no_show'), ''),
			COALESCE((SELECT array_to_string(array_agg(event_id ORDER BY event_id), ',') FROM signups s WHERE s.user_id=k.user_id AND s.status='waitlist'), '')
		FROM kktix_tickets k JOIN users u ON u.id=k.user_id AND u.status='active'
		WHERE lower(k.email)=lower($1) AND k.order_no=$2 ORDER BY length(k.kktix_id), k.kktix_id`, strings.TrimSpace(email), strings.TrimSpace(order))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []siteTicket{}
	for rows.Next() {
		var t siteTicket
		var list, waiting string
		if err := rows.Scan(&t.userID, &t.TicketType, &list, &waiting); err != nil {
			return nil, err
		}
		t.Index = len(out) + 1
		t.Signups = []string{}
		t.Waitlist = []string{}
		if list != "" {
			t.Signups = strings.Split(list, ",")
		}
		if waiting != "" {
			t.Waitlist = strings.Split(waiting, ",")
		}
		out = append(out, t)
	}
	for i := range out {
		out[i].Label = out[i].TicketType
		if len(out) > 1 {
			out[i].Label = signupLabel(i+1, out[i].TicketType)
		}
	}
	return out, rows.Err()
}

func signupLabel(index int, ticketType string) string {
	return fmt.Sprintf("#%02d %s", index, ticketType)
}

func (h *handler) siteVerify(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Order string }
	if !decodeLimit(w, r, &in, 1024) {
		return
	}
	if !h.signupAllowed(r) {
		failure(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	tickets, err := h.ticketsFor(r.Context(), in.Email, in.Order)
	if err != nil {
		internal(w)
		return
	}
	if len(tickets) == 0 {
		failure(w, http.StatusNotFound, "registration_not_found")
		return
	}
	respond(w, http.StatusOK, map[string]any{"tickets": tickets})
}

// siteSignup: the sign-up site may only book workshops; lab tours are booked on the day inside the game.
func (h *handler) siteSignup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email, Order, Event string
		Ticket              int
		Cancel              bool
	}
	if !decodeLimit(w, r, &in, 1024) {
		return
	}
	if !h.signupAllowed(r) {
		failure(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	tickets, err := h.ticketsFor(r.Context(), in.Email, in.Order)
	if err != nil {
		internal(w)
		return
	}
	if in.Ticket < 1 || in.Ticket > len(tickets) {
		failure(w, http.StatusNotFound, "registration_not_found")
		return
	}
	var kind string
	if err := h.db.QueryRowContext(r.Context(), `SELECT kind FROM signup_events WHERE id=$1`, in.Event).Scan(&kind); err != nil || kind != "workshop" {
		failure(w, http.StatusNotFound, "event_unavailable")
		return
	}
	if err := h.signUp(r.Context(), tickets[in.Ticket-1].userID, in.Event, "site", in.Cancel, false); err != nil {
		signupError(w, err)
		return
	}
	tickets, err = h.ticketsFor(r.Context(), in.Email, in.Order)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]any{"tickets": tickets})
}

// --- In-game (signed-in attendee) ---

func (h *handler) mySignups(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	if r.Method == http.MethodPost {
		if principal, _ := auth.PrincipalFromRequest(r); principal.Role == "admin" && !principal.Super {
			failure(w, http.StatusForbidden, "forbidden")
			return
		}
		var in struct {
			Event  string `json:"event"`
			Cancel bool   `json:"cancel"`
		}
		if !decodeLimit(w, r, &in, 512) {
			return
		}
		if err := h.signUp(r.Context(), user, in.Event, "game", in.Cancel, false); err != nil {
			signupError(w, err)
			return
		}
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT event_id, grp, status FROM signups WHERE user_id=$1 AND status<>'no_show'`, user)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type mine struct {
		Event  string `json:"event"`
		Group  string `json:"group"`
		Status string `json:"status"`
	}
	out := []mine{}
	for rows.Next() {
		var m mine
		if rows.Scan(&m.Event, &m.Group, &m.Status) == nil {
			out = append(out, m)
		}
	}
	respond(w, http.StatusOK, out)
}

// --- Admin ---

func (h *handler) adminSignups(w http.ResponseWriter, r *http.Request) {
	events, err := h.loadSignupEvents(r.Context(), true)
	if err != nil {
		internal(w)
		return
	}
	type person struct {
		Event     string    `json:"event"`
		UserID    string    `json:"userId"`
		Name      string    `json:"name"`
		Nickname  string    `json:"nickname"`
		Account   string    `json:"account"`
		Email     string    `json:"email"`
		Source    string    `json:"source"`
		Status    string    `json:"status"`
		At        time.Time `json:"at"`
		CheckedIn bool      `json:"checkedIn"`
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT s.event_id, u.id, u.display_name, u.nickname, u.ticket_number, COALESCE(k.email,''), s.source, s.status, s.created_at,
		EXISTS(SELECT 1 FROM participation_logs l WHERE l.user_id=u.id AND l.target=s.event_id AND l.action='checkin')
		FROM signups s JOIN users u ON u.id=s.user_id LEFT JOIN kktix_tickets k ON k.user_id=u.id ORDER BY s.created_at`)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	people := []person{}
	for rows.Next() {
		var p person
		if rows.Scan(&p.Event, &p.UserID, &p.Name, &p.Nickname, &p.Account, &p.Email, &p.Source, &p.Status, &p.At, &p.CheckedIn) == nil {
			people = append(people, p)
		}
	}
	respond(w, http.StatusOK, map[string]any{"events": events, "people": people})
}

// adminSignupChange: add (by account) or remove a person, ignoring the window and capacity.
func (h *handler) adminSignupChange(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Event   string `json:"event"`
		UserID  string `json:"userId"`
		Account string `json:"account"`
		Remove  bool   `json:"remove"`
	}
	if !decodeLimit(w, r, &in, 1024) {
		return
	}
	user := in.UserID
	if user == "" {
		err := h.db.QueryRowContext(r.Context(), `SELECT id FROM users WHERE upper(ticket_number)=upper($1) AND status='active'`, strings.TrimSpace(in.Account)).Scan(&user)
		if err != nil {
			failure(w, http.StatusNotFound, "participant_unavailable")
			return
		}
	}
	if err := h.signUp(r.Context(), user, in.Event, "admin", in.Remove, true); err != nil {
		signupError(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"ok": true})
}

// adminSignupEvent: edit an event's details (workshop details arrive later).
func (h *handler) adminSignupEvent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title    string     `json:"title"`
		StartsAt *time.Time `json:"startsAt"`
		EndsAt   *time.Time `json:"endsAt"`
		Place    string     `json:"place"`
		Capacity int        `json:"capacity"`
		// Waitlist is optional: omit it to keep the current waitlist size.
		Waitlist *int       `json:"waitlistCapacity"`
		OpensAt  time.Time  `json:"opensAt"`
		ClosesAt *time.Time `json:"closesAt"`
		Note     string     `json:"note"`
	}
	if !decodeLimit(w, r, &in, 4096) {
		return
	}
	if strings.TrimSpace(in.Title) == "" || in.Capacity < 0 || in.OpensAt.IsZero() || (in.Waitlist != nil && *in.Waitlist < 0) {
		failure(w, http.StatusBadRequest, "invalid_event")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(r.Context(), `UPDATE signup_events SET title=$2, starts_at=$3, ends_at=$4, place=$5, capacity=$6, opens_at=$7, closes_at=$8, note=$9,
			waitlist_capacity=COALESCE($10, waitlist_capacity) WHERE id=$1`,
		r.PathValue("id"), strings.TrimSpace(in.Title), in.StartsAt, in.EndsAt, strings.TrimSpace(in.Place), in.Capacity, in.OpensAt, in.ClosesAt, strings.TrimSpace(in.Note), in.Waitlist)
	if err != nil {
		internal(w)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		failure(w, http.StatusNotFound, "event_unavailable")
		return
	}
	// A larger capacity frees seats for the people waiting.
	promoted, err := promoteWaitlist(r.Context(), tx, r.PathValue("id"), strings.TrimSpace(in.Title))
	if err != nil || tx.Commit() != nil {
		internal(w)
		return
	}
	h.pushPromotions(promoted)
	respond(w, http.StatusOK, map[string]bool{"ok": true})
}
