package checkins

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"qracon-orienteering/server/internal/auth"
)

type handler struct {
	db             *sql.DB
	key            []byte
	authentication *auth.Service
}

type station struct {
	ID           string    `json:"stationId"`
	Name         string    `json:"name"`
	Place        string    `json:"place"`
	Starts       time.Time `json:"startsAt"`
	Ends         time.Time `json:"endsAt"`
	DisplayState string    `json:"displayState"`
}

type footprint struct {
	ID      string    `json:"stationId"`
	Created time.Time `json:"createdAt"`
}

const stationFields = "id, name, place, starts_at, ends_at, display_state"

func Register(mux *http.ServeMux, db *sql.DB, key []byte, authentication *auth.Service) {
	if authentication == nil || db == nil || len(key) < 32 {
		return
	}
	h := &handler{db: db, key: key, authentication: authentication}
	go h.reminderLoop()
	go h.announcementPushLoop()
	go h.pendingNotificationPushLoop()
	register := func(pattern string, roles []string, fn http.HandlerFunc) {
		var endpoint http.Handler = fn
		if len(roles) > 0 {
			endpoint = authentication.RequireRoles(roles, endpoint)
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			endpoint.ServeHTTP(w, r)
		})
	}
	staff := []string{"worker", "admin"}
	// Staff accounts take part exactly like attendees (2026-12-13); only the lottery excludes them.
	attendee := []string{"attendee", "worker", "admin"}
	// One wildcard pattern serves every station sub-resource because
	// /api/stations/by-code/{code} would otherwise conflict in ServeMux.
	register("GET /api/stations/{id}/{action}", []string{"attendee", "worker", "admin"}, func(w http.ResponseWriter, r *http.Request) {
		principal, _ := auth.PrincipalFromRequest(r)
		switch action := r.PathValue("action"); {
		case action == "display" && (principal.Role == "worker" || principal.Role == "admin" || principal.Crew):
			h.display(w, r)
		case action == "reflection" && isParticipantRole(principal.Role):
			h.getReflection(w, r)
		case action == "quiz" && isParticipantRole(principal.Role):
			h.getQuiz(w, r)
		default:
			failure(w, http.StatusNotFound, "station_unavailable")
		}
	})
	register("PUT /api/stations/{id}/reflection", attendee, h.putReflection)
	register("POST /api/stations/{id}/quiz", attendee, h.submitQuiz)
	register("POST /api/stations/{id}/quiz/explanations/{position}", attendee, h.viewExplanation)
	register("GET /api/admin/stations/{id}/quiz", []string{"agenda"}, h.getQuizAdmin)
	register("PUT /api/admin/stations/{id}/quiz", []string{"agenda"}, h.putQuiz)
	mux.Handle("GET /api/notes/{id}", authentication.OptionalAuthentication(http.HandlerFunc(h.getNotes), "checkin_unavailable"))
	register("POST /api/notes/{id}", attendee, h.postNote)
	register("GET /api/admin/notes/public", []string{"agenda"}, h.getNotesPublic)
	register("PUT /api/admin/notes/public", []string{"agenda"}, h.setNotesPublic)
	register("GET /api/me/identity-code", []string{"attendee", "worker", "admin"}, h.identityCode)
	register("GET /api/me/quiz-attempts", attendee, h.quizAttempts)
	register("GET /api/me/activity", attendee, h.myActivity)
	register("GET /api/me/catalog", attendee, h.myCatalog)
	register("POST /api/admin/kktix/import", []string{"admin"}, h.importKKTIX)
	register("POST /api/admin/cards", []string{"admin"}, h.generateCards)
	register("GET /api/admin/cards", []string{"admin"}, h.listCards)
	register("POST /api/admin/cards/{serial}", []string{"admin"}, h.manageCard)
	register("POST /api/admin/poster-tags/{poster}", []string{"admin"}, h.newPosterTag)
	register("GET /api/admin/participants", []string{"admin"}, h.listParticipants)
	register("GET /api/admin/overview", []string{"admin"}, h.overview)
	register("GET /api/admin/lottery/entrants", []string{"agenda"}, h.listEntrants)
	register("GET /api/admin/lottery/prizes", []string{"agenda"}, h.listPrizes)
	register("POST /api/admin/lottery/prizes", []string{"agenda"}, h.savePrize)
	register("DELETE /api/admin/lottery/prizes/{id}", []string{"agenda"}, h.deletePrize)
	register("PUT /api/admin/lottery/prizes/{id}/image", []string{"agenda"}, h.uploadPrizeImage)
	register("POST /api/admin/lottery/prizes/{id}/draw", []string{"agenda"}, h.drawPrize)
	register("POST /api/admin/lottery/reset", []string{"agenda"}, h.resetDraws)
	register("POST /api/admin/lottery/draws/{id}/forfeit", []string{"agenda"}, h.forfeitDraw)
	register("GET /api/lottery/prizes/{id}/image", nil, h.prizeImage)
	register("GET /api/admin/lottery/draws/{id}", []string{"agenda"}, h.drawCard)
	register("POST /api/admin/participant-edit/{id}", []string{"admin"}, h.editParticipant)
	register("POST /api/admin/attendees", []string{"admin"}, h.addAttendee)
	register("GET /api/admin/attendees/{id}/qr", []string{"admin"}, h.attendeeQR)
	register("POST /api/admin/crew-cards", []string{"admin"}, h.newCrewCard)
	register("GET /api/admin/teams", []string{"admin"}, h.teamStandings)
	register("GET /api/admin/accounts", []string{"admin"}, h.listAccounts)
	register("POST /api/admin/accounts/{id}", []string{"admin"}, h.updateAccount)
	register("GET /api/admin/staff-actions", []string{"admin"}, h.staffActions)
	register("GET /api/admin/activity", []string{"admin"}, h.listActivity)
	register("POST /api/admin/activity/delete", []string{"admin"}, h.deleteActivity)
	register("POST /api/worker/lottery/claim", staff, h.claimPrize)
	register("GET /api/me/lottery", attendee, h.myWins)
	register("GET /api/post-event/status", nil, h.postEventStatus)
	register("GET /api/fragments/check", nil, h.fragmentCheck)
	register("GET /api/me/recap", attendee, h.myRecap)
	register("GET /api/signup/events", nil, h.publicSignupEvents)
	register("POST /api/signup/verify", nil, h.siteVerify)
	register("POST /api/signup/workshop", nil, h.siteSignup)
	register("GET /api/me/signups", []string{"attendee", "worker", "admin"}, h.mySignups)
	// Attendees book for themselves; the super admin may too (other admins only view).
	register("POST /api/me/signups", []string{"attendee", "admin"}, h.mySignups)
	register("GET /api/admin/signups", []string{"admin"}, h.adminSignups)
	register("POST /api/admin/signups", []string{"admin"}, h.adminSignupChange)
	register("POST /api/admin/signup-events/{id}", []string{"admin"}, h.adminSignupEvent)
	register("POST /api/admin/signups/no-show", []string{"admin"}, h.adminNoShow)
	register("POST /api/admin/notify", []string{"admin"}, h.adminNotify)
	register("GET /api/push/key", nil, h.pushKey)
	register("POST /api/me/push", []string{"attendee", "worker", "admin"}, h.pushSubscribe)
	register("GET /api/me/notifications", []string{"attendee", "worker", "admin"}, h.myNotifications)
	register("POST /api/me/notifications", []string{"attendee", "worker", "admin"}, h.myNotifications)
	register("GET /api/games/{game}", attendee, h.onlineGameStatus)
	register("POST /api/games/{game}/report", attendee, h.onlineGameReport)
	register("GET /api/me/nickname", attendee, h.myNickname)
	register("POST /api/me/nickname", attendee, h.myNickname)
	// Staff and admins collect posters too (testing the guide and scoring on the real flow).
	posterRoles := []string{"attendee", "worker", "admin"}
	register("POST /api/posters/scan", posterRoles, h.scanPoster)
	register("GET /api/me/posters", posterRoles, h.myPosters)
	register("GET /api/admin/poster-tags", []string{"admin"}, h.posterTags)
	register("POST /api/admin/poster-tags", []string{"admin"}, h.posterTags)
	register("POST /api/worker/reception/lookup", staff, h.receptionLookup)
	register("POST /api/worker/reception/bind", staff, h.receptionBind)
	register("POST /api/worker/reception/diet", staff, h.receptionDiet)
	register("POST /api/worker/walkin", staff, h.walkIn)
	register("POST /api/worker/walkin/find", staff, h.walkInFind)
	register("GET /api/admin/lunch-stats", []string{"admin"}, h.lunchStats)
	register("POST /api/worker/reception/replacement-card", []string{"replacement"}, h.newReplacementCard)
	register("POST /api/worker/cards/new", staff, h.newCard)
	register("POST /api/worker/cards/written", staff, h.cardWritten)
	register("POST /api/worker/cards/verify", staff, h.cardVerify)
	register("GET /api/admin/card-stats", []string{"admin"}, h.cardStats)
	limitedStaff := []string{"worker", "admin", "limited"}
	register("POST /api/worker/participation/lookup", limitedStaff, h.lookupParticipant)
	register("POST /api/worker/participation", limitedStaff, h.recordParticipation)
	register("GET /api/worker/identity/{code}", staff, h.identityLookup)
	register("GET /api/me/reflections/export", attendee, h.exportReflections)
	register("GET /api/me/reflections/export.pdf", attendee, h.exportReflectionsPDF)
	register("GET /api/me/participation/export.pdf", attendee, h.exportParticipationPDF)
	register("GET /api/worker/stations", staff, h.list)
	register("POST /api/worker/stations/{id}/display-state", []string{"agenda"}, h.setState)
	register("GET /api/stations/by-code/{code}", []string{"attendee", "worker", "admin"}, h.lookup)
	register("POST /api/checkins/receipt", nil, h.receipt)
	register("POST /api/checkins", attendee, h.checkin)
	register("GET /api/me/checkins", attendee, h.footprints)
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func failure(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"error": code})
}

