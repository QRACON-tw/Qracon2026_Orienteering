package settlement

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	SnapshotsPath   = "/api/admin/settlements/snapshots"
	LotteryLockPath = "/api/admin/settlements/lottery-lock"
	BackfillPath    = "/api/admin/score-events/backfill"
	ExportCSVPath   = "/api/admin/export.csv"
	ScoreEventsPath = "/api/admin/score-events"
)

// IdentityResolver must return the ID from an already-authenticated
// server-side principal. Authorization is checked again against the database.
type IdentityResolver func(*http.Request) (string, bool)

type handler struct {
	service  *Service
	identity IdentityResolver
}

type errorResponse struct {
	Error string `json:"error"`
}

type listResponse struct {
	Snapshots []Snapshot `json:"snapshots"`
}

type lotteryLockRequest struct {
	SnapshotID string `json:"snapshotId"`
}

type reverseRequest struct {
	Reason string `json:"reason"`
}

type backfillRequest struct {
	ParticipantID string    `json:"participantId"`
	TaskID        string    `json:"taskId"`
	Stage         string    `json:"stage"`
	OccurredAt    time.Time `json:"occurredAt"`
	Reason        string    `json:"reason"`
	EvidenceRef   string    `json:"evidenceRef"`
}

type scoreEventSearchRequest struct {
	Limit        *int   `json:"limit"`
	Before       string `json:"before"`
	TicketNumber string `json:"ticketNumber"`
}

// NewHandler mounts the administrator settlement API. The host still supplies
// authentication, database startup, and the trusted principal resolver.
func NewHandler(service *Service, identity IdentityResolver) http.Handler {
	h := &handler{service: service, identity: identity}
	mux := http.NewServeMux()
	mux.HandleFunc(SnapshotsPath, h.snapshots)
	mux.HandleFunc(LotteryLockPath, h.lockLottery)
	mux.HandleFunc(BackfillPath, h.backfillScan)
	mux.HandleFunc(ExportCSVPath, h.exportCSV)
	mux.HandleFunc("GET "+ScoreEventsPath, h.listScoreEvents)
	mux.HandleFunc("POST "+ScoreEventsPath+"/search", h.searchScoreEvents)
	mux.HandleFunc("/api/admin/score-events/{eventID}/reverse", h.reverseEvent)
	return mux
}

func (h *handler) listScoreEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return
	}
	values := r.URL.Query()
	for key, entries := range values {
		if (key != "limit" && key != "before") || len(entries) != 1 {
			writeJSONError(w, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	limit := 50
	if rawLimit, exists := values["limit"]; exists {
		parsed, err := strconv.Atoi(rawLimit[0])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		limit = parsed
	}
	page, err := h.service.ListScoreEvents(r.Context(), actorID, ScoreEventQuery{
		Limit:  limit,
		Before: values.Get("before"),
	})
	if err != nil {
		writeSettlementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *handler) searchScoreEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if r.URL.RawQuery != "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return
	}
	var body scoreEventSearchRequest
	if err := decodeJSON(w, r, &body); err != nil || strings.TrimSpace(body.TicketNumber) == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	limit := 50
	if body.Limit != nil {
		limit = *body.Limit
	}
	page, err := h.service.ListScoreEvents(r.Context(), actorID, ScoreEventQuery{
		Limit:        limit,
		Before:       body.Before,
		TicketNumber: body.TicketNumber,
	})
	if err != nil {
		writeSettlementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *handler) exportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return
	}
	roster, err := h.service.ExportAttendees(r.Context(), actorID)
	if err != nil {
		writeSettlementError(w, err)
		return
	}

	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	if err := writer.Write([]string{"name", "level", "accessory_count", "token"}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	for _, attendee := range roster.Attendees {
		accessoryCount := ""
		if attendee.AccessoryCount != nil {
			accessoryCount = strconv.Itoa(*attendee.AccessoryCount)
		}
		if err := writer.Write([]string{
			csvSafeField(attendee.DisplayName),
			csvSafeField(attendee.Level),
			accessoryCount,
			csvSafeField(attendee.Token),
		}); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "internal_error")
			return
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="qracon-attendees.csv"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Settlement-Finalized", strconv.FormatBool(roster.Finalized))
	if roster.Finalized {
		w.Header().Set("X-Settlement-Snapshot-ID", roster.SnapshotID)
		w.Header().Set("X-Settlement-Snapshot-Version", strconv.FormatInt(roster.SnapshotVersion, 10))
	}
	_, _ = w.Write(output.Bytes())
}

func csvSafeField(value string) string {
	first := strings.TrimLeftFunc(value, unicode.IsSpace)
	if first == "" {
		return value
	}
	switch first[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

func (h *handler) backfillScan(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return
	}
	var body backfillRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	backfill, err := h.service.BackfillScan(r.Context(), actorID, BackfillInput{
		ParticipantID: body.ParticipantID,
		TaskID:        body.TaskID,
		Stage:         body.Stage,
		OccurredAt:    body.OccurredAt,
		Reason:        body.Reason,
		EvidenceRef:   body.EvidenceRef,
	})
	if err != nil {
		writeSettlementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, backfill)
}

func (h *handler) snapshots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return
	}
	if r.Method == http.MethodGet {
		snapshots, err := h.service.ListSnapshots(r.Context(), actorID)
		if err != nil {
			writeSettlementError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, listResponse{Snapshots: snapshots})
		return
	}
	if err := requireEmptyBody(w, r); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	snapshot, err := h.service.CreateSnapshot(r.Context(), actorID)
	if err != nil {
		writeSettlementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, snapshot)
}

