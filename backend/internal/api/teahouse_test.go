package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The teahouse over HTTP: starter rewards, redeeming only with enough coins,
// XP that never drops, undo on the same day only, and a history that keeps
// a deleted reward's name (rules G8-G11).
func TestTeahouseOverHTTP(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-10")
	_, bob := register(t, h, "bob")
	_, alice := register(t, h, "alice")

	var menu []rewardResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/rewards", bob, nil).Body.Bytes(), &menu); err != nil {
		t.Fatal(err)
	}
	if len(menu) != 6 || menu[0].Course != "tea" || menu[0].Price != 5 || menu[5].Course != "sweets" {
		t.Fatalf("starter menu = %+v, want six rewards from tea to sweets", menu)
	}
	tea := "/me/rewards/" + menu[0].ID

	if rec := doToken(t, h, http.MethodPost, "/me/rewards", bob, map[string]any{"name": "Nap", "course": "snack", "price": 3}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown course: status %d, want 400", rec.Code)
	}
	if rec := doToken(t, h, http.MethodPost, tea+"/redeem?date=2026-12-10", bob, nil); rec.Code != http.StatusConflict {
		t.Errorf("redeem without coins: status %d, want 409", rec.Code)
	}

	rec := doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": "Taxes", "points": 13})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create task: status %d, body %s", rec.Code, rec.Body)
	}
	if rec := doToken(t, h, http.MethodPost, "/me/tasks/"+decodeID(t, rec.Body.Bytes())+"/complete", bob, nil); rec.Code != http.StatusOK {
		t.Fatalf("complete: status %d, body %s", rec.Code, rec.Body)
	}

	if rec := doToken(t, h, http.MethodPost, tea+"/redeem?date=2026-12-10", alice, nil); rec.Code != http.StatusNotFound {
		t.Errorf("redeem someone else's reward: status %d, want 404", rec.Code)
	}
	rec = doToken(t, h, http.MethodPost, tea+"/redeem?date=2026-12-10", bob, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("redeem: status %d, body %s", rec.Code, rec.Body)
	}
	var redeemed struct {
		ID      string `json:"id"`
		Balance int    `json:"balance"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &redeemed); err != nil {
		t.Fatal(err)
	}
	if redeemed.Balance != 8 {
		t.Errorf("balance after redeeming = %d, want 8", redeemed.Balance)
	}
	var coins coinsResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/coins", bob, nil).Body.Bytes(), &coins); err != nil {
		t.Fatal(err)
	}
	if coins.Balance != 8 || coins.XP != 13 {
		t.Errorf("coins = %+v, want balance 8 and XP still 13", coins)
	}

	// The history keeps the name after the reward is deleted.
	if rec := doToken(t, h, http.MethodDelete, tea, bob, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete reward: status %d, body %s", rec.Code, rec.Body)
	}
	history := func(date string) []redemptionResponse {
		t.Helper()
		var out []redemptionResponse
		if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/redemptions?date="+date, bob, nil).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := history("2026-12-10"); len(got) != 1 || got[0].Name != "A fancy tea or coffee" || got[0].Price != 5 || !got[0].CanUndo {
		t.Errorf("history = %+v, want the tea, undoable today", got)
	}
	if got := history("2026-12-11"); got[0].CanUndo {
		t.Error("a redemption of yesterday can still be undone")
	}

	undo := "/me/redemptions/" + redeemed.ID
	if rec := doToken(t, h, http.MethodDelete, undo+"?date=2026-12-11", bob, nil); rec.Code != http.StatusConflict {
		t.Errorf("undo on the next day: status %d, want 409", rec.Code)
	}
	if rec := doToken(t, h, http.MethodDelete, undo+"?date=2026-12-10", alice, nil); rec.Code != http.StatusNotFound {
		t.Errorf("undo someone else's redemption: status %d, want 404", rec.Code)
	}
	if rec := doToken(t, h, http.MethodDelete, undo+"?date=2026-12-10", bob, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("undo: status %d, body %s", rec.Code, rec.Body)
	}
	if got := history("2026-12-10"); len(got) != 0 {
		t.Errorf("history after undo = %+v, want empty", got)
	}
}

// Rewards are limited to 50 per user (rule G8).
func TestRewardLimit(t *testing.T) {
	h := newTestHandler(t)
	_, bob := register(t, h, "bob")
	// Six starter rewards are there already.
	for i := 6; i < 50; i++ {
		if rec := doToken(t, h, http.MethodPost, "/me/rewards", bob, map[string]any{"name": "Treat", "course": "tea", "price": 1}); rec.Code != http.StatusCreated {
			t.Fatalf("reward %d: status %d, body %s", i+1, rec.Code, rec.Body)
		}
	}
	if rec := doToken(t, h, http.MethodPost, "/me/rewards", bob, map[string]any{"name": "One more", "course": "tea", "price": 1}); rec.Code != http.StatusConflict {
		t.Errorf("51st reward: status %d, want 409", rec.Code)
	}
}