func internal(w http.ResponseWriter) {
	failure(w, http.StatusServiceUnavailable, "checkin_unavailable")
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	return decodeLimit(w, r, target, 1024)
}

func decodeLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	var trailing any
	if decoder.Decode(target) != nil || !errors.Is(decoder.Decode(&trailing), io.EOF) {
		failure(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func (h *handler) station(w http.ResponseWriter, r *http.Request, id string) (station, time.Time, time.Time, bool) {
	var s station
	var now, cutoff time.Time
	err := h.db.QueryRowContext(r.Context(), "SELECT "+stationFields+`, clock_timestamp(), (value #>> '{}')::timestamptz
		FROM stations CROSS JOIN config WHERE id=$1 AND key='scoring.cutoff_at'`, id).
		Scan(&s.ID, &s.Name, &s.Place, &s.Starts, &s.Ends, &s.DisplayState, &now, &cutoff)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
	} else if err != nil {
		internal(w)
	}
	return s, now, cutoff, err == nil
}

// status: no schedule-based lock any more (2026-12-13). Check-in follows the 開幕／閉幕 buttons in the admin console
// (a session is on screen only when staff opened it), and only the global scoring cutoff ends it.
func (s station) status(now, cutoff time.Time) string {
	if !now.Before(cutoff) {
		return "closed"
	}
	return "open"
}

func (h *handler) display(w http.ResponseWriter, r *http.Request) {
	s, now, cutoff, ok := h.station(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	status := s.status(now, cutoff)
	body := struct {
		station
		Status    string `json:"status"`
		Code      string `json:"code,omitempty"`
		RefreshMS int64  `json:"refreshMs"`
	}{station: s, Status: status, RefreshMS: 30000 - now.UnixMilli()%30000}
	if status == "open" {
		body.Code = h.sign("qr", s.ID, now.Unix()/30)
	}
	respond(w, http.StatusOK, body)
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `SELECT s.id, s.name, s.place, s.starts_at, s.ends_at, s.display_state,
		(SELECT count(*) FROM station_checkins c WHERE c.station_id=s.id),
		(SELECT count(*) FROM quiz_attempts q WHERE q.station_id=s.id)
		FROM stations s ORDER BY s.starts_at, s.id`)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	type item struct {
		station
		Count     int `json:"checkinCount"`
		QuizCount int `json:"quizCount"`
	}
	items := []item{}
	for rows.Next() {
		var x item
		if err := rows.Scan(&x.ID, &x.Name, &x.Place, &x.Starts, &x.Ends, &x.DisplayState, &x.Count, &x.QuizCount); err != nil {
			internal(w)
			return
		}
		items = append(items, x)
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, items)
}

func (h *handler) setState(w http.ResponseWriter, r *http.Request) {
	var body struct {
		State string `json:"state"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.State != "start" && body.State != "end" {
		failure(w, http.StatusBadRequest, "invalid_state")
		return
	}
	id := r.PathValue("id")
	actor, _ := auth.SessionIdentity(r)
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w)
		return
	}
	defer tx.Rollback()
	var previous string
	err = tx.QueryRowContext(r.Context(), "SELECT display_state FROM stations WHERE id=$1 FOR UPDATE", id).Scan(&previous)
	if errors.Is(err, sql.ErrNoRows) {
		failure(w, http.StatusNotFound, "station_unavailable")
		return
	}
	if err != nil {
		internal(w)
		return
	}
	if previous != body.State {
		if _, err := tx.ExecContext(r.Context(), "UPDATE stations SET display_state=$2 WHERE id=$1", id, body.State); err != nil {
			internal(w)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO audit_log(id,actor_id,action,target,before_state,after_state)
			VALUES(gen_random_uuid()::text,$1,'station_display_state',$2,to_jsonb($3::text),to_jsonb($4::text))`, actor, id, previous, body.State); err != nil {
			internal(w)
			return
		}
	}
	if tx.Commit() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, body)
}

