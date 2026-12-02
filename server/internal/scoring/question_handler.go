package scoring

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type questionRequest struct {
	ParticipantCode string `json:"participantCode"`
	SlotID          string `json:"slotId"`
}

type questionResponse struct {
	Status        string `json:"status"`
	SlotID        string `json:"slotId"`
	AwardedPoints int    `json:"awardedPoints"`
}

type questionError struct {
	Error string `json:"error"`
}

func NewQuestionHandler(
	service *QuestionService,
	workerIdentity WorkerIdentityResolver,
	participantCode ParticipantCodeResolver,
	slotResolver QuestionSlotResolver,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeQuestionError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if service == nil || workerIdentity == nil || participantCode == nil || slotResolver == nil {
			writeQuestionError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			return
		}

		workerID, ok := workerIdentity(r)
		if !ok || strings.TrimSpace(workerID) == "" {
			writeQuestionError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var body questionRequest
		if err := decoder.Decode(&body); err != nil {
			writeQuestionError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
			writeQuestionError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		body.ParticipantCode = strings.TrimSpace(body.ParticipantCode)
		body.SlotID = strings.TrimSpace(body.SlotID)
		if body.ParticipantCode == "" || len(body.ParticipantCode) > 2048 || body.SlotID == "" || len(body.SlotID) > 128 {
			writeQuestionError(w, http.StatusBadRequest, "invalid_request")
			return
		}

		slot, err := slotResolver(r.Context(), body.SlotID)
		if errors.Is(err, ErrQuestionSlotUnavailable) {
			writeQuestionError(w, http.StatusNotFound, "question_slot_unavailable")
			return
		}
		if err != nil {
			writeQuestionError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			return
		}
		if slot.ID != body.SlotID || !validQuestionSlot(slot) {
			writeQuestionError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			return
		}

		participantID, err := participantCode(r.Context(), body.ParticipantCode)
		if errors.Is(err, ErrInvalidParticipantCode) || (err == nil && strings.TrimSpace(participantID) == "") {
			writeQuestionError(w, http.StatusUnprocessableEntity, "participant_code_invalid")
			return
		}
		if err != nil {
			writeQuestionError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			return
		}

		result, err := service.AwardQuestion(r.Context(), QuestionInput{
			WorkerID:      workerID,
			ParticipantID: participantID,
			Slot:          slot,
		})
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidInput):
				writeQuestionError(w, http.StatusBadRequest, "invalid_request")
			case errors.Is(err, ErrWorkerForbidden):
				writeQuestionError(w, http.StatusForbidden, "worker_forbidden")
			case errors.Is(err, ErrUnknownParticipant):
				writeQuestionError(w, http.StatusUnprocessableEntity, "participant_unavailable")
			case errors.Is(err, ErrScoringClosed):
				writeQuestionError(w, http.StatusLocked, "scoring_closed")
			case errors.Is(err, ErrQuestionSlotClosed):
				writeQuestionError(w, http.StatusLocked, "question_slot_closed")
			case errors.Is(err, ErrUnavailable), errors.Is(err, ErrUnsupportedPolicy):
				writeQuestionError(w, http.StatusServiceUnavailable, "scoring_unavailable")
			default:
				writeQuestionError(w, http.StatusInternalServerError, "internal_error")
			}
			return
		}

		status := "awarded"
		if result.AlreadyRecorded {
			status = "already_recorded"
		} else if result.AlreadyAwarded {
			status = "already_awarded"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(questionResponse{
			Status:        status,
			SlotID:        result.SlotID,
			AwardedPoints: result.Points,
		})
	})
}

func writeQuestionError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(questionError{Error: code})
}
