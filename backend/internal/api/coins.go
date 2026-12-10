package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
)

// coinsResponse is what the user has: balance to spend, XP ever earned, and
// the level (floor) with its layer and XP range (rules G5, G6).
type coinsResponse struct {
	Balance     int            `json:"balance"`
	XP          int            `json:"xp"`
	Level       int            `json:"level"`
	Layer       int            `json:"layer"`
	LevelXP     int            `json:"level_xp"`
	NextLevelXP int            `json:"next_level_xp"`
	Attributes  map[string]int `json:"attributes"`
}

// paidResponse is what a completion paid. level_reached is left out unless
// the coins reached a new level; streak_bonus, the part of coins that is the
// weekly streak bonus (rule Q30), unless one was paid.
type paidResponse struct {
	Coins        int `json:"coins"`
	LevelReached int `json:"level_reached,omitempty"`
	StreakBonus  int `json:"streak_bonus,omitempty"`
}

func newPaidResponse(p rewards.Paid) paidResponse {
	return paidResponse{Coins: p.Coins, LevelReached: p.LevelReached, StreakBonus: p.StreakBonus}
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
	writeJSON(w, http.StatusOK, coinsResponse{
		Balance: sum.Balance, XP: sum.XP, Level: sum.Level, Layer: sum.Layer,
		LevelXP: sum.LevelXP, NextLevelXP: sum.NextLevelXP, Attributes: sum.Attributes,
	})
}
