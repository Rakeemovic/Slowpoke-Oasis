package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// householdQuests reads a household's quest board and fails the test on an error.
func householdQuests(t *testing.T, h http.Handler, board, token string) []taskResponse {
	t.Helper()
	rec := doToken(t, h, http.MethodGet, board, token, nil)
	expectStatus(t, "GET board", rec.Code, http.StatusOK)
	var out []taskResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return out
}

// H1: every member adds quests to the board; only the creator and the owner
// change or delete them; outsiders and personal paths do not see them.
func TestHouseholdQuestBoard(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	_, carolToken := register(t, h, "carol")
	_, erinToken := register(t, h, "erin")
	_, daveToken := register(t, h, "dave")
	lists, _ := householdWithCarol(t, h, bobToken)
	household := lists[:len(lists)-len("/shopping-lists")]
	rec := doToken(t, h, http.MethodPost, household+"/members", bobToken, map[string]any{"username": "erin"})
	expectStatus(t, "add erin", rec.Code, http.StatusNoContent)
	board := household + "/quests"

	rec = doToken(t, h, http.MethodPost, board, carolToken, map[string]any{"title": "Clean the bathroom", "points": 3})
	expectStatus(t, "carol adds", rec.Code, http.StatusCreated)
	questID := decodeID(t, rec.Body.Bytes())

	quests := householdQuests(t, h, board, bobToken)
	if len(quests) != 1 || quests[0].Title != "Clean the bathroom" || quests[0].AssigneeID != nil {
		t.Fatalf("board: %+v, want carol's quest in the backlog", quests)
	}
	if quests[0].HouseholdID == "" || quests[0].CreatedBy == "" {
		t.Errorf("quest misses household_id or created_by: %+v", quests[0])
	}

	rec = doToken(t, h, http.MethodPost, board, carolToken, map[string]any{"title": "Sorted", "category_id": "anything"})
	expectStatus(t, "household quest with a category", rec.Code, http.StatusBadRequest)

	quest := board + "/" + questID + "?date=2026-12-14"
	rec = doToken(t, h, http.MethodPatch, quest, erinToken, map[string]any{"title": "Mine now"})
	expectStatus(t, "erin edits carol's quest", rec.Code, http.StatusForbidden)
	rec = doToken(t, h, http.MethodPatch, quest, bobToken, map[string]any{"title": "Clean the bathroom well"})
	expectStatus(t, "owner edits", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, quest, carolToken, map[string]any{"points": 5})
	expectStatus(t, "creator edits", rec.Code, http.StatusNoContent)

	// The backlog quest is nobody's personal task yet (H3).
	rec = doToken(t, h, http.MethodGet, "/me/tasks", carolToken, nil)
	if body := rec.Body.String(); body != "[]\n" && body != "[]" {
		t.Errorf("carol's personal tasks: %s, want none", body)
	}
	rec = doToken(t, h, http.MethodGet, "/me/tasks/"+questID, carolToken, nil)
	expectStatus(t, "household quest through the personal path", rec.Code, http.StatusNotFound)

	rec = doToken(t, h, http.MethodGet, board, daveToken, nil)
	expectStatus(t, "dave reads", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodGet, board+"/"+questID, daveToken, nil)
	expectStatus(t, "dave reads the quest", rec.Code, http.StatusNotFound)

	rec = doToken(t, h, http.MethodDelete, board+"/"+questID, erinToken, nil)
	expectStatus(t, "erin deletes", rec.Code, http.StatusForbidden)
	rec = doToken(t, h, http.MethodDelete, board+"/"+questID, carolToken, nil)
	expectStatus(t, "creator deletes", rec.Code, http.StatusNoContent)
	if quests := householdQuests(t, h, board, bobToken); len(quests) != 0 {
		t.Errorf("board after delete: %+v", quests)
	}
}

// A member who leaves hands the quests they created over to the placeholder.
func TestHouseholdQuestCreatorLeaves(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	carolID, carolToken := register(t, h, "carol")
	lists, _ := householdWithCarol(t, h, bobToken)
	household := lists[:len(lists)-len("/shopping-lists")]
	board := household + "/quests"
	rec := doToken(t, h, http.MethodPost, board, carolToken, map[string]any{"title": "Water the plants"})
	questID := decodeID(t, rec.Body.Bytes())

	rec = doToken(t, h, http.MethodDelete, household+"/members/"+carolID, carolToken, nil)
	expectStatus(t, "carol leaves", rec.Code, http.StatusNoContent)

	quests := householdQuests(t, h, board, bobToken)
	if len(quests) != 1 || quests[0].ID != questID || quests[0].CreatedBy != "former-member" {
		t.Fatalf("board after carol left: %+v, want her quest by former-member", quests)
	}
}
