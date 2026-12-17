package checkins

import (
	"database/sql"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"qracon-orienteering/server/internal/auth"
)

// walkInTicketType is the ticket type every on-site purchase gets.
const walkInTicketType = "現場加購票"

// hasLunchSQL is the same eligibility rule the lunch counter uses: an explicit lunch_eligible wins, otherwise the KKTIX
// voucher flag or a ticket type that includes a meal.
const hasLunchSQL = `COALESCE(u.lunch_eligible, COALESCE(k.lunch_voucher, false) OR (position('含餐' in COALESCE(k.ticket_type, ''))>0 AND position('不含餐' in k.ticket_type)=0))`

// walkIn is the one-step on-site desk: a staff member picks what is being bought (a ticket, with or without a meal,
// or only a meal coupon for someone who already has a ticket) and the attendee fills in their own details.
//
//	kind "ticket": name, email (required), nickname, diet ("" | meat | veg; a diet adds a meal coupon) -> new attendee
//	kind "meal":   one of userId | scan | account, diet (meat | veg)                                   -> coupon for an existing one
func (h *handler) walkIn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind     string `json:"kind"`
		Name     string `json:"name"`
		Nickname string `json:"nickname"`
		Email    string `json:"email"`
		Diet     string `json:"diet"`
		UserID   string `json:"userId"`
		Scan     string `json:"scan"`
		Account  string `json:"account"`
	}
	if !decodeLimit(w, r, &in, 4096) {
		return
	}
	if in.Diet != "" && in.Diet != "meat" && in.Diet != "veg" {
		failure(w, http.StatusBadRequest, "invalid_diet")
		return
	}
	principal, _ := auth.PrincipalFromRequest(r)
	ctx := r.Context()
	switch in.Kind {
	case "ticket":
		name, nick, email := strings.TrimSpace(in.Name), strings.TrimSpace(in.Nickname), strings.TrimSpace(in.Email)
		if name == "" || utf8.RuneCountInString(name) > 40 || utf8.RuneCountInString(nick) > 20 {
			failure(w, http.StatusBadRequest, "invalid_name")
			return
		}
		if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 120 {
			failure(w, http.StatusBadRequest, "invalid_email")
			return
		}
		if taken, err := h.nicknameTaken(r, nick, ""); err != nil || taken {
			if err != nil {
				internal(w)
			} else {
				failure(w, http.StatusConflict, "nickname_taken")
			}
			return
		}
		id, account, _, err := h.createWalkIn(ctx, name, nick, walkInTicketType, email)
		if err != nil {
			internal(w)
			return
		}
		if err := h.recordWalkIn(r, id, "walkin-ticket", in.Diet, principal.ID); err != nil {
			internal(w)
			return
		}
		respond(w, http.StatusCreated, map[string]any{"userId": id, "account": account, "name": name, "diet": in.Diet})
	case "meal":
		if in.Diet == "" {
			failure(w, http.StatusBadRequest, "invalid_diet")
			return
		}
		user := strings.TrimSpace(in.UserID)
		var err error
		switch {
		case user != "":
		case strings.TrimSpace(in.Scan) != "":
			var ok bool
			if user, ok, err = h.participantFromScan(r, in.Scan); err == nil && !ok {
				user = ""
			}
		case strings.TrimSpace(in.Account) != "":
			err = h.db.QueryRowContext(ctx, `SELECT id FROM users WHERE ticket_number=$1 AND role='attendee'`, strings.TrimSpace(in.Account)).Scan(&user)
			if errors.Is(err, sql.ErrNoRows) {
				err = nil
			}
		}
		if err != nil {
			internal(w)
			return
		}
		if user == "" {
			failure(w, http.StatusNotFound, "participant_unavailable")
			return
		}
		var name string
		var active, lunch bool
		err = h.db.QueryRowContext(ctx, `SELECT u.display_name, u.status='active', `+hasLunchSQL+` FROM users u
			LEFT JOIN kktix_tickets k ON k.user_id=u.id WHERE u.id=$1 AND u.role='attendee' AND cardinality(u.teams)=0`, user).Scan(&name, &active, &lunch)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
			failure(w, http.StatusNotFound, "participant_unavailable")
			return
		}
		if err != nil {
			internal(w)
			return
		}
		if lunch {
			failure(w, http.StatusConflict, "already_has_lunch")
			return
		}
		if err := h.recordWalkIn(r, user, lunchAddonTarget, in.Diet, principal.ID); err != nil {
			internal(w)
			return
		}
		respond(w, http.StatusOK, map[string]any{"userId": user, "name": name, "diet": in.Diet})
	default:
		failure(w, http.StatusBadRequest, "invalid_kind")
	}
}

// recordWalkIn logs who sold what and, when a meal is part of it, marks the person as having a meal coupon with their diet.
// A ticket with a meal logs two rows (the ticket and the coupon) so the lunch statistics and the activity list keep working.
func (h *handler) recordWalkIn(r *http.Request, user, target, diet, actor string) error {
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	log := func(target string) error {
		_, err := tx.ExecContext(r.Context(), `INSERT INTO participation_logs(id,user_id,target,action,points,actor_id)
			VALUES(gen_random_uuid()::text,$1,$2,'purchase',0,$3)`, user, target, actor)
		return err
	}
	if err := log(target); err != nil {
		return err
	}
	if diet != "" {
		if target != lunchAddonTarget {
			if err := log(lunchAddonTarget); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE users SET lunch_eligible=true, diet=$2 WHERE id=$1`, user, diet); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// walkInFind lets the desk pick an existing attendee by name for a meal-only coupon (at least two characters, eight results).
func (h *handler) walkInFind(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query string `json:"q"`
		Scan  string `json:"scan"` // a scanned ticket / card / personal QR: resolves to that one person
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	q, like, byID := strings.TrimSpace(in.Query), "", ""
	if scan := strings.TrimSpace(in.Scan); scan != "" {
		user, ok, err := h.participantFromScan(r, scan)
		if err != nil {
			internal(w)
			return
		}
		if !ok {
			respond(w, http.StatusOK, map[string]any{"matches": []any{}})
			return
		}
		byID = user
	} else {
		if utf8.RuneCountInString(q) < 2 {
			respond(w, http.StatusOK, map[string]any{"matches": []any{}})
			return
		}
		like = "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(q)) + "%"
	}
	rows, err := h.db.QueryContext(r.Context(), `SELECT u.id, u.display_name, COALESCE(u.nickname,''), COALESCE(k.ticket_type,''), `+hasLunchSQL+`
		FROM users u LEFT JOIN kktix_tickets k ON k.user_id=u.id
		WHERE u.role='attendee' AND u.status='active' AND cardinality(u.teams)=0
			AND (($2<>'' AND u.id=$2) OR ($2='' AND (lower(u.display_name) LIKE $1 OR lower(COALESCE(u.nickname,'')) LIKE $1)))
		ORDER BY u.display_name LIMIT 8`, like, byID)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type match struct {
		UserID     string `json:"userId"`
		Name       string `json:"name"`
		Nickname   string `json:"nickname,omitempty"`
		TicketType string `json:"ticketType"`
		HasLunch   bool   `json:"hasLunch"`
	}
	out := []match{}
	for rows.Next() {
		var m match
		if err := rows.Scan(&m.UserID, &m.Name, &m.Nickname, &m.TicketType, &m.HasLunch); err != nil {
			internal(w)
			return
		}
		out = append(out, m)
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]any{"matches": out})
}
