package checkins

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/scoring"
)

// participationRule describes one staff-recorded action. ladder[n] is the score for the (n+1)th registration;
// the last entry repeats until max (0 = unlimited). once means the action can be recorded a single time.
type participationRule struct {
	rule   string
	ladder []int
	max    int
}

var gameRules = map[string]map[string]participationRule{
	"game-tic-tac-toe": {
		"first": {rule: "game_tic_tac_toe", ladder: []int{15}, max: 1},
		"win":   {rule: "game_tic_tac_toe", ladder: []int{15, 5, 3}, max: 5},
	},
	// game-logic-gates is scored by the qgate service (/api/qgate/*), not by staff registration (2026-12-10).
	"game-playground": {
		"play": {rule: "game_playground", ladder: []int{20, 10, 5}, max: 5},
	},
}

// workshopTarget: on-site check-in for the NVIDIA workshop. It only records attendance (no QXP) and is limited
// to people holding a confirmed seat, so the no-show list can be built from who did not check in.
const workshopTarget = "nvidia-workshop"

// labTargetPrefix: on-site check-in for one lab-tour session ("lab:<signup event id>"). Same rules as the workshop:
// attendance only (no QXP), and only for people holding a confirmed seat in that session.
const labTargetPrefix = "lab:"

// attendanceEvent returns the signup event a check-in-only target refers to.
func attendanceEvent(target string) (string, bool) {
	if target == workshopTarget {
		return workshopTarget, true
	}
	if id, ok := strings.CutPrefix(target, labTargetPrefix); ok && id != "" {
		return id, true
	}
	return "", false
}

var questionRule = participationRule{rule: "lecture_question", ladder: []int{15, 10}}

func (p participationRule) points(count int) int {
	if count < len(p.ladder) {
		return p.ladder[count]
	}
	return p.ladder[len(p.ladder)-1]
}

// lunchAddonTarget: the super admin scans an attendee to record a lunch-voucher add-on purchase. It is a separate
// log target from "lunch" (receiving the meal), so buying a voucher never counts as having collected the meal.
const lunchAddonTarget = "lunch-addon"

// targetAllowed: a limited host (an account with participation_targets) may use only those targets.
func targetAllowed(r *http.Request, target string) bool {
	principal, _ := auth.PrincipalFromRequest(r)
	if len(principal.Targets) == 0 {
		return true
	}
	for _, t := range principal.Targets {
		if t == target {
			return true
		}
	}
	return false
}

// ruleFor resolves a target/action pair: games by id, "lunch", or a station id with action "question".
func (h *handler) ruleFor(r *http.Request, target, action string) (participationRule, bool, error) {
	if target == "lunch" {
		return participationRule{ladder: []int{0}, max: 1}, action == "receive", nil
	}
	if target == lunchAddonTarget {
		return participationRule{ladder: []int{0}, max: 1}, action == "purchase", nil
	}
	if _, ok := attendanceEvent(target); ok {
		return participationRule{ladder: []int{0}, max: 1}, action == "checkin", nil
	}
	if actions, ok := gameRules[target]; ok {
		rule, ok := actions[action]
		return rule, ok, nil
	}
	if action != "question" {
		return participationRule{}, false, nil
	}
	var exists bool
	err := h.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM stations WHERE id=$1)", target).Scan(&exists)
	return questionRule, exists, err
}

var badgeURL = regexp.MustCompile(`(?:/b/|[?&]c=)([0-9A-HJKMNP-TV-Z]{10})/?$`)

// participantFromScan accepts a rotating identity QR text or an NFC card URL (/b/<token>).
func (h *handler) participantFromScan(r *http.Request, scanned string) (string, bool, error) {
	scanned = strings.TrimSpace(scanned)
	if strings.HasPrefix(scanned, identityPrefix) {
		user, ok := h.verify("id", strings.TrimPrefix(scanned, identityPrefix), time.Now())
		return user, ok, nil
	}
	var user string
	if kktixQRPattern.MatchString(scanned) {
		err := h.db.QueryRowContext(r.Context(), "SELECT user_id FROM kktix_tickets WHERE qr_serial=$1", scanned).Scan(&user)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return user, err == nil, err
	}
	match := badgeURL.FindStringSubmatch(scanned)
	if match == nil {
		return "", false, nil
	}
	err := h.db.QueryRowContext(r.Context(), `SELECT user_id FROM nfc_cards WHERE serial=$1 AND status='active' AND user_id IS NOT NULL`, match[1]).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return user, err == nil, err
}

type participantSummary struct {
	UserID      string         `json:"userId"`
	DisplayName string         `json:"displayName"`
	Ticket      string         `json:"ticketNumber"`
	Counts      map[string]int `json:"counts"`
	LunchAt     *time.Time     `json:"lunchReceivedAt,omitempty"`
	LunchTicket bool           `json:"lunchTicket"`
	Diet        string         `json:"diet,omitempty"`
	Signup      string         `json:"signup,omitempty"` // seat status for the workshop target: confirmed | waitlist | no_show
}

