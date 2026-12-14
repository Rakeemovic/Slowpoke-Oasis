package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The weekly streak over HTTP: Today reports it, the last routine quest of
// the week pays the bonus, and the rest week switch works (rules Q28-Q30).
func TestStreakOverHTTP(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-05")
	_, bob := register(t, h, "bob")

	// 2026-12-05 is a Saturday, the only day of the routine.
	if rec := doToken(t, h, http.MethodPost, "/me/routines?date=2026-12-05", bob,
		map[string]any{"title": "Water plants", "weekdays": []int{6}}); rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d, body %s", rec.Code, rec.Body)
	}
	today := func() todayResponse {
		var out todayResponse
		if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/today?date=2026-12-05", bob, nil).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	view := today()
	if view.Streak != (streakResponse{}) {
		t.Errorf("streak before = %+v, want zero", view.Streak)
	}

	var paid paidResponse
	rec := doToken(t, h, http.MethodPost, "/me/tasks/"+view.Routines[0].ID+"/complete", bob, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &paid); err != nil {
		t.Fatal(err)
	}
	if paid.Coins != 2 || paid.StreakBonus != 1 {
		t.Errorf("paid = %+v, want 1 coin and 1 streak bonus", paid)
	}
	if got := today().Streak; got.Weeks != 1 || !got.WeekDone {
		t.Errorf("streak = %+v, want 1 week, done", got)
	}

	if rec := doToken(t, h, http.MethodPut, "/me/rest-week?date=2026-12-05", bob, map[string]any{"resting": true}); rec.Code != http.StatusNoContent {
		t.Fatalf("rest: status %d, body %s", rec.Code, rec.Body)
	}
	if !today().Streak.Resting {
		t.Error("streak not resting after PUT /me/rest-week")
	}
	if rec := doToken(t, h, http.MethodPut, "/me/rest-week?date=nope", bob, map[string]any{"resting": true}); rec.Code != http.StatusBadRequest {
		t.Errorf("bad date: status %d, want 400", rec.Code)
	}
}
