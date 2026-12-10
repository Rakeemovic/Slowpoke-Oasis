package api

import "net/http"

// coinsResponse is what the user has: balance to spend, XP ever earned.
type coinsResponse struct {
	Balance int `json:"balance"`
	XP      int `json:"xp"`
}

// GET /me/coins
func (s *Server) getCoins(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	sum, err := s.rewards.Summary(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, coinsResponse{Balance: sum.Balance, XP: sum.XP})
}
