package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
)

// rewardRequest creates a reward: name, course (tea, meal, sweets) and price
// in coins are required (rule G8).
type rewardRequest struct {
	Name   string `json:"name"`
	Course string `json:"course"`
	Price  int    `json:"price"`
}

// rewardPatchRequest changes a reward; left-out fields stay unchanged.
type rewardPatchRequest struct {
	Name   *string `json:"name"`
	Course *string `json:"course"`
	Price  *int    `json:"price"`
}

type rewardResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Course string `json:"course"`
	Price  int    `json:"price"`
}

type redemptionResponse struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Price      int    `json:"price"`
	RedeemedOn string `json:"redeemed_on"`
	CanUndo    bool   `json:"can_undo"`
}

// GET /me/rewards
func (s *Server) listRewards(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	items, err := s.rewards.ListRewards(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]rewardResponse, 0, len(items))
	for _, item := range items {
		out = append(out, rewardResponse{ID: item.ID, Name: item.Name, Course: item.Course, Price: item.Price})
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/rewards
func (s *Server) createReward(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req rewardRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.rewards.CreateReward(r.Context(), userID,
		rewards.Reward{Name: req.Name, Course: req.Course, Price: req.Price}, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH /me/rewards/{reward}
func (s *Server) updateReward(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req rewardPatchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := rewards.RewardPatch{Name: req.Name, Course: req.Course, Price: req.Price}
	noContentOrFail(w, s.rewards.UpdateReward(r.Context(), userID, r.PathValue("reward"), patch))
}

// DELETE /me/rewards/{reward}
func (s *Server) deleteReward(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	noContentOrFail(w, s.rewards.DeleteReward(r.Context(), userID, r.PathValue("reward")))
}

// POST /me/rewards/{reward}/redeem?date=
// The app's date is the day on which the redemption can be undone (rule G11).
func (s *Server) redeemReward(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	id, balance, err := s.rewards.Redeem(r.Context(), userID, r.PathValue("reward"), today, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "balance": balance})
}

// GET /me/redemptions?date=
func (s *Server) listRedemptions(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	items, err := s.rewards.Redemptions(r.Context(), userID, today)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]redemptionResponse, 0, len(items))
	for _, item := range items {
		out = append(out, redemptionResponse{
			ID: item.ID, Name: item.Name, Price: item.Price, RedeemedOn: item.RedeemedOn, CanUndo: item.CanUndo,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// DELETE /me/redemptions/{redemption}?date=
func (s *Server) undoRedemption(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	noContentOrFail(w, s.rewards.UndoRedemption(r.Context(), userID, r.PathValue("redemption"), today))
}
