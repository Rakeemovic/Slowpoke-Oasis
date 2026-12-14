package api

import (
	"encoding/json"
	"net/http"
	"strings"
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
	h := newTestHandlerOn(t, "2026-12-14")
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
	rec = doToken(t, h, http.MethodPatch, quest, carolToken, map[string]any{"first_step": "Get the bucket"})
	expectStatus(t, "first step on a household quest", rec.Code, http.StatusBadRequest)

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

// A member who leaves hands the quests they created over to the placeholder
// and gives back the open quests they held.
func TestHouseholdQuestCreatorLeaves(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	carolID, carolToken := register(t, h, "carol")
	lists, _ := householdWithCarol(t, h, bobToken)
	household := lists[:len(lists)-len("/shopping-lists")]
	board := household + "/quests"
	rec := doToken(t, h, http.MethodPost, board, carolToken, map[string]any{"title": "Water the plants"})
	questID := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, board, bobToken, map[string]any{"title": "Fix the shelf"})
	heldID := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, board+"/"+heldID+"/take", carolToken, nil)
	expectStatus(t, "carol pulls", rec.Code, http.StatusNoContent)

	rec = doToken(t, h, http.MethodDelete, household+"/members/"+carolID, carolToken, nil)
	expectStatus(t, "carol leaves", rec.Code, http.StatusNoContent)

	for _, q := range householdQuests(t, h, board, bobToken) {
		switch {
		case q.ID == questID && q.CreatedBy != "former-member":
			t.Errorf("carol's quest after she left: created by %s, want former-member", q.CreatedBy)
		case q.ID == heldID && q.AssigneeID != nil:
			t.Errorf("quest carol held after she left: %+v, want it in the backlog", q)
		}
	}
}

// H2, H3: members pull quests, the owner pushes them, the holder gives them
// back; a held quest is part of the holder's personal backlog and Today.
func TestHouseholdQuestHolders(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-14")
	bobID, bobToken := register(t, h, "bob")
	carolID, carolToken := register(t, h, "carol")
	daveID, _ := register(t, h, "dave")
	lists, _ := householdWithCarol(t, h, bobToken)
	board := lists[:len(lists)-len("/shopping-lists")] + "/quests"
	rec := doToken(t, h, http.MethodPost, board, bobToken, map[string]any{"title": "Take out the trash", "points": 2})
	questID := decodeID(t, rec.Body.Bytes())
	quest := board + "/" + questID

	rec = doToken(t, h, http.MethodPost, quest+"/take", carolToken, nil)
	expectStatus(t, "carol pulls", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPost, quest+"/take", bobToken, nil)
	expectStatus(t, "bob pulls a held quest", rec.Code, http.StatusConflict)

	// The held quest is carol's to put on Today, and it counts there.
	rec = doToken(t, h, http.MethodGet, "/me/tasks/"+questID, carolToken, nil)
	expectStatus(t, "carol reads her held quest", rec.Code, http.StatusOK)
	rec = doToken(t, h, http.MethodPut, "/me/today/"+questID+"?date=2026-12-14", carolToken, nil)
	expectStatus(t, "carol puts it on Today", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, "/me/tasks/"+questID+"?date=2026-12-14", carolToken, map[string]any{"title": "x"})
	expectStatus(t, "carol edits through the personal path", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodDelete, "/me/tasks/"+questID, carolToken, nil)
	expectStatus(t, "carol deletes through the personal path", rec.Code, http.StatusNotFound)

	rec = doToken(t, h, http.MethodPut, quest+"/assignee", carolToken, map[string]any{"user_id": carolID})
	expectStatus(t, "member pushes", rec.Code, http.StatusForbidden)
	rec = doToken(t, h, http.MethodPut, quest+"/assignee", bobToken, map[string]any{"user_id": daveID})
	expectStatus(t, "owner pushes to an outsider", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodPut, quest+"/assignee", bobToken, map[string]any{"user_id": bobID})
	expectStatus(t, "owner takes it over", rec.Code, http.StatusNoContent)

	// Carol lost it, also from her Today.
	rec = doToken(t, h, http.MethodGet, "/me/tasks/"+questID, carolToken, nil)
	expectStatus(t, "carol after the push", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodGet, "/me/today?date=2026-12-14", carolToken, nil)
	if body := rec.Body.String(); strings.Contains(body, questID) {
		t.Errorf("carol's Today still holds the quest: %s", body)
	}

	rec = doToken(t, h, http.MethodPost, quest+"/give-back", carolToken, nil)
	expectStatus(t, "carol gives back bob's quest", rec.Code, http.StatusForbidden)
	rec = doToken(t, h, http.MethodPost, quest+"/give-back", bobToken, nil)
	expectStatus(t, "bob rejects", rec.Code, http.StatusNoContent)
	if q := householdQuests(t, h, board, bobToken); len(q) != 1 || q[0].AssigneeID != nil {
		t.Errorf("board after give-back: %+v, want the quest in the backlog", q)
	}
}

