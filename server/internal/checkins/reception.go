package checkins

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
)

// KKTIX ticket QR codes carry the export's "QR Code 序號": 32 characters from 1-9 and a-g.
var kktixQRPattern = regexp.MustCompile(`^[0-9a-g]{32}$`)

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

type kktixRow struct{ ID, QR, TicketType, Name, Email, Order string }

var groupTicketSize = regexp.MustCompile(`(?i)([23])\s*人`)

func groupSize(ticketType string) int {
	if strings.Contains(ticketType, "三人") {
		return 3
	}
	if strings.Contains(ticketType, "兩人") || strings.Contains(ticketType, "雙人") {
		return 2
	}
	if match := groupTicketSize.FindStringSubmatch(ticketType); len(match) == 2 {
		n, _ := strconv.Atoi(match[1])
		return n
	}
	return 1
}

// parseKKTIXExport reads the first sheet of a KKTIX attendee .xlsx export and keeps only the columns the
// game needs. Columns are found by header name, so their order does not matter.
func parseKKTIXExport(data []byte) ([]kktixRow, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	read := func(name string) ([]byte, error) {
		for _, f := range archive.File {
			if f.Name == name {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, 32<<20))
			}
		}
		return nil, nil
	}
	var shared []string
	if raw, err := read("xl/sharedStrings.xml"); err != nil {
		return nil, err
	} else if raw != nil {
		var sst struct {
			Items []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if err := xml.Unmarshal(raw, &sst); err != nil {
			return nil, err
		}
		for _, item := range sst.Items {
			text := item.T
			for _, run := range item.R {
				text += run.T
			}
			shared = append(shared, text)
		}
	}
	var sheetName string
	for _, f := range archive.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/sheet") && (sheetName == "" || f.Name < sheetName) {
			sheetName = f.Name
		}
	}
	raw, err := read(sheetName)
	if err != nil || raw == nil {
		return nil, errors.New("no worksheet")
	}
	var sheet struct {
		Rows []struct {
			Cells []struct {
				Ref    string `xml:"r,attr"`
				Type   string `xml:"t,attr"`
				Value  string `xml:"v"`
				Inline string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(raw, &sheet); err != nil {
		return nil, err
	}
	column := func(ref string) string { return strings.TrimRight(ref, "0123456789") }
	var header map[string]string
	var rows []kktixRow
	for _, row := range sheet.Rows {
		values := map[string]string{}
		for _, c := range row.Cells {
			v := c.Value
			switch c.Type {
			case "s":
				if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
					v = shared[i]
				}
			case "inlineStr":
				v = c.Inline
			}
			values[column(c.Ref)] = strings.TrimSpace(v)
		}
		if header == nil {
			header = map[string]string{}
			for col, name := range values {
				header[name] = col
			}
			if header["QR Code 序號"] == "" || header["Id"] == "" {
				return nil, errors.New("missing KKTIX columns")
			}
			continue
		}
		r := kktixRow{ID: values[header["Id"]], QR: values[header["QR Code 序號"]], TicketType: values[header["票種"]],
			Name: values[header["聯絡人 姓名"]], Email: values[header["聯絡人 Email"]], Order: strings.TrimSpace(values[header["訂單編號"]])}
		if r.ID != "" && r.QR != "" {
			rows = append(rows, r)
		}
	}
	return rows, nil
}

// importKKTIX creates or updates one attendee per ticket. Re-importing is safe: rows are keyed by KKTIX Id.
func (h *handler) importKKTIX(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		failure(w, http.StatusRequestEntityTooLarge, "file_too_large")
		return
	}
	rows, err := parseKKTIXExport(data)
	if err != nil {
		failure(w, http.StatusBadRequest, "invalid_kktix_file")
		return
	}
	// 餐卷 rows are lunch add-ons, not attendees.
	var vouchers []kktixRow
	people := rows[:0]
	for _, row := range rows {
		if strings.TrimSpace(row.TicketType) == "餐卷" {
			vouchers = append(vouchers, row)
		} else {
			people = append(people, row)
		}
	}
	rows = people
	if len(rows) == 0 { // a full overwrite with an empty file would deactivate everyone
		failure(w, http.StatusBadRequest, "invalid_kktix_file")
		return
	}
	ctx := r.Context()
	actor, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	created, updated := 0, 0
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if !kktixQRPattern.MatchString(row.QR) {
			failure(w, http.StatusBadRequest, "invalid_kktix_file")
			return
		}
		for member := 1; member <= groupSize(row.TicketType); member++ {
			id, qr := row.ID, row.QR
			if member > 1 {
				id += fmt.Sprintf("-member-%02d", member)
				qr = "group-member:" + id
			}
			userID := "kktix-" + id
			ids = append(ids, userID)
			name := row.Name
			if name == "" {
				name = "參加者"
			}
			// "!" is not a valid password hash, so these accounts can only sign in with their NFC card.
			res, err := tx.ExecContext(ctx, `INSERT INTO users(id,ticket_number,password_hash,display_name,avatar_id,role,status)
			VALUES($1,$2,'!',$3,'quantum-scout','attendee','active') ON CONFLICT (id) DO NOTHING`, userID, "KKTIX-"+id, name)
			if err != nil {
				internal(w)
				return
			}
			if n, _ := res.RowsAffected(); n == 1 {
				created++
			} else {
				updated++
				if _, err := tx.ExecContext(ctx, "UPDATE users SET display_name=$2, status='active' WHERE id=$1", userID, name); err != nil {
					internal(w)
					return
				}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO kktix_tickets(user_id,kktix_id,qr_serial,ticket_type,email,order_no) VALUES($1,$2,$3,$4,$5,$6)
			ON CONFLICT (user_id) DO UPDATE SET qr_serial=EXCLUDED.qr_serial, ticket_type=EXCLUDED.ticket_type, email=EXCLUDED.email, order_no=EXCLUDED.order_no, imported_at=clock_timestamp()`,
				userID, id, qr, row.TicketType, row.Email, row.Order); err != nil {
				failure(w, http.StatusConflict, "duplicate_kktix_qr")
				return
			}
		}
	}
	// The new export fully replaces the old one: KKTIX attendees missing from this file are deactivated (their
	// card stops working, history kept) and their ticket rows removed, so the roster never piles up.
	// Hand-added (manual-*) attendees are not part of KKTIX and are left alone.
	keep := strings.Join(ids, ",")
	if _, err := tx.ExecContext(ctx, `UPDATE kktix_tickets SET lunch_voucher=false WHERE user_id LIKE 'kktix-%'`); err != nil {
		internal(w)
		return
	}
	unmatched := 0
	for _, v := range vouchers {
		res, err := tx.ExecContext(ctx, `UPDATE kktix_tickets SET lunch_voucher=true WHERE user_id=(
				SELECT user_id FROM kktix_tickets WHERE NOT lunch_voucher AND user_id = ANY(string_to_array($3, ','))
					AND ((order_no<>'' AND order_no=$1) OR lower(email)=lower($2))
				ORDER BY (order_no=$1) DESC, length(kktix_id), kktix_id LIMIT 1)`, v.Order, strings.TrimSpace(v.Email), keep)
		if err != nil {
			internal(w)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			unmatched++
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE nfc_cards SET status='revoked' WHERE status='active' AND user_id LIKE 'kktix-%' AND NOT (user_id = ANY(string_to_array($1, ',')))`, keep); err != nil {
		internal(w)
		return
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM kktix_tickets WHERE user_id LIKE 'kktix-%' AND NOT (user_id = ANY(string_to_array($1, ',')))`, keep); err != nil {
		internal(w)
		return
	}
	res, err := tx.ExecContext(ctx, `UPDATE users SET status='revoked' WHERE status='active' AND id LIKE 'kktix-%' AND NOT (id = ANY(string_to_array($1, ',')))`, keep)
	if err != nil {
		internal(w)
		return
	}
	removed, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
		VALUES(gen_random_uuid()::text,$1,'kktix_import','users',NULL,to_jsonb($2::int))`, actor, len(rows)); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]int{"rows": len(rows), "created": created, "updated": updated, "removed": int(removed), "vouchers": len(vouchers), "unmatchedVouchers": unmatched})
}

