package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func decodeShoppingLists(t *testing.T, body []byte) []shoppingListResponse {
	t.Helper()
	var lists []shoppingListResponse
	if err := json.Unmarshal(body, &lists); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return lists
}

// shoppingLists reads the lists at base and fails the test on an error.
func shoppingLists(t *testing.T, h http.Handler, base, token string) []shoppingListResponse {
	t.Helper()
	rec := doToken(t, h, http.MethodGet, base, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d, body %s", base, rec.Code, rec.Body)
	}
	return decodeShoppingLists(t, rec.Body.Bytes())
}

// createShoppingList adds a list at base and returns its ID.
func createShoppingList(t *testing.T, h http.Handler, base, token, name string) string {
	t.Helper()
	rec := doToken(t, h, http.MethodPost, base, token, map[string]any{"name": name})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %q: status %d, body %s", name, rec.Code, rec.Body)
	}
	return decodeID(t, rec.Body.Bytes())
}

func expectStatus(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s: status %d, want %d", what, got, want)
	}
}

// S5, S6: names, the default list and archiving.
func TestShoppingListRules(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	base := "/me/shopping-lists"

	lists := shoppingLists(t, h, base, token)
	if len(lists) != 1 || lists[0].Name != "Shopping" || !lists[0].IsDefault {
		t.Fatalf("first read: %+v, want the default list Shopping", lists)
	}
	defaultID := lists[0].ID

	marketID := createShoppingList(t, h, base, token, "  Market  ")
	rec := doToken(t, h, http.MethodPost, base, token, map[string]any{"name": "market"})
	expectStatus(t, "name used, other case", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPost, base, token, map[string]any{"name": " "})
	expectStatus(t, "blank name", rec.Code, http.StatusBadRequest)

	rec = doToken(t, h, http.MethodPatch, base+"/"+defaultID, token, map[string]any{"archived": true})
	expectStatus(t, "archive the default", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPatch, base+"/"+marketID, token, map[string]any{"is_default": false})
	expectStatus(t, "is_default false", rec.Code, http.StatusBadRequest)

	rec = doToken(t, h, http.MethodPatch, base+"/"+marketID, token, map[string]any{"is_default": true})
	expectStatus(t, "move the default", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, base+"/"+defaultID, token, map[string]any{"archived": true, "name": "Old"})
	expectStatus(t, "rename and archive the old default", rec.Code, http.StatusNoContent)

	lists = shoppingLists(t, h, base, token)
	if len(lists) != 2 || lists[0].ID != marketID || !lists[0].IsDefault ||
		lists[0].Name != "Market" || lists[1].Name != "Old" || !lists[1].Archived {
		t.Errorf("after the changes: %+v, want Market (default) then Old (archived)", lists)
	}

	// An archived list frees its name.
	createShoppingList(t, h, base, token, "Old")
	rec = doToken(t, h, http.MethodPatch, base+"/"+defaultID, token, map[string]any{"archived": false})
	expectStatus(t, "restore while the name is used", rec.Code, http.StatusConflict)
}

// S5: at most 20 active lists, counted again when restoring one.
func TestShoppingListLimit(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	base := "/me/shopping-lists"

	var last string
	for i := 2; i <= 20; i++ { // the default list is the first
		last = createShoppingList(t, h, base, token, fmt.Sprintf("List %d", i))
	}
	rec := doToken(t, h, http.MethodPost, base, token, map[string]any{"name": "One too many"})
	expectStatus(t, "21st active list", rec.Code, http.StatusConflict)

	rec = doToken(t, h, http.MethodPatch, base+"/"+last, token, map[string]any{"archived": true})
	expectStatus(t, "archive one", rec.Code, http.StatusNoContent)
	createShoppingList(t, h, base, token, "Room again")
	rec = doToken(t, h, http.MethodPatch, base+"/"+last, token, map[string]any{"archived": false})
	expectStatus(t, "restore into a full scope", rec.Code, http.StatusConflict)
}

// S1, S2: household lists are shared by the members; other scopes stay apart.
func TestShoppingListScopes(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	_, carolToken := register(t, h, "carol")
	_, daveToken := register(t, h, "dave")

	rec := doToken(t, h, http.MethodPost, "/households", bobToken, map[string]any{"name": "Flat"})
	householdID := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, "/households/"+householdID+"/members", bobToken, map[string]any{"username": "carol"})
	expectStatus(t, "add carol", rec.Code, http.StatusNoContent)
	shared := "/households/" + householdID + "/shopping-lists"

	// A member who is not the owner creates; the owner sees it.
	marketID := createShoppingList(t, h, shared, carolToken, "Market")
	if lists := shoppingLists(t, h, shared, bobToken); len(lists) != 2 {
		t.Errorf("bob sees %d household lists, want 2", len(lists))
	}
	rec = doToken(t, h, http.MethodPatch, shared+"/"+marketID, bobToken, map[string]any{"name": "Weekly market"})
	expectStatus(t, "owner renames a member's list", rec.Code, http.StatusNoContent)

	// Personal lists are separate from the household's.
	if lists := shoppingLists(t, h, "/me/shopping-lists", bobToken); len(lists) != 1 {
		t.Errorf("bob's personal lists: %+v, want only his default", lists)
	}
	rec = doToken(t, h, http.MethodPatch, "/me/shopping-lists/"+marketID, bobToken, map[string]any{"name": "Mine"})
	expectStatus(t, "household list through the personal path", rec.Code, http.StatusNotFound)

	// Outsiders get 404, as if the household did not exist.
	rec = doToken(t, h, http.MethodGet, shared, daveToken, nil)
	expectStatus(t, "dave reads", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodPost, shared, daveToken, map[string]any{"name": "Sneaky"})
	expectStatus(t, "dave creates", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodPatch, shared+"/"+marketID, daveToken, map[string]any{"name": "Sneaky"})
	expectStatus(t, "dave renames", rec.Code, http.StatusNotFound)
}
