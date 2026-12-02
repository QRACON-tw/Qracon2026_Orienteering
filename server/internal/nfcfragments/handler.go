package nfcfragments

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

const CollectionPath = "/api/me/nfc-fragments"

type IdentityResolver func(*http.Request) (UserID, bool)

type collectionResponse struct {
	TotalCount     int                         `json:"totalCount"`
	CollectedCount int                         `json:"collectedCount"`
	Fragments      []fragmentResponse          `json:"fragments"`
	Rewards        []rewardAcquisitionResponse `json:"rewards"`
}

type fragmentResponse struct {
	FragmentID int       `json:"fragmentId"`
	Method     string    `json:"method"`
	AcquiredAt time.Time `json:"acquiredAt"`
}

type rewardAcquisitionResponse struct {
	RewardID   string    `json:"rewardId"`
	Method     string    `json:"method"`
	AcquiredAt time.Time `json:"acquiredAt"`
}

type handlerError struct {
	Error string `json:"error"`
}

func NewCollectionHandler(service *Service, identity IdentityResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeCollectionError(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		if service == nil || identity == nil {
			writeCollectionError(w, http.StatusServiceUnavailable, "nfc_collection_unavailable")
			return
		}
		userID, ok := identity(r)
		if !ok || userID == "" {
			writeCollectionError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		snapshot, err := service.GetCollection(r.Context(), userID)
		if err != nil {
			if errors.Is(err, ErrUnknownUser) || errors.Is(err, ErrInvalidUserID) {
				writeCollectionError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			writeCollectionError(w, http.StatusServiceUnavailable, "nfc_collection_unavailable")
			return
		}

		response := collectionResponse{
			TotalCount:     FragmentCount,
			CollectedCount: snapshot.CollectedCount,
			Fragments:      make([]fragmentResponse, 0, len(snapshot.Fragments)),
			Rewards:        make([]rewardAcquisitionResponse, 0, len(snapshot.Rewards)),
		}
		for _, fragment := range snapshot.Fragments {
			response.Fragments = append(response.Fragments, fragmentResponse{
				FragmentID: int(fragment.FragmentID),
				Method:     fragment.Method,
				AcquiredAt: fragment.AcquiredAt,
			})
		}
		for _, reward := range snapshot.Rewards {
			response.Rewards = append(response.Rewards, rewardAcquisitionResponse{
				RewardID:   reward.RewardID,
				Method:     reward.Method,
				AcquiredAt: reward.AcquiredAt,
			})
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(response)
	})
}

func writeCollectionError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(handlerError{Error: code})
}
