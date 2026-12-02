package checkins

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"qracon-orienteering/server/internal/auth"
)

// identityPrefix marks the text inside a personal identity QR so staff scanners can tell it apart from
// check-in links. The code rotates every 30 seconds, so a screenshot stops working almost immediately.
const identityPrefix = "QRACON-ID:"

// identityCode issues the caller's current rotating identity code.
func (h *handler) identityCode(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	now := time.Now()
	respond(w, http.StatusOK, map[string]any{
		"text":      identityPrefix + h.sign("id", user, now.Unix()/30),
		"refreshMs": 30000 - now.UnixMilli()%30000,
	})
}

// identityLookup lets staff resolve a scanned identity code to the attendee it belongs to.
func (h *handler) identityLookup(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if len(code) > len(identityPrefix) && code[:len(identityPrefix)] == identityPrefix {
		code = code[len(identityPrefix):]
	}
	user, ok := h.verify("id", code, time.Now())
	if !ok {
		failure(w, http.StatusGone, "code_expired")
		return
	}
	var out struct {
		ID          string `json:"userId"`
		DisplayName string `json:"displayName"`
		Ticket      string `json:"ticketNumber"`
		Role        string `json:"role"`
	}
	err := h.db.QueryRowContext(r.Context(), `SELECT id, COALESCE(NULLIF(nickname,''),display_name,''), ticket_number, role FROM users WHERE id=$1 AND status='active'`, user).
		Scan(&out.ID, &out.DisplayName, &out.Ticket, &out.Role)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, out)
}