// generateCards creates new unbound card serials and returns them for writing to cards.
func (h *handler) generateCards(w http.ResponseWriter, r *http.Request) {
	if !requireSuper(w, r) {
		return
	}
	var in struct {
		Count int `json:"count"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Count < 1 || in.Count > 2000 {
		failure(w, http.StatusBadRequest, "invalid_count")
		return
	}
	serials := make([]string, 0, in.Count)
	for len(serials) < in.Count {
		buf := make([]byte, 10)
		if _, err := rand.Read(buf); err != nil {
			internal(w)
			return
		}
		var s strings.Builder
		for _, b := range buf {
			s.WriteByte(crockford[int(b)%len(crockford)])
		}
		res, err := h.db.ExecContext(r.Context(), "INSERT INTO nfc_cards(serial,kind) VALUES($1,'qr') ON CONFLICT DO NOTHING", s.String())
		if err != nil {
			internal(w)
			return
		}
		if n, _ := res.RowsAffected(); n == 1 {
			serials = append(serials, s.String())
		}
	}
	respond(w, http.StatusOK, map[string]any{"serials": serials})
}

func (h *handler) listCards(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `SELECT CASE WHEN COALESCE(u.is_super,false) AND NOT $1 THEN '' ELSE c.serial END, c.status, COALESCE(u.display_name,''), COALESCE(u.ticket_number,''), c.bound_at
		FROM nfc_cards c LEFT JOIN users u ON u.id=c.user_id ORDER BY c.bound_at DESC NULLS LAST, c.created_at DESC, c.serial`, principalSuper(r))
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type card struct {
		Serial  string     `json:"serial"`
		Status  string     `json:"status"`
		Name    string     `json:"name"`
		Account string     `json:"account"`
		BoundAt *time.Time `json:"boundAt,omitempty"`
	}
	items := []card{}
	for rows.Next() {
		var c card
		var bound sql.NullTime
		if rows.Scan(&c.Serial, &c.Status, &c.Name, &c.Account, &bound) != nil {
			internal(w)
			return
		}
		if bound.Valid {
			c.BoundAt = &bound.Time
		}
		items = append(items, c)
	}
	respond(w, http.StatusOK, items)
}

// manageCard: action "revoke" disables a card; "assign" binds it to the attendee with the given account
// (their previous card is revoked); "release" clears the owner so the card can be bound again at reception.
func (h *handler) manageCard(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFromRequest(r)
	if principal.Role != "admin" && !principal.Super {
		failure(w, http.StatusForbidden, "forbidden")
		return
	}
	var in struct {
		Action  string `json:"action"`
		Account string `json:"account"`
	}
	if !decode(w, r, &in) {
		return
	}
	serial := r.PathValue("serial")
	ctx := r.Context()
	actor, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	var exists, protected bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM nfc_cards WHERE serial=$1), EXISTS(SELECT 1 FROM nfc_cards c JOIN users u ON u.id=c.user_id WHERE c.serial=$1 AND u.is_super)", serial).Scan(&exists, &protected); err != nil {
		internal(w)
		return
	}
	if !exists {
		failure(w, http.StatusNotFound, "card_unknown")
		return
	}
	if protected && !principalSuper(r) {
		failure(w, http.StatusForbidden, "super_admin_protected")
		return
	}
	switch in.Action {
	case "revoke":
		_, err = tx.ExecContext(ctx, "UPDATE nfc_cards SET status='revoked' WHERE serial=$1", serial)
	case "release":
		_, err = tx.ExecContext(ctx, "UPDATE nfc_cards SET user_id=NULL, bound_at=NULL, bound_by=NULL, status='active' WHERE serial=$1", serial)
	case "assign":
		var user string
		err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE ticket_number=$1 AND role='attendee' AND status='active'", strings.TrimSpace(strings.ToUpper(in.Account))).Scan(&user)
		if errors.Is(err, sql.ErrNoRows) {
			failure(w, http.StatusNotFound, "ticket_unavailable")
			return
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE nfc_cards SET status='revoked' WHERE user_id=$1 AND status='active' AND serial<>$2", user, serial)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE nfc_cards SET user_id=$2, bound_at=clock_timestamp(), bound_by=$3, status='active' WHERE serial=$1", serial, user, actor)
		}
	default:
		failure(w, http.StatusBadRequest, "invalid_action")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
		VALUES(gen_random_uuid()::text,$1,'card_'||$2,$3,NULL,NULL)`, actor, in.Action, serial); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, map[string]string{"serial": serial, "action": in.Action})
}

