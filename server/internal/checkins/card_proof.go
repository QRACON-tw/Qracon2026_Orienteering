package checkins

import (
	"net/http"
	"strings"
)

type cardCounts struct {
	NTAGUnbound int `json:"ntagUnbound"` // unbound NTAG serials in the database
	Written     int `json:"written"`     // of those, the writer reported a successful write
	Verified    int `json:"verified"`    // of those, the physical card was read back
	Unverified  int `json:"unverified"`
	QRUnbound   int `json:"qrUnbound"`
}

func (h *handler) cardCounts(r *http.Request) (cardCounts, error) {
	var c cardCounts
	err := h.db.QueryRowContext(r.Context(), `SELECT
		count(*) FILTER (WHERE kind='ntag' AND user_id IS NULL AND status='active'),
		count(*) FILTER (WHERE kind='ntag' AND user_id IS NULL AND status='active' AND written_at IS NOT NULL),
		count(*) FILTER (WHERE kind='ntag' AND user_id IS NULL AND status='active' AND verified_at IS NOT NULL),
		count(*) FILTER (WHERE kind='ntag' AND user_id IS NULL AND status='active' AND verified_at IS NULL),
		count(*) FILTER (WHERE kind='qr' AND user_id IS NULL AND status='active')
		FROM nfc_cards`).Scan(&c.NTAGUnbound, &c.Written, &c.Verified, &c.Unverified, &c.QRUnbound)
	return c, err
}

// cardWritten: the card writer reports that a serial was written to a physical tag.
func (h *handler) cardWritten(w http.ResponseWriter, r *http.Request) {
	if !requireSuper(w, r) {
		return
	}
	var in struct {
		Serial string `json:"serial"`
	}
	if !decodeLimit(w, r, &in, 512) {
		return
	}
	serial := strings.ToUpper(strings.TrimSpace(in.Serial))
	res, err := h.db.ExecContext(r.Context(), `UPDATE nfc_cards SET written_at=COALESCE(written_at, clock_timestamp()) WHERE serial=$1`, serial)
	if err != nil {
		internal(w)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		failure(w, http.StatusNotFound, "card_unknown")
		return
	}
	respond(w, http.StatusOK, map[string]string{"serial": serial})
}

// cardVerify: staff read a physical tag back; the serial it carries must be one we issued. Returns whether this
// tag was already verified (a duplicate scan) and the running totals.
func (h *handler) cardVerify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Card string `json:"card"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	serial, ok := parseCardInput(in.Card)
	if !ok {
		failure(w, http.StatusBadRequest, "invalid_card")
		return
	}
	var kind, status, name, ticket string
	var bound, repeat bool
	// 驗卡 now answers "is this card bound to an attendee, and who": the holder's name and ticket come with it.
	err := h.db.QueryRowContext(r.Context(), `SELECT c.kind, c.status, c.user_id IS NOT NULL, c.verified_at IS NOT NULL,
		COALESCE(u.display_name,''), COALESCE(NULLIF(u.nickname,''), k.ticket_type, '')
		FROM nfc_cards c LEFT JOIN users u ON u.id=c.user_id LEFT JOIN kktix_tickets k ON k.user_id=u.id WHERE c.serial=$1`, serial).Scan(&kind, &status, &bound, &repeat, &name, &ticket)
	if err != nil {
		failure(w, http.StatusNotFound, "card_unknown")
		return
	}
	if !repeat {
		if _, err := h.db.ExecContext(r.Context(), `UPDATE nfc_cards SET verified_at=clock_timestamp(), written_at=COALESCE(written_at, clock_timestamp()) WHERE serial=$1`, serial); err != nil {
			internal(w)
			return
		}
	}
	counts, err := h.cardCounts(r)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]any{"serial": serial, "kind": kind, "status": status, "bound": bound, "name": name, "ticket": ticket, "repeat": repeat, "counts": counts})
}

// cardStats feeds the admin 吊牌卡號 tab.
func (h *handler) cardStats(w http.ResponseWriter, r *http.Request) {
	counts, err := h.cardCounts(r)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, counts)
}

// parseCardInput pulls the 10-character serial out of what a tag carries: the card URL (…/b/?c=SERIAL), or a
// bare serial. The URL is matched as written (its "?c=" is lowercase); only a bare serial is upper-cased.
func parseCardInput(raw string) (string, bool) {
	text := strings.TrimSpace(raw)
	if m := cardURL.FindStringSubmatch(text); m != nil {
		return m[1], true
	}
	if m := cardURL.FindStringSubmatch(strings.ToUpper(text)); m != nil && !strings.ContainsAny(text, "/?&=") {
		return m[1], true
	}
	return "", false
}
