package checkins

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"qracon-orienteering/server/internal/auth"
)

// editParticipant: admin corrections from 參加者總表. Only provided fields change. QXP is adjusted by a
// signed delta recorded in the score ledger with a reason, so history stays auditable.
func (h *handler) editParticipant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       *string `json:"name"`
		Nickname   *string `json:"nickname"`
		Remove     bool    `json:"remove"`
		TicketType *string `json:"ticketType"`
		Email      *string `json:"email"`
		Lunch      *string `json:"lunch"` // received | pending | none
		QXPDelta   int     `json:"qxpDelta"`
		Reason     string  `json:"reason"`
	}
	if !decodeLimit(w, r, &in, 4096) {
		return
	}
	user := r.PathValue("id")
	actor, _ := auth.SessionIdentity(r)
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" || utf8.RuneCountInString(v) > 40 {
			failure(w, http.StatusBadRequest, "invalid_name")
			return
		}
		in.Name = &v
	}
	if in.Nickname != nil {
		v := strings.TrimSpace(*in.Nickname)
		if utf8.RuneCountInString(v) > 20 {
			failure(w, http.StatusBadRequest, "invalid_nickname")
			return
		}
		in.Nickname = &v
		if taken, err := h.nicknameTaken(r, v, user); err != nil || taken {
			if err != nil {
				internal(w)
			} else {
				failure(w, http.StatusConflict, "nickname_taken")
			}
			return
		}
	}
	if in.QXPDelta != 0 && (in.QXPDelta < -5000 || in.QXPDelta > 5000 || strings.TrimSpace(in.Reason) == "") {
		failure(w, http.StatusBadRequest, "invalid_adjustment")
		return
	}
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	var qxp int
	var isSuper bool
	err = tx.QueryRowContext(ctx, `SELECT (SELECT COALESCE(sum(points),0) FROM score_events WHERE user_id=u.id AND status='posted'), u.is_super
		FROM users u WHERE u.id=$1 AND u.role='attendee' FOR UPDATE`, user).Scan(&qxp, &isSuper)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if isSuper && user != actor {
		failure(w, http.StatusForbidden, "super_admin_protected")
		return
	}
	exec := func(q string, args ...any) bool {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			internal(w)
			return false
		}
		return true
	}
	if in.Name != nil && !exec(`UPDATE users SET display_name=$2 WHERE id=$1`, user, *in.Name) {
		return
	}
	if in.Nickname != nil && !exec(`UPDATE users SET nickname=$2 WHERE id=$1`, user, *in.Nickname) {
		return
	}
	// Remove = deactivate (keeps scores and history); the card stops working.
	if in.Remove && (!exec(`UPDATE users SET status='revoked' WHERE id=$1`, user) || !exec(`UPDATE nfc_cards SET status='revoked' WHERE user_id=$1 AND status='active'`, user)) {
		return
	}
	if in.TicketType != nil && !exec(`UPDATE kktix_tickets SET ticket_type=$2 WHERE user_id=$1`, user, strings.TrimSpace(*in.TicketType)) {
		return
	}
	if in.Email != nil && !exec(`UPDATE kktix_tickets SET email=$2 WHERE user_id=$1`, user, strings.TrimSpace(*in.Email)) {
		return
	}
	if in.Lunch != nil {
		switch *in.Lunch {
		case "received":
			if !exec(`UPDATE users SET lunch_eligible=true WHERE id=$1`, user) || !exec(`INSERT INTO participation_logs(id,user_id,target,action,points,actor_id) VALUES(gen_random_uuid()::text,$1,'lunch','receive',0,$2) ON CONFLICT DO NOTHING`, user, actor) {
				return
			}
		case "pending", "none":
			if !exec(`UPDATE users SET lunch_eligible=$2 WHERE id=$1`, user, *in.Lunch == "pending") || !exec(`DELETE FROM participation_logs WHERE user_id=$1 AND target='lunch'`, user) {
				return
			}
		default:
			failure(w, http.StatusBadRequest, "invalid_lunch")
			return
		}
	}
	if in.QXPDelta != 0 {
		if qxp+in.QXPDelta < 0 {
			failure(w, http.StatusBadRequest, "qxp_negative")
			return
		}
		if !exec(`WITH n AS (SELECT gen_random_uuid()::text AS id) INSERT INTO score_events(id,user_id,rule_id,points,ref_type,ref_id,dedupe_key,reason,actor_id)
			SELECT n.id,$1,'admin_adjust',$2,'admin',$1,'admin:'||n.id,$3,$4 FROM n`, user, in.QXPDelta, strings.TrimSpace(in.Reason), actor) {
			return
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"ok": true})
}