func (h *handler) lockLottery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return
	}
	var body lotteryLockRequest
	if err := decodeJSON(w, r, &body); err != nil || strings.TrimSpace(body.SnapshotID) == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	lock, err := h.service.LockLottery(r.Context(), actorID, body.SnapshotID)
	if err != nil {
		writeSettlementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, lock)
}

func (h *handler) reverseEvent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	actorID, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.service == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return
	}
	eventID := strings.TrimSpace(r.PathValue("eventID"))
	var body reverseRequest
	if err := decodeJSON(w, r, &body); err != nil || strings.TrimSpace(body.Reason) == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	reversal, err := h.service.ReverseEvent(r.Context(), actorID, eventID, body.Reason)
	if err != nil {
		writeSettlementError(w, err)
		return
	}
	status := http.StatusCreated
	if reversal.AlreadyReversed {
		status = http.StatusOK
	}
	writeJSON(w, status, reversal)
}

func (h *handler) actor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if h.identity == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
		return "", false
	}
	actorID, ok := h.identity(r)
	actorID = strings.TrimSpace(actorID)
	if !ok || actorID == "" {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return "", false
	}
	return actorID, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("request must contain one JSON value")
	}
	return nil
}

func requireEmptyBody(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1)
	var content [1]byte
	n, err := r.Body.Read(content[:])
	if n != 0 || (err != nil && !errors.Is(err, io.EOF)) {
		return errors.New("request body must be empty")
	}
	return nil
}

func writeSettlementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrUnauthenticated):
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrForbidden):
		writeJSONError(w, http.StatusForbidden, "admin_forbidden")
	case errors.Is(err, ErrInvalidInput):
		writeJSONError(w, http.StatusBadRequest, "invalid_request")
	case errors.Is(err, ErrSnapshotNotFound):
		writeJSONError(w, http.StatusNotFound, "snapshot_unavailable")
	case errors.Is(err, ErrCutoffNotReached), errors.Is(err, ErrScoringLocked),
		errors.Is(err, ErrEventNotReversible), errors.Is(err, ErrAlreadyReversed),
		errors.Is(err, ErrInitialSnapshot), errors.Is(err, ErrLotteryAlreadyStarted),
		errors.Is(err, ErrSnapshotStale), errors.Is(err, ErrBackfillDuplicate),
		errors.Is(err, ErrBackfillNotEligible):
		writeJSONError(w, http.StatusConflict, "settlement_conflict")
	case errors.Is(err, ErrUnavailable), errors.Is(err, ErrLedgerInvalid):
		writeJSONError(w, http.StatusServiceUnavailable, "settlement_unavailable")
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal_error")
	}
}

func writeJSONError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorResponse{Error: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
