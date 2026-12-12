package checkins

import "net/http"

// listParticipants feeds the desktop admin 參加者總表: one row per active attendee.
// Game count = distinct games with any participation log; talk count = sessions checked in.
func (h *handler) listParticipants(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT u.id, u.display_name, u.nickname, array_to_string(u.teams, '、'), u.ticket_number, COALESCE(k.kktix_id,''), COALESCE(k.order_no,''), COALESCE(k.ticket_type, ''), COALESCE(k.email, ''), k.user_id IS NOT NULL, CASE WHEN u.is_super AND NOT $1 THEN '' ELSE COALESCE(c.serial, '') END,
			EXISTS(SELECT 1 FROM participation_logs p WHERE p.user_id=u.id AND p.target='lunch'), COALESCE(u.lunch_eligible, COALESCE(k.lunch_voucher, false) OR (position('含餐' in COALESCE(k.ticket_type, ''))>0 AND position('不含餐' in k.ticket_type)=0)),
			(SELECT count(DISTINCT p.target) FROM participation_logs p WHERE p.user_id=u.id AND p.target LIKE 'game-%'),
			(SELECT count(*) FROM station_checkins s WHERE s.user_id=u.id),
			(SELECT COALESCE(sum(e.points), 0) FROM score_events e WHERE e.user_id=u.id AND e.status='posted'),
			(SELECT count(*) FROM poster_scans ps WHERE ps.user_id=u.id)
		FROM users u
		LEFT JOIN kktix_tickets k ON k.user_id=u.id
		LEFT JOIN nfc_cards c ON c.user_id=u.id AND c.status='active'
		WHERE u.role='attendee' AND u.status='active'
		ORDER BY u.display_name, u.id`, principalSuper(r))
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type row struct {
		UserID      string `json:"userId"`
		Name        string `json:"name"`
		Nickname    string `json:"nickname"`
		Teams       string `json:"teams"`
		KKTIXID     string `json:"kktixId"`
		OrderNo     string `json:"orderNo"`
		Account     string `json:"account"`
		TicketType  string `json:"ticketType"`
		Email       string `json:"email"`
		KKTIX       bool   `json:"kktix"`
		Card        string `json:"card"`
		Lunch       bool   `json:"lunch"`
		LunchTicket bool   `json:"lunchTicket"`
		Games       int    `json:"games"`
		Talks       int    `json:"talks"`
		QXP         int    `json:"qxp"`
		Posters     int    `json:"posters"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.UserID, &x.Name, &x.Nickname, &x.Teams, &x.Account, &x.KKTIXID, &x.OrderNo, &x.TicketType, &x.Email, &x.KKTIX, &x.Card, &x.Lunch, &x.LunchTicket, &x.Games, &x.Talks, &x.QXP, &x.Posters); err != nil {
			internal(w)
			return
		}
		out = append(out, x)
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, out)
}

// overview feeds the admin 總覽: attendee count and attendees with any interaction (check-in, quiz, staff
// registration, poster, reflection, co-edit, or any scored event).
func (h *handler) overview(w http.ResponseWriter, r *http.Request) {
	var attendees, interacted int
	err := h.db.QueryRowContext(r.Context(), `
		WITH a AS (SELECT id FROM users WHERE role='attendee' AND status='active' AND cardinality(teams)=0),
		i AS (
			SELECT user_id FROM station_checkins UNION SELECT user_id FROM quiz_attempts
			UNION SELECT user_id FROM participation_logs UNION SELECT user_id FROM poster_scans
			UNION SELECT user_id FROM reflections UNION SELECT user_id FROM note_updates
			UNION SELECT user_id FROM score_events WHERE status='posted')
		SELECT (SELECT count(*) FROM a), (SELECT count(*) FROM a WHERE id IN (SELECT user_id FROM i))`).Scan(&attendees, &interacted)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]int{"attendees": attendees, "interacted": interacted})
}

// lunchMeatReserved is how many meat lunch boxes were ordered; meat boxes beyond it must be bought extra.
const lunchMeatReserved = 184

// lunchStats counts lunch boxes by choice for the admin: attendees holding a lunch ticket (and staff who were
// given a choice), against the meat boxes reserved.
func (h *handler) lunchStats(w http.ResponseWriter, r *http.Request) {
	type group struct {
		Lunch int `json:"lunch"`
		Meat  int `json:"meat"`
		Veg   int `json:"veg"`
		Unset int `json:"unset"`
	}
	var out struct {
		Reserved     int   `json:"reservedMeat"`
		Attendees    group `json:"attendees"`
		Staff        group `json:"staff"`
		Meat         int   `json:"meat"`
		Veg          int   `json:"veg"`
		Unset        int   `json:"unset"`
		MeatOver     int   `json:"meatOver"`
		MeatLeft     int   `json:"meatLeft"`
		Received     int   `json:"received"`
		ReceivedMeat int   `json:"receivedMeat"`
		ReceivedVeg  int   `json:"receivedVeg"`
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT cardinality(u.teams)>0 AS staff, COALESCE(u.diet,''),
			EXISTS(SELECT 1 FROM participation_logs p WHERE p.user_id=u.id AND p.target='lunch'),
			COALESCE(u.lunch_eligible, COALESCE(k.lunch_voucher, false) OR (position('含餐' in COALESCE(k.ticket_type, ''))>0 AND position('不含餐' in COALESCE(k.ticket_type, ''))=0))
		FROM users u LEFT JOIN kktix_tickets k ON k.user_id=u.id
		WHERE u.role='attendee' AND u.status='active'`)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var staff, got, lunch bool
		var diet string
		if rows.Scan(&staff, &diet, &got, &lunch) != nil {
			internal(w)
			return
		}
		// Staff only count when they were given a choice (their lunch is arranged separately).
		if !lunch && !(staff && diet != "") {
			continue
		}
		g := &out.Attendees
		if staff {
			g = &out.Staff
		}
		g.Lunch++
		switch diet {
		case "meat":
			g.Meat++
		case "veg":
			g.Veg++
		default:
			g.Unset++
		}
		if got {
			out.Received++
			if diet == "meat" {
				out.ReceivedMeat++
			} else if diet == "veg" {
				out.ReceivedVeg++
			}
		}
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	out.Reserved = lunchMeatReserved
	out.Meat = out.Attendees.Meat + out.Staff.Meat
	out.Veg = out.Attendees.Veg + out.Staff.Veg
	out.Unset = out.Attendees.Unset + out.Staff.Unset
	if out.Meat > lunchMeatReserved {
		out.MeatOver = out.Meat - lunchMeatReserved
	} else {
		out.MeatLeft = lunchMeatReserved - out.Meat
	}
	respond(w, http.StatusOK, out)
}