// completeQuest checks off a held quest through the personal path and
// returns whether it waits for confirmation.
func completeQuest(t *testing.T, h http.Handler, token, questID string) bool {
	t.Helper()
	rec := doToken(t, h, http.MethodPost, "/me/tasks/"+questID+"/complete", token, nil)
	expectStatus(t, "complete "+questID, rec.Code, http.StatusOK)
	var out struct {
		AwaitingConfirmation bool `json:"awaiting_confirmation"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return out.AwaitingConfirmation
}

// H5, H6: the holder reports a quest done, another member with the right
// confirms it; without such a member it counts as confirmed at once.
func TestHouseholdQuestConfirmation(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-14")
	bobID, bobToken := register(t, h, "bob")
	carolID, carolToken := register(t, h, "carol")
	lists, _ := householdWithCarol(t, h, bobToken)
	household := lists[:len(lists)-len("/shopping-lists")]
	board := household + "/quests"
	add := func(title string) string {
		rec := doToken(t, h, http.MethodPost, board, carolToken, map[string]any{"title": title})
		id := decodeID(t, rec.Body.Bytes())
		rec = doToken(t, h, http.MethodPost, board+"/"+id+"/take", carolToken, nil)
		expectStatus(t, "carol pulls "+title, rec.Code, http.StatusNoContent)
		return id
	}

	questID := add("Mop the floor")
	if !completeQuest(t, h, carolToken, questID) {
		t.Fatal("carol's report does not wait for confirmation")
	}
	quest := board + "/" + questID
	rec := doToken(t, h, http.MethodPatch, quest+"?date=2026-12-14", carolToken, map[string]any{"points": 13})
	expectStatus(t, "creator edits while reported", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPost, quest+"/take", bobToken, nil)
	expectStatus(t, "bob pulls a reported quest", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPost, quest+"/confirm", carolToken, nil)
	expectStatus(t, "carol confirms her own quest", rec.Code, http.StatusForbidden)

	// The holder may take the report back and send it again.
	rec = doToken(t, h, http.MethodPost, "/me/tasks/"+questID+"/reopen?date=2026-12-14", carolToken, nil)
	expectStatus(t, "carol withdraws", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPost, quest+"/confirm", bobToken, nil)
	expectStatus(t, "bob confirms an unreported quest", rec.Code, http.StatusConflict)
	completeQuest(t, h, carolToken, questID)

	rec = doToken(t, h, http.MethodPost, quest+"/confirm", bobToken, nil)
	expectStatus(t, "bob confirms", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodGet, quest, bobToken, nil)
	var got taskResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.DoneAt == nil {
		t.Fatalf("confirmed quest: %s, want done", rec.Body)
	}
	rec = doToken(t, h, http.MethodPost, "/me/tasks/"+questID+"/reopen?date=2026-12-14", carolToken, nil)
	expectStatus(t, "carol reopens a confirmed quest", rec.Code, http.StatusConflict)

	// Without the right, bob cannot confirm, and carol has nobody left.
	rights := household + "/members/" + carolID + "/confirm-right"
	rec = doToken(t, h, http.MethodPut, rights, carolToken, map[string]any{"allowed": false})
	expectStatus(t, "member revokes", rec.Code, http.StatusForbidden)
	bobRights := household + "/members/" + bobID + "/confirm-right"
	rec = doToken(t, h, http.MethodPut, bobRights, bobToken, map[string]any{"allowed": false})
	expectStatus(t, "owner revokes his own right", rec.Code, http.StatusNoContent)
	if completeQuest(t, h, carolToken, add("Dust the shelves")) {
		t.Error("with nobody to confirm, carol's quest still waits")
	}
}
