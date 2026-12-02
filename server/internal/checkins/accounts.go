package checkins

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"qracon-orienteering/server/internal/auth"
)

// 帳號與權限 (admin): crew members, admins and staff accounts. A crew member without a physical card gets a
// login link instead: the link is the same /b/<serial> URL a card carries, so it signs them in when opened.
func (h *handler) listAccounts(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `SELECT u.id, u.display_name, u.nickname, u.ticket_number, u.role, u.is_super,
			array_to_string(u.teams, ','), u.status,
			CASE WHEN u.is_super AND NOT $1 THEN '' ELSE COALESCE((SELECT serial FROM nfc_cards c WHERE c.user_id=u.id AND c.status='active' ORDER BY bound_at DESC NULLS LAST LIMIT 1), '') END,
			(SELECT COALESCE(sum(points),0) FROM score_events e WHERE e.user_id=u.id AND e.status='posted'),
			u.password_hash LIKE '$%'
		FROM users u WHERE u.role IN ('worker','admin') OR cardinality(u.teams) > 0
		ORDER BY u.is_super DESC, u.role, u.status, u.nickname, u.display_name`, principalSuper(r))
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type account struct {
		UserID   string   `json:"userId"`
		Name     string   `json:"name"`
		Nickname string   `json:"nickname"`
		Account  string   `json:"account"`
		Role     string   `json:"role"`
		Super    bool     `json:"super"`
		Teams    []string `json:"teams"`
		Active   bool     `json:"active"`
		Card     string   `json:"card"`
		QXP      int      `json:"qxp"`
		Password bool     `json:"hasPassword"`
	}
	out := []account{}
	for rows.Next() {
		var a account
		var teams, status string
		if err := rows.Scan(&a.UserID, &a.Name, &a.Nickname, &a.Account, &a.Role, &a.Super, &teams, &status, &a.Card, &a.QXP, &a.Password); err != nil {
			internal(w)
			return
		}
		a.Active = status == "active"
		a.Teams = []string{}
		if teams != "" {
			a.Teams = strings.Split(teams, ",")
		}
		out = append(out, a)
	}
	respond(w, http.StatusOK, out)
}

func cleanTeams(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		if crewTeams[t] && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// updateAccount: change a crew member's nickname/teams, (de)activate an account, or issue a new login link
// (the old card or link stops working).
func (h *handler) updateAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Nickname *string  `json:"nickname"`
		Teams    []string `json:"teams"`
		Active   *bool    `json:"active"`
		NewLink  bool     `json:"newLink"`
		// ResetPassword clears the password; the next computer/tablet sign-in sets a new initial one.
		ResetPassword bool `json:"resetPassword"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	id := r.PathValue("id")
	me, _ := auth.SessionIdentity(r)
	if id == "me" { // the signed-in account itself (e.g. the super admin re-baking their own card)
		id = me
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	var isSuper, crew bool
	if err := tx.QueryRowContext(r.Context(), `SELECT is_super, cardinality(teams) > 0 FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&isSuper, &crew); err != nil {
		failure(w, http.StatusNotFound, "account_unavailable")
		return
	}
	if isSuper && id != me {
		failure(w, http.StatusForbidden, "super_admin_protected")
		return
	}
	if (in.NewLink || in.ResetPassword) && !requireSuper(w, r) {
		return
	}
	if in.ResetPassword {
		if _, err := tx.ExecContext(r.Context(), `UPDATE users SET password_hash='!' WHERE id=$1`, id); err != nil {
			internal(w)
			return
		}
	}
	if in.Nickname != nil {
		nick := strings.TrimSpace(*in.Nickname)
		if n := utf8.RuneCountInString(nick); n == 0 || n > 20 || strings.ContainsAny(nick, "<>@") {
			failure(w, http.StatusBadRequest, "invalid_nickname")
			return
		}
		if taken, err := h.nicknameTaken(r, nick, id); err != nil || taken {
			if err != nil {
				internal(w)
			} else {
				failure(w, http.StatusConflict, "nickname_taken")
			}
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE users SET nickname=$2, display_name=CASE WHEN cardinality(teams)>0 THEN $2 ELSE display_name END WHERE id=$1`, id, nick); err != nil {
			internal(w)
			return
		}
	}
	if in.Teams != nil && crew {
		teams := cleanTeams(in.Teams)
		if len(teams) == 0 {
			failure(w, http.StatusBadRequest, "invalid_teams")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE users SET teams=$2 WHERE id=$1`, id, "{"+strings.Join(teams, ",")+"}"); err != nil {
			internal(w)
			return
		}
	}
	if in.Active != nil {
		if id == me {
			failure(w, http.StatusBadRequest, "cannot_disable_self")
			return
		}
		status := "revoked"
		if *in.Active {
			status = "active"
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE users SET status=$2 WHERE id=$1`, id, status); err != nil {
			internal(w)
			return
		}
	}
	out := map[string]string{}
	if in.NewLink {
		serial, err := h.newSerial(r)
		if err != nil {
			internal(w)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE nfc_cards SET status='revoked' WHERE user_id=$1 AND status='active'`, id); err != nil {
			internal(w)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE nfc_cards SET user_id=$1, bound_at=clock_timestamp(), bound_by=$2 WHERE serial=$3`, id, me, serial); err != nil {
			internal(w)
			return
		}
		out["serial"] = serial
	}
	if err := tx.Commit(); err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, out)
}

// staffActions: the audit trail of every write by admin, worker and crew accounts.
func (h *handler) staffActions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `SELECT a.created_at, COALESCE(NULLIF(u.nickname,''), u.display_name, a.actor_id), a.method, a.path, a.status, a.detail
		FROM staff_actions a LEFT JOIN users u ON u.id=a.actor_id
		WHERE ($1='' OR a.actor_id=$1) ORDER BY a.id DESC LIMIT 300`, r.URL.Query().Get("actor"))
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type action struct {
		At     time.Time `json:"at"`
		Actor  string    `json:"actor"`
		Method string    `json:"method"`
		Path   string    `json:"path"`
		Status int       `json:"status"`
		Detail string    `json:"detail"`
	}
	out := []action{}
	for rows.Next() {
		var a action
		if rows.Scan(&a.At, &a.Actor, &a.Method, &a.Path, &a.Status, &a.Detail) == nil {
			out = append(out, a)
		}
	}
	respond(w, http.StatusOK, out)
}