// addAttendee: admins add a walk-in / missing attendee by hand. A kktix_tickets row (with a synthetic id and
// QR serial) keeps ticket type and e-mail in the same place as imported attendees.
func (h *handler) addAttendee(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string `json:"name"`
		Nickname   string `json:"nickname"`
		TicketType string `json:"ticketType"`
		Email      string `json:"email"`
	}
	if !decodeLimit(w, r, &in, 4096) {
		return
	}
	name, nick := strings.TrimSpace(in.Name), strings.TrimSpace(in.Nickname)
	if name == "" || utf8.RuneCountInString(name) > 40 || utf8.RuneCountInString(nick) > 20 {
		failure(w, http.StatusBadRequest, "invalid_name")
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
	ticket := strings.TrimSpace(in.TicketType)
	if ticket == "" {
		ticket = "現場加入"
	}
	id, account, qr, err := h.createWalkIn(r.Context(), name, nick, ticket, strings.TrimSpace(in.Email))
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"userId": id, "account": account, "qr": qr})
}

// createWalkIn inserts a hand-added attendee. The QR content uses the same 32-character shape as a KKTIX ticket so the
// reception and participation scanners accept it; the admin shows it right after adding the person.
func (h *handler) createWalkIn(ctx context.Context, name, nick, ticket, email string) (id, account, qr string, err error) {
	if qr, err = newManualQR(); err != nil {
		return
	}
	err = h.db.QueryRowContext(ctx, `WITH k AS (SELECT upper(substr(md5(gen_random_uuid()::text),1,8)) AS code),
		u AS (INSERT INTO users(id,ticket_number,password_hash,display_name,nickname,avatar_id,role,status)
			SELECT 'manual-'||lower(code),'MANUAL-'||code,'!',$1,$2,'quantum-scout','attendee','active' FROM k RETURNING id, ticket_number),
		t AS (INSERT INTO kktix_tickets(user_id,kktix_id,qr_serial,ticket_type,email) SELECT id,'manual:'||id,$5,$3,$4 FROM u)
		SELECT id, ticket_number FROM u`, name, nick, ticket, email, qr).Scan(&id, &account)
	return
}

// newManualQR returns 32 random lowercase hex characters (the KKTIX ticket QR shape).
func newManualQR() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// attendeeQR returns the scannable QR content of a hand-added attendee. Rows created before the QR existed
// carry a "manual:…" serial that the scanners reject; the first request swaps it for a scannable one.
func (h *handler) attendeeQR(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !strings.HasPrefix(id, "manual-") {
		failure(w, http.StatusNotFound, "ticket_unavailable")
		return
	}
	var qr, name, account string
	err := h.db.QueryRowContext(r.Context(), `SELECT k.qr_serial, u.display_name, u.ticket_number FROM kktix_tickets k
		JOIN users u ON u.id=k.user_id WHERE k.user_id=$1 AND u.status='active'`, id).Scan(&qr, &name, &account)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "ticket_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if !kktixQRPattern.MatchString(qr) {
		fresh, err := newManualQR()
		if err != nil {
			internal(w)
			return
		}
		if _, err := h.db.ExecContext(r.Context(), `UPDATE kktix_tickets SET qr_serial=$2 WHERE user_id=$1`, id, fresh); err != nil {
			internal(w)
			return
		}
		qr = fresh
	}
	respond(w, http.StatusOK, map[string]string{"userId": id, "account": account, "name": name, "qr": qr})
}