func (h *handler) summary(r *http.Request, user, target string) (participantSummary, error) {
	s := participantSummary{UserID: user, Counts: map[string]int{}}
	var lunch sql.NullTime
	err := h.db.QueryRowContext(r.Context(), `SELECT COALESCE(u.display_name,''), u.ticket_number,
			(SELECT min(created_at) FROM participation_logs WHERE user_id=u.id AND target='lunch'), COALESCE(u.lunch_eligible, COALESCE(k.lunch_voucher, false) OR (position('含餐' in COALESCE(k.ticket_type, ''))>0 AND position('不含餐' in k.ticket_type)=0)), COALESCE(u.diet,'')
		FROM users u LEFT JOIN kktix_tickets k ON k.user_id=u.id WHERE u.id=$1 AND u.status='active'`, user).Scan(&s.DisplayName, &s.Ticket, &lunch, &s.LunchTicket, &s.Diet)
	if err != nil {
		return s, err
	}
	if lunch.Valid {
		s.LunchAt = &lunch.Time
	}
	if eventID, ok := attendanceEvent(target); ok {
		_ = h.db.QueryRowContext(r.Context(), `SELECT status FROM signups WHERE event_id=$1 AND user_id=$2`, eventID, user).Scan(&s.Signup)
	}
	if station, ok := strings.CutPrefix(target, manualCheckinPrefix); ok {
		// 補簽到 target: done when the person has a check-in for that session, however it was made.
		var done bool
		if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM station_checkins WHERE user_id=$1 AND station_id=$2)`, user, station).Scan(&done); err != nil {
			return s, err
		}
		if done {
			s.Counts["checkin"] = 1
		}
		return s, nil
	}
	rows, err := h.db.QueryContext(r.Context(), "SELECT action, count(*) FROM participation_logs WHERE user_id=$1 AND target=$2 GROUP BY action", user, target)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var action string
		var n int
		if err := rows.Scan(&action, &n); err != nil {
			return s, err
		}
		s.Counts[action] = n
	}
	return s, rows.Err()
}

// lookupParticipant resolves a scan for the chosen target and returns the attendee with their counts there.
func (h *handler) lookupParticipant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Scan   string `json:"scan"`
		Target string `json:"target"`
	}
	if !decodeLimit(w, r, &in, 2048) {
		return
	}
	if !targetAllowed(r, in.Target) {
		failure(w, http.StatusForbidden, "target_not_allowed")
		return
	}
	user, ok, err := h.participantFromScan(r, in.Scan)
	if err != nil {
		internal(w)
		return
	}
	if !ok {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	s, err := h.summary(r, user, in.Target)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, s)
}

// recordParticipation stores one registration and posts its QXP (lunch has none).
func (h *handler) recordParticipation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID string `json:"userId"`
		Target string `json:"target"`
		Action string `json:"action"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !targetAllowed(r, in.Target) {
		failure(w, http.StatusForbidden, "target_not_allowed")
		return
	}
	if station, ok := strings.CutPrefix(in.Target, manualCheckinPrefix); ok {
		h.manualStationCheckin(w, r, in.UserID, station, in.Action)
		return
	}
	rule, ok, err := h.ruleFor(r, in.Target, in.Action)
	if err != nil {
		internal(w)
		return
	}
	if !ok {
		failure(w, http.StatusBadRequest, "invalid_action")
		return
	}
	ctx := r.Context()
	actor, _ := auth.SessionIdentity(r)
	if principal, _ := auth.PrincipalFromRequest(r); in.Target == lunchAddonTarget && !principal.Super {
		failure(w, http.StatusForbidden, "super_only")
		return
	}
	if actor == in.UserID { // crew members play too, but may not register points for themselves
		failure(w, http.StatusForbidden, "self_not_allowed")
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared($1)", scoring.SettlementLockKey); err != nil {
		internal(w)
		return
	}
	var eligible, lunchTicket bool
	err = tx.QueryRowContext(ctx, `SELECT u.status='active', COALESCE(u.lunch_eligible, COALESCE(k.lunch_voucher, false) OR (position('含餐' in COALESCE(k.ticket_type, ''))>0 AND position('不含餐' in k.ticket_type)=0)) FROM users u LEFT JOIN kktix_tickets k ON k.user_id=u.id WHERE u.id=$1 FOR UPDATE OF u`, in.UserID).Scan(&eligible, &lunchTicket)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !eligible) {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if in.Target == "lunch" && !lunchTicket {
		failure(w, http.StatusConflict, "no_lunch_ticket")
		return
	}
	if in.Target == lunchAddonTarget && lunchTicket {
		failure(w, http.StatusConflict, "already_has_lunch")
		return
	}
	if eventID, ok := attendanceEvent(in.Target); ok {
		var status string
		err := tx.QueryRowContext(ctx, `SELECT status FROM signups WHERE event_id=$1 AND user_id=$2`, eventID, in.UserID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			failure(w, http.StatusConflict, "not_signed_up")
			return
		}
		if err != nil {
			internal(w)
			return
		}
		if status != "confirmed" {
			failure(w, http.StatusConflict, "not_confirmed")
			return
		}
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM participation_logs WHERE user_id=$1 AND target=$2 AND action=$3", in.UserID, in.Target, in.Action).Scan(&count); err != nil {
		internal(w)
		return
	}
	if rule.max > 0 && count >= rule.max {
		code := "limit_reached"
		if in.Target == "lunch" {
			code = "lunch_already_received"
		}
		failure(w, http.StatusConflict, code)
		return
	}
	var now, cutoff time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp(), (value #>> '{}')::timestamptz FROM config WHERE key='scoring.cutoff_at' FOR SHARE`).Scan(&now, &cutoff); err != nil {
		internal(w)
		return
	}
	points := rule.points(count)
	if rule.rule == "" || !now.Before(cutoff) {
		points = 0
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO participation_logs(id,user_id,target,action,points,actor_id,created_at)
		VALUES(gen_random_uuid()::text,$1,$2,$3,$4,$5,$6) RETURNING id`, in.UserID, in.Target, in.Action, points, actor, now).Scan(&id); err != nil {
		internal(w)
		return
	}
	if in.Target == lunchAddonTarget {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET lunch_eligible=true WHERE id=$1`, in.UserID); err != nil {
			internal(w)
			return
		}
	}
	if points > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,actor_id,created_at,occurred_at)
			VALUES(gen_random_uuid()::text,$1,$2,$3,$4,'participation',$5,'participation:'||$5,$6,$7,$7)`,
			in.UserID, rule.rule, points, in.Target, id, actor, now); err != nil {
			internal(w)
			return
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	s, err := h.summary(r, in.UserID, in.Target)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]any{"points": points, "participant": s})
}

// manualCheckinPrefix marks a 登錄參與 target that checks a person in to an agenda session on their behalf
// (補簽到, e.g. when they could not reach the screen's QR code in time).
const manualCheckinPrefix = "checkin:"

func (h *handler) manualStationCheckin(w http.ResponseWriter, r *http.Request, userID, station, action string) {
	if action != "checkin" {
		failure(w, http.StatusBadRequest, "invalid_action")
		return
	}
	ctx := r.Context()
	actor, _ := auth.SessionIdentity(r)
	if actor == userID {
		failure(w, http.StatusForbidden, "self_not_allowed")
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared($1)", scoring.SettlementLockKey); err != nil {
		internal(w)
		return
	}
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT status='active' FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&active); errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		failure(w, http.StatusNotFound, "participant_unavailable")
		return
	} else if err != nil {
		internal(w)
		return
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM stations WHERE id=$1)`, station).Scan(&exists); err != nil || !exists {
		if err != nil {
			internal(w)
		} else {
			failure(w, http.StatusNotFound, "station_unavailable")
		}
		return
	}
	var already bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM station_checkins WHERE user_id=$1 AND station_id=$2)`, userID, station).Scan(&already); err != nil {
		internal(w)
		return
	}
	if already {
		failure(w, http.StatusConflict, "limit_reached")
		return
	}
	var now, cutoff time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp(), (value #>> '{}')::timestamptz FROM config WHERE key='scoring.cutoff_at' FOR SHARE`).Scan(&now, &cutoff); err != nil {
		internal(w)
		return
	}
	points := 0
	if now.Before(cutoff) {
		points = 5
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO station_checkins(user_id, station_id, created_at) VALUES($1,$2,$3)`, userID, station, now); err != nil {
		internal(w)
		return
	}
	if points > 0 {
		// Same rule and dedupe key as a normal check-in, so the two can never both score.
		if _, err := tx.ExecContext(ctx, `INSERT INTO score_events(id,user_id,rule_id,points,slot_id,ref_type,ref_id,dedupe_key,actor_id,created_at,occurred_at)
			VALUES(gen_random_uuid()::text,$1,'station_checkin',$3,$2,'station_checkin',$2,'station_checkin:' || jsonb_build_array($1::text,$2::text)::text,$4,$5,$5)`, userID, station, points, actor, now); err != nil {
			internal(w)
			return
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO participation_logs(id,user_id,target,action,points,actor_id,created_at) VALUES(gen_random_uuid()::text,$1,$2,'checkin',0,$3,$4)`,
		userID, manualCheckinPrefix+station, actor, now); err != nil {
		internal(w)
		return
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	s, err := h.summary(r, userID, manualCheckinPrefix+station)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusCreated, map[string]any{"points": points, "participant": s})
}
