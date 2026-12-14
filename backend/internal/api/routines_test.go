package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Routines over HTTP: create one, Today lists its quest, other users cannot
// see it, archiving works, and deleting the account removes it (rules Q23-Q27).
func TestRoutinesOverHTTP(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-05")
	_, bob := register(t, h, "bob")
	_, alice := register(t, h, "alice")

	// 2026-12-05 is a Saturday.
	rec := doToken(t, h, http.MethodPost, "/me/routines?date=2026-12-05", bob,
		map[string]any{"title": "Water plants", "points": 2, "weekdays": []int{6, 1}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d, body %s", rec.Code, rec.Body)
	}
	routine := "/me/routines/" + decodeID(t, rec.Body.Bytes())
	if rec := doToken(t, h, http.MethodPost, "/me/routines?date=2026-12-05", bob,
		map[string]any{"title": "Nope", "weekdays": []int{}}); rec.Code != http.StatusBadRequest {
		t.Errorf("without weekdays: status %d, want 400", rec.Code)
	}

	var got routineResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, routine, bob, nil).Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Weekdays) != 2 || got.Weekdays[0] != 1 || got.StartsOn != "2026-12-05" || got.Archived {
		t.Errorf("routine = %+v, want Monday and Saturday from 2026-12-05", got)
	}
	if rec := doToken(t, h, http.MethodGet, routine, alice, nil); rec.Code != http.StatusNotFound {
		t.Errorf("alice: status %d, want 404", rec.Code)
	}

	var today todayResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/today?date=2026-12-05", bob, nil).Body.Bytes(), &today); err != nil {
		t.Fatal(err)
	}
	if len(today.Routines) != 1 || today.Routines[0].RoutineOn != "2026-12-05" || today.Routines[0].Title != "Water plants" {
		t.Fatalf("today's routines = %+v, want Saturday's quest", today.Routines)
	}
	if rec := doToken(t, h, http.MethodPut, "/me/today/"+today.Routines[0].ID+"?date=2026-12-05", bob, nil); rec.Code != http.StatusConflict {
		t.Errorf("put on a door: status %d, want 409", rec.Code)
	}

	if rec := doToken(t, h, http.MethodPatch, routine+"?date=2026-12-05", bob, map[string]any{"archived": true}); rec.Code != http.StatusNoContent {
		t.Fatalf("archive: status %d, body %s", rec.Code, rec.Body)
	}
	var list []routineResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/routines", bob, nil).Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].Archived {
		t.Errorf("routines = %+v, want one archived", list)
	}

	// Routines are removed with the account (they refer to its categories).
	var categories []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/task-categories", bob, nil).Body.Bytes(), &categories); err != nil || len(categories) == 0 {
		t.Fatalf("categories: %v", err)
	}
	if rec := doToken(t, h, http.MethodPost, "/me/routines?date=2026-12-05", bob,
		map[string]any{"title": "Another", "weekdays": []int{6}, "category_id": categories[0].ID}); rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d", rec.Code)
	}
	doToken(t, h, http.MethodGet, "/me/today?date=2026-12-05", bob, nil)
	if rec := doToken(t, h, http.MethodDelete, "/auth/account", bob,
		map[string]any{"password": "correct horse battery"}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete account: status %d, body %s", rec.Code, rec.Body)
	}
}