func (h *handler) lookup(w http.ResponseWriter, r *http.Request) {
	id, ok := h.verify("qr", r.PathValue("code"), time.Now())
	if !ok {
		failure(w, http.StatusGone, "code_expired")
		return
	}
	s, now, cutoff, ok := h.station(w, r, id)
	if !ok {
		return
	}
	user, _ := auth.SessionIdentity(r)
	var checked bool
	err := h.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM station_checkins WHERE user_id=$1 AND station_id=$2)", user, id).Scan(&checked)
	if err != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, struct {
		station
		Status  string `json:"status"`
		Checked bool   `json:"checkedIn"`
	}{s, s.status(now, cutoff), checked})
}

type codeRequest struct {
	Code    string `json:"code"`
	Receipt string `json:"receipt,omitempty"`
}

// Preserve a valid scan across login without extending the displayed QR's lifetime.
func (h *handler) receipt(w http.ResponseWriter, r *http.Request) {
	var body codeRequest
	if !decode(w, r, &body) {
		return
	}
	id, valid := h.verify("qr", body.Code, time.Now())
	if !valid {
		failure(w, http.StatusGone, "code_expired")
		return
	}
	s, now, cutoff, ok := h.station(w, r, id)
	if !ok {
		return
	}
	if _, valid = h.verify("qr", body.Code, now); !valid || s.status(now, cutoff) != "open" {
		failure(w, http.StatusGone, "code_expired")
		return
	}
	respond(w, http.StatusOK, map[string]string{"receipt": h.sign("receipt", id, now.Unix())})
}

func (h *handler) footprints(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.SessionIdentity(r)
	rows, err := h.db.QueryContext(r.Context(), "SELECT station_id,created_at FROM station_checkins WHERE user_id=$1 ORDER BY created_at,station_id", user)
	if err != nil {
		internal(w)
		return
	}
	defer rows.Close()
	items := []footprint{}
	for rows.Next() {
		var x footprint
		if rows.Scan(&x.ID, &x.Created) != nil {
			internal(w)
			return
		}
		items = append(items, x)
	}
	if rows.Err() != nil {
		internal(w)
		return
	}
	respond(w, http.StatusOK, items)
}
