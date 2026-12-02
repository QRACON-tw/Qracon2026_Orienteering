package scoring

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type WorkerIdentityResolver func(*http.Request) (string, bool)

// ParticipantCodeResolver must verify an opaque participant credential using
// server-side data. It must never interpret the code as a user ID or ticket
// number, and should not persist or log the raw credential.
type ParticipantCodeResolver func(context.Context, string) (string, error)

type scanRequest struct {
	ParticipantCode string `json:"participantCode"`
	TaskID          string `json:"taskId"`
	Stage           Stage  `json:"stage"`
}

type scanError struct {
	Error string `json:"error"`
}

type scanResponse struct {
	Status        string `json:"status"`
	TaskID        string `json:"taskId"`
	Stage         Stage  `json:"stage"`
	AwardedPoints int    `json:"awardedPoints"`
}

func NewHandler(service *Service, workerIdentity WorkerIdentityResolver, participantCode ParticipantCodeResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeScanError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if service == nil || workerIdentity == nil || participantCode == nil {
			writeScanError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			return
		}

		workerID, ok := workerIdentity(r)
		if !ok || strings.TrimSpace(workerID) == "" {
			writeScanError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var body scanRequest
		if err := decoder.Decode(&body); err != nil {
			writeScanError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
			writeScanError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		body.ParticipantCode = strings.TrimSpace(body.ParticipantCode)
		body.TaskID = strings.TrimSpace(body.TaskID)
		if body.ParticipantCode == "" || len(body.ParticipantCode) > 2048 || body.TaskID == "" || len(body.TaskID) > 128 {
			writeScanError(w, http.StatusBadRequest, "invalid_request")
			return
		}

		participantID, err := participantCode(r.Context(), body.ParticipantCode)
		if errors.Is(err, ErrInvalidParticipantCode) || (err == nil && strings.TrimSpace(participantID) == "") {
			writeScanError(w, http.StatusUnprocessableEntity, "participant_code_invalid")
			return
		}
		if err != nil {
			writeScanError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			return
		}

		result, err := service.AwardScan(r.Context(), ScanInput{
			WorkerID:      workerID,
			ParticipantID: participantID,
			TaskID:        body.TaskID,
			Stage:         body.Stage,
		})
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidInput):
				writeScanError(w, http.StatusBadRequest, "invalid_request")
			case errors.Is(err, ErrWorkerForbidden):
				writeScanError(w, http.StatusForbidden, "worker_forbidden")
			case errors.Is(err, ErrUnknownParticipant):
				writeScanError(w, http.StatusUnprocessableEntity, "participant_unavailable")
			case errors.Is(err, ErrTaskClosed), errors.Is(err, ErrScoringClosed):
				writeScanError(w, http.StatusLocked, "scoring_closed")
			case errors.Is(err, ErrTaskUnavailable):
				writeScanError(w, http.StatusNotFound, "task_unavailable")
			case errors.Is(err, ErrCapReached):
				writeScanError(w, http.StatusConflict, "scoring_cap_reached")
			case errors.Is(err, ErrUnavailable), errors.Is(err, ErrUnsupportedPolicy):
				writeScanError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			default:
				writeScanError(w, http.StatusInternalServerError, "internal_error")
			}
			return
		}

		status := "awarded"
		if result.AlreadyAwarded {
			status = "already_awarded"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(scanResponse{
			Status:        status,
			TaskID:        result.TaskID,
			Stage:         result.Stage,
			AwardedPoints: result.Points,
		})
	})
}

func writeScanError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(scanError{Error: code})
}
