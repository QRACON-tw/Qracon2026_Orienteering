// Package admincatalog provides authoritative lookups for score corrections.
package admincatalog

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	ParticipantSearchPath = "/api/admin/participants/search"
	BackfillTasksPath     = "/api/admin/physical-tasks"
)

// IdentityResolver must return an ID from an authenticated server-side
// principal. The handler checks the actor's current database role as well.
type IdentityResolver func(*http.Request) (string, bool)

type handler struct {
	db       *sql.DB
	identity IdentityResolver
}

type participantSearchRequest struct {
	TicketNumber string `json:"ticketNumber"`
}

type Participant struct {
	ID           string `json:"id"`
	TicketNumber string `json:"ticketNumber"`
	DisplayName  string `json:"displayName"`
}

type BackfillStage struct {
	Stage  string `json:"stage"`
	RuleID string `json:"ruleId"`
	Label  string `json:"label"`
	Points int    `json:"points"`
}

type BackfillTask struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	OpensAt  time.Time       `json:"opensAt"`
	ClosesAt time.Time       `json:"closesAt"`
	Stages   []BackfillStage `json:"stages"`
}

// NewHandler mounts private, administrator-only lookups. Both endpoints
// recheck the active admin role inside the same database transaction.
func NewHandler(db *sql.DB, identity IdentityResolver) http.Handler {
	h := &handler{db: db, identity: identity}
	mux := http.NewServeMux()
	mux.HandleFunc(ParticipantSearchPath, h.searchParticipant)
	mux.HandleFunc(BackfillTasksPath, h.listBackfillTasks)
	return mux
}

func (h *handler) searchParticipant(w http.ResponseWriter, r *http.Request) {
	privateHeaders(w)
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	var body participantSearchRequest
	if err := decodeRequest(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	ticketNumber := strings.TrimSpace(body.TicketNumber)
	if ticketNumber == "" || len(ticketNumber) > 128 {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	tx, ok := h.beginAdminRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()

	var participant Participant
	err := tx.QueryRowContext(r.Context(), `
		SELECT id, ticket_number, display_name
		FROM users
		WHERE ticket_number = $1 AND role = 'attendee' AND status = 'active'`, ticketNumber,
	).Scan(&participant.ID, &participant.TicketNumber, &participant.DisplayName)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "participant_unavailable")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, participant)
}

func (h *handler) listBackfillTasks(w http.ResponseWriter, r *http.Request) {
	privateHeaders(w)
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	tx, ok := h.beginAdminRead(w, r)
	if !ok {
		return
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(r.Context(), `
		SELECT t.id, t.name, t.opens_at, t.closes_at,
		       first_rule.id, first_rule.label, first_rule.points,
		       first_rule.category = 'physical' AND first_rule.points > 0
	           AND first_rule.max_per_slot IS NULL,
	       complete_rule.id, complete_rule.label, complete_rule.points,
	       complete_rule.category = 'physical' AND complete_rule.points > 0
	           AND complete_rule.max_per_slot IS NULL
		FROM physical_tasks AS t
		JOIN scoring_rules AS first_rule ON first_rule.id = t.first_rule_id
		JOIN scoring_rules AS complete_rule ON complete_rule.id = t.complete_rule_id
		WHERE t.active = TRUE
		  AND t.opens_at IS NOT NULL
		  AND t.closes_at IS NOT NULL
		  AND t.closes_at > t.opens_at
		  AND t.max_per_user > 0
		  AND (
		      (first_rule.category = 'physical' AND first_rule.points > 0 AND first_rule.max_per_slot IS NULL)
		      OR
		      (complete_rule.category = 'physical' AND complete_rule.points > 0 AND complete_rule.max_per_slot IS NULL)
		  )
		ORDER BY t.list_position, t.id`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return
	}
	defer rows.Close()

	tasks := make([]BackfillTask, 0)
	for rows.Next() {
		var task BackfillTask
		var firstRuleID, firstLabel, completeRuleID, completeLabel string
		var firstPoints, completePoints int
		var firstEligible, completeEligible bool
		if err := rows.Scan(
			&task.ID, &task.Name, &task.OpensAt, &task.ClosesAt,
			&firstRuleID, &firstLabel, &firstPoints, &firstEligible,
			&completeRuleID, &completeLabel, &completePoints, &completeEligible,
		); err != nil {
			writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
			return
		}
		task.Stages = make([]BackfillStage, 0, 2)
		if firstEligible {
			task.Stages = append(task.Stages, BackfillStage{
				Stage: "first", RuleID: firstRuleID, Label: firstLabel, Points: firstPoints,
			})
		}
		if completeEligible {
			task.Stages = append(task.Stages, BackfillStage{
				Stage: "complete", RuleID: completeRuleID, Label: completeLabel, Points: completePoints,
			})
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (h *handler) beginAdminRead(w http.ResponseWriter, r *http.Request) (*sql.Tx, bool) {
	if h == nil || h.db == nil {
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return nil, false
	}
	if h.identity == nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return nil, false
	}
	actorID, ok := h.identity(r)
	if !ok || strings.TrimSpace(actorID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return nil, false
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return nil, false
	}
	var role, status string
	err = tx.QueryRowContext(r.Context(), `
		SELECT CASE WHEN cardinality(teams) > 0 THEN 'admin' ELSE role END, status FROM users WHERE id = $1 FOR SHARE`, actorID,
	).Scan(&role, &status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (role != "admin" || status != "active")) {
		_ = tx.Rollback()
		writeError(w, http.StatusForbidden, "admin_forbidden")
		return nil, false
	}
	if err != nil {
		_ = tx.Rollback()
		writeError(w, http.StatusServiceUnavailable, "admin_catalog_unavailable")
		return nil, false
	}
	return tx, true
}

func decodeRequest(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("request must contain exactly one JSON value")
	}
	return nil
}

func privateHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
