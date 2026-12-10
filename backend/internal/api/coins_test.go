package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Coins over HTTP: completing a task answers what it paid, GET /me/coins
// adds it up, and only once per task (rules G2, G4, G5).
func TestCoinsOverHTTP(t *testing.T) {
	h := newTestHandler(t)
	_, bob := register(t, h, "bob")
	_, alice := register(t, h, "alice")

	rec := doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": "Taxes", "points": 5})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create task: status %d, body %s", rec.Code, rec.Body)
	}
	task := "/me/tasks/" + decodeID(t, rec.Body.Bytes())

	complete := func() int {
		t.Helper()
		rec := doToken(t, h, http.MethodPost, task+"/complete", bob, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("complete: status %d, body %s", rec.Code, rec.Body)
		}
		var resp struct {
			Coins int `json:"coins"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Coins
	}
	coins := func(token string) coinsResponse {
		t.Helper()
		var resp coinsResponse
		if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/coins", token, nil).Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	if got := complete(); got != 5 {
		t.Errorf("first completion paid %d, want 5", got)
	}
	if rec := doToken(t, h, http.MethodPost, task+"/reopen", bob, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("reopen: status %d, body %s", rec.Code, rec.Body)
	}
	if got := complete(); got != 0 {
		t.Errorf("second completion paid %d, want 0", got)
	}
	if got := coins(bob); got.Balance != 5 || got.XP != 5 || got.Level != 1 || got.Layer != 1 || got.LevelXP != 0 || got.NextLevelXP != 20 {
		t.Errorf("bob = %+v, want balance and XP 5 on level 1 (0 to 20 XP)", got)
	}
	// G7: all six attributes, even without points (the task has no category).
	if got := coins(bob).Attributes; len(got) != 6 || got["wisdom"] != 0 {
		t.Errorf("attributes = %v, want six at 0", got)
	}
	if got := coins(alice); got.Balance != 0 || got.XP != 0 {
		t.Errorf("alice = %+v, want nothing", got)
	}
	if rec := doToken(t, h, http.MethodGet, "/me/coins", "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without login: status %d, want 401", rec.Code)
	}
}