// newPosterTag issues one tag serial for a poster, for writing on an Android phone.
func (h *handler) newPosterTag(w http.ResponseWriter, r *http.Request) {
	poster := r.PathValue("poster")
	if !posterIDPattern.MatchString(poster) {
		failure(w, http.StatusBadRequest, "invalid_poster")
		return
	}
	for range 5 {
		buf := make([]byte, 10)
		if _, err := rand.Read(buf); err != nil {
			internal(w)
			return
		}
		var s strings.Builder
		for _, b := range buf {
			s.WriteByte(crockford[int(b)%len(crockford)])
		}
		res, err := h.db.ExecContext(r.Context(), "INSERT INTO poster_tags(serial,poster_id) VALUES($1,$2) ON CONFLICT DO NOTHING", s.String(), poster)
		if err != nil {
			internal(w)
			return
		}
		if n, _ := res.RowsAffected(); n == 1 {
			respond(w, http.StatusCreated, map[string]string{"serial": s.String(), "posterId": poster})
			return
		}
	}
	internal(w)
}

var posterIDPattern = regexp.MustCompile(`^(0[1-9]|1[0-5])$`)

type receptionView struct {
	UserID     string     `json:"userId"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	TicketType string     `json:"ticketType"`
	Card       string     `json:"card,omitempty"`
	BoundAt    *time.Time `json:"boundAt,omitempty"`
	// Group lists every ticket of the same KKTIX order (ordered by KKTIX id), so reception binds one card per
	// ticket in turn: 「請感應卡片 1/3」.
	Group       []groupTicket `json:"group"`
	Replacement string        `json:"replacement,omitempty"`
	Lunch       bool          `json:"lunch"`
	Diet        string        `json:"diet,omitempty"`
}

type groupTicket struct {
	Nickname    string `json:"nickname"`
	Replacement string `json:"replacement,omitempty"`
	UserID      string `json:"userId"`
	TicketType  string `json:"ticketType"`
	Card        string `json:"card,omitempty"`
	Lunch       bool   `json:"lunch"`
	Diet        string `json:"diet,omitempty"`
}

func (h *handler) receptionByUser(r *http.Request, user string) (receptionView, error) {
	v := receptionView{UserID: user}
	var card sql.NullString
	var bound sql.NullTime
	err := h.db.QueryRowContext(r.Context(), `SELECT u.display_name, COALESCE(k.email,''), COALESCE(k.ticket_type,'帳號 '||u.ticket_number), c.serial, c.bound_at, COALESCE(u.lunch_eligible, COALESCE(k.lunch_voucher, false) OR (position('含餐' in COALESCE(k.ticket_type, ''))>0 AND position('不含餐' in COALESCE(k.ticket_type, ''))=0)), COALESCE(u.diet,'')
		FROM users u LEFT JOIN kktix_tickets k ON k.user_id=u.id
		LEFT JOIN nfc_cards c ON c.user_id=u.id AND c.status='active'
		WHERE u.id=$1 AND u.role='attendee' AND u.status='active' AND cardinality(u.teams)=0`, user).Scan(&v.Name, &v.Email, &v.TicketType, &card, &bound, &v.Lunch, &v.Diet)
	v.Card = card.String
	if bound.Valid {
		v.BoundAt = &bound.Time
	}
	if err != nil {
		return v, err
	}
	v.Group = []groupTicket{}
	rows, err := h.db.QueryContext(r.Context(), `SELECT k.user_id, k.ticket_type, COALESCE(c.serial,''), COALESCE(u.nickname,''), COALESCE(u.lunch_eligible, COALESCE(k.lunch_voucher, false) OR (position('含餐' in COALESCE(k.ticket_type, ''))>0 AND position('不含餐' in COALESCE(k.ticket_type, ''))=0)), COALESCE(u.diet,'')
		FROM kktix_tickets k JOIN users u ON u.id=k.user_id AND u.status='active' AND u.role='attendee' AND cardinality(u.teams)=0
		LEFT JOIN nfc_cards c ON c.user_id=k.user_id AND c.status='active'
		WHERE k.order_no<>'' AND k.order_no=(SELECT order_no FROM kktix_tickets WHERE user_id=$1)
		ORDER BY length(k.kktix_id), k.kktix_id`, user)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var g groupTicket
		if err := rows.Scan(&g.UserID, &g.TicketType, &g.Card, &g.Nickname, &g.Lunch, &g.Diet); err != nil {
			return v, err
		}
		v.Group = append(v.Group, g)
	}
	return v, rows.Err()
}

// receptionLookup resolves a scanned KKTIX ticket QR to the attendee and their current card.
func (h *handler) receptionLookup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Scan    string `json:"scan"`
		Replace bool   `json:"replace"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	scan := strings.TrimSpace(in.Scan)
	principal, _ := auth.PrincipalFromRequest(r)
	if in.Replace && !principal.CanReplaceCard() {
		failure(w, http.StatusForbidden, "forbidden")
		return
	}
	var user string
	var err error
	personal := in.Replace && strings.HasPrefix(scan, identityPrefix)
	switch {
	case personal:
		var ok bool
		user, ok = h.verify("id", strings.TrimPrefix(scan, identityPrefix), time.Now())
		if !ok {
			failure(w, http.StatusGone, "code_expired")
			return
		}
	case in.Replace:
		if !kktixQRPattern.MatchString(scan) {
			failure(w, http.StatusBadRequest, "ticket_unavailable")
			return
		}
		err = h.db.QueryRowContext(r.Context(), `SELECT user_id FROM kktix_tickets WHERE qr_serial=$1`, scan).Scan(&user)
	default:
		err = h.db.QueryRowContext(r.Context(), `SELECT user_id FROM kktix_tickets WHERE qr_serial=$1
            UNION ALL SELECT id FROM users WHERE ticket_number=$1 AND role='attendee' AND status='active' LIMIT 1`, scan).Scan(&user)
	}
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "ticket_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	v, err := h.receptionByUser(r, user)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "ticket_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if in.Replace {
		kind := "replacement:" + principal.ID
		now := time.Now().Unix()
		v.Replacement = h.sign(kind, user, now)
		if personal {
			v.Group = nil
		}
		for i := range v.Group {
			v.Group[i].Replacement = h.sign(kind, v.Group[i].UserID, now)
		}
	}
	respond(w, http.StatusOK, v)
}

