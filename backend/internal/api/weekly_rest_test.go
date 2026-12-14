package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestWeeklyRest(t *testing.T) {
	h := newTestHandlerOn(t, "2099-01-07")
	_, bob := register(t, h, "bob")
	// A date far ahead, so the account is older than the rest day (rule Q31).
	const path = "/me/weekly-rest?date=2099-01-07"

	rec := doToken(t, h, http.MethodGet, path, bob, nil)
	var got weeklyRestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("get: status %d, body %s", rec.Code, rec.Body)
	}
	if !got.Due || got.RestOn != "2099-01-05" || got.Quests == nil || got.Path == nil {
		t.Fatalf("get = %+v", got)
	}

	if rec := doToken(t, h, http.MethodPost, path, bob, map[string]any{"path": []string{strings.Repeat("x", 201)}}); rec.Code != http.StatusBadRequest {
		t.Errorf("long intention: status %d, want 400", rec.Code)
	}
	rec = doToken(t, h, http.MethodPost, path, bob, map[string]any{"path": []string{"Walk"}})
	if rec.Code != http.StatusCreated || rec.Body.String() != "{\"coins\":2}\n" {
		t.Fatalf("complete: status %d, body %s", rec.Code, rec.Body)
	}
	if rec := doToken(t, h, http.MethodPost, path, bob, map[string]any{}); rec.Code != http.StatusConflict {
		t.Errorf("twice: status %d, want 409", rec.Code)
	}
	rec = doToken(t, h, http.MethodGet, "/me/today?date=2099-01-07", bob, nil)
	var today todayResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &today); err != nil || today.WeeklyRest.Due || len(today.WeeklyRest.Path) != 1 {
		t.Fatalf("today: %s", rec.Body)
	}
}