var cardURL = regexp.MustCompile(`(?:^|/[bp]/|[?&][ct]=)([0-9A-HJKMNP-TV-Z]{10})/?$`)

// receptionBind binds a scanned card to the attendee; their previous card (if any) is revoked.
func (h *handler) receptionBind(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID      string `json:"userId"`
		Card        string `json:"card"`
		Replacement string `json:"replacement"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	match := cardURL.FindStringSubmatch(strings.TrimSpace(in.Card))
	if match == nil {
		failure(w, http.StatusBadRequest, "invalid_card")
		return
	}
	serial := match[1]
	ctx := r.Context()
	actor, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	principal, _ := auth.PrincipalFromRequest(r)
	if in.Replacement != "" && !h.validReplacement(principal, in.UserID, in.Replacement) {
		failure(w, http.StatusForbidden, "replacement_proof_required")
		return
	}
	var user string
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND role='attendee' AND status='active'
        AND cardinality(teams)=0 FOR UPDATE`, in.UserID).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "ticket_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	var owner sql.NullString
	var status string
	err = tx.QueryRowContext(ctx, "SELECT user_id, status FROM nfc_cards WHERE serial=$1 FOR UPDATE", serial).Scan(&owner, &status)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "card_unknown")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if status != "active" {
		failure(w, http.StatusConflict, "card_revoked")
		return
	}
	if owner.Valid && owner.String != in.UserID {
		failure(w, http.StatusConflict, "card_taken")
		return
	}
	if !owner.Valid {
		var hasCard bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM nfc_cards WHERE user_id=$1 AND status='active')`, in.UserID).Scan(&hasCard); err != nil {
			internal(w)
			return
		}
		if hasCard && in.Replacement == "" {
			failure(w, http.StatusForbidden, "replacement_proof_required")
			return
		}
		if _, err := tx.ExecContext(ctx, "UPDATE nfc_cards SET status='revoked' WHERE user_id=$1 AND status='active'", in.UserID); err != nil {
			internal(w)
			return
		}
		if _, err := tx.ExecContext(ctx, "UPDATE nfc_cards SET user_id=$2, bound_at=clock_timestamp(), bound_by=$3 WHERE serial=$1", serial, in.UserID, actor); err != nil {
			internal(w)
			return
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
			VALUES(gen_random_uuid()::text,$1,'card_bound',$2,NULL,to_jsonb($3::text))`, actor, in.UserID, serial); err != nil {
			internal(w)
			return
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	v, err := h.receptionByUser(r, in.UserID)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, v)
}

func (h *handler) validReplacement(principal auth.Principal, user, proof string) bool {
	target, ok := h.verify("replacement:"+principal.ID, proof, time.Now())
	return principal.CanReplaceCard() && ok && target == user
}

func (h *handler) newReplacementCard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID      string `json:"userId"`
		Replacement string `json:"replacement"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	principal, _ := auth.PrincipalFromRequest(r)
	if !h.validReplacement(principal, in.UserID, in.Replacement) {
		failure(w, http.StatusForbidden, "replacement_proof_required")
		return
	}
	serial, err := h.newSerial(r)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"serial": serial})
}

// newCard issues one fresh serial on site, for writing to a blank card (開卡／臨時加卡).
func (h *handler) newCard(w http.ResponseWriter, r *http.Request) {
	if !requireSuper(w, r) { // only the super admin writes cards
		return
	}
	serial, err := h.newSerial(r)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]string{"serial": serial})
}

// receptionDiet records an attendee's lunch box choice (meat / vegetarian) while checking them in.
func (h *handler) receptionDiet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID string `json:"userId"`
		Diet   string `json:"diet"` // meat | veg | "" clears it
	}
	if !decodeLimit(w, r, &in, 1024) {
		return
	}
	if in.Diet != "meat" && in.Diet != "veg" && in.Diet != "" {
		failure(w, http.StatusBadRequest, "invalid_diet")
		return
	}
	res, err := h.db.ExecContext(r.Context(), `UPDATE users SET diet=NULLIF($2,'') WHERE id=$1 AND role='attendee' AND status='active'`, in.UserID, in.Diet)
	if err != nil {
		internal(w)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		failure(w, http.StatusNotFound, "ticket_unavailable")
		return
	}
	respond(w, http.StatusOK, map[string]string{"userId": in.UserID, "diet": in.Diet})
}
