package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// startTrip starts a shopping trip with the given lists and fails the test on
// an error.
func startTrip(t *testing.T, h http.Handler, token string, listIDs ...string) {
	t.Helper()
	rec := doToken(t, h, http.MethodPost, "/me/shopping-trip", token, map[string]any{"list_ids": listIDs})
	if rec.Code != http.StatusCreated {
		t.Fatalf("start trip: status %d, body %s", rec.Code, rec.Body)
	}
}

// openTrip reads the user's open trip and fails the test on an error.
func openTrip(t *testing.T, h http.Handler, token string) shoppingTripResponse {
	t.Helper()
	rec := doToken(t, h, http.MethodGet, "/me/shopping-trip", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET trip: status %d, body %s", rec.Code, rec.Body)
	}
	var trip shoppingTripResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &trip); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return trip
}

// householdWithCarol creates bob's household with carol as a member and
// returns its lists path and default list ID.
func householdWithCarol(t *testing.T, h http.Handler, bobToken string) (string, string) {
	t.Helper()
	rec := doToken(t, h, http.MethodPost, "/households", bobToken, map[string]any{"name": "Flat"})
	householdID := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, "/households/"+householdID+"/members", bobToken, map[string]any{"username": "carol"})
	expectStatus(t, "add carol", rec.Code, http.StatusNoContent)
	lists := "/households/" + householdID + "/shopping-lists"
	return lists, shoppingLists(t, h, lists, bobToken)[0].ID
}

// B1-B3: starting, reading and cancelling a trip.
func TestShoppingTrip(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	_, carolToken := register(t, h, "carol")
	_, daveToken := register(t, h, "dave")
	lists, sharedID := householdWithCarol(t, h, bobToken)
	shared := lists + "/" + sharedID + "/items"
	personalID := shoppingLists(t, h, "/me/shopping-lists", bobToken)[0].ID
	personal := "/me/shopping-lists/" + personalID + "/items"
	partyID := createShoppingList(t, h, "/me/shopping-lists", bobToken, "Party")
	daveListID := shoppingLists(t, h, "/me/shopping-lists", daveToken)[0].ID

	rec := doToken(t, h, http.MethodGet, "/me/shopping-trip", bobToken, nil)
	expectStatus(t, "no trip yet", rec.Code, http.StatusNotFound)

	// Archived lists cannot be shopped.
	rec = doToken(t, h, http.MethodPatch, "/me/shopping-lists/"+partyID, bobToken, map[string]any{"archived": true})
	expectStatus(t, "archive party", rec.Code, http.StatusNoContent)
	for _, c := range []struct {
		what  string
		lists []string
		want  int
	}{
		{"no lists", nil, http.StatusBadRequest},
		{"foreign list", []string{personalID, daveListID}, http.StatusNotFound},
		{"archived list", []string{partyID}, http.StatusConflict},
	} {
		rec = doToken(t, h, http.MethodPost, "/me/shopping-trip", bobToken, map[string]any{"list_ids": c.lists})
		expectStatus(t, c.what, rec.Code, c.want)
	}

	// Items from before the trip are not spontaneous.
	breadID := addShoppingItem(t, h, shared, carolToken, map[string]any{"free_text": "Bread"})
	startTrip(t, h, bobToken, personalID, sharedID, sharedID)
	rec = doToken(t, h, http.MethodPost, "/me/shopping-trip", bobToken, map[string]any{"list_ids": []string{personalID}})
	expectStatus(t, "second open trip", rec.Code, http.StatusConflict)

	trip := openTrip(t, h, bobToken)
	if len(trip.Lists) != 2 || trip.Lists[0].ID != sharedID || trip.Lists[0].HouseholdID == nil ||
		trip.Lists[1].ID != personalID || trip.Lists[1].HouseholdID != nil {
		t.Fatalf("trip lists: %+v, want the household list, then the personal one", trip.Lists)
	}

	// B2: only the shopper's own additions to trip lists are marked.
	addShoppingItem(t, h, shared, bobToken, map[string]any{"free_text": "Chocolate"})
	addShoppingItem(t, h, shared, carolToken, map[string]any{"free_text": "Milk"})
	coffeeID := addShoppingItem(t, h, personal, bobToken, map[string]any{"free_text": "Coffee"})
	marked := map[string]bool{}
	for _, it := range append(shoppingItems(t, h, shared, bobToken), shoppingItems(t, h, personal, bobToken)...) {
		marked[*it.FreeText] = it.AddedDuringTrip
	}
	if marked["Bread"] || !marked["Chocolate"] || marked["Milk"] || !marked["Coffee"] {
		t.Errorf("added during the trip: %v, want only Chocolate and Coffee", marked)
	}

	rec = doToken(t, h, http.MethodPatch, shared+"/"+breadID, bobToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "bread into the cart", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, personal+"/"+coffeeID, bobToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "coffee into the cart", rec.Code, http.StatusNoContent)

	// B3: cancelling empties the cart and drops the marks.
	rec = doToken(t, h, http.MethodDelete, "/me/shopping-trip", bobToken, nil)
	expectStatus(t, "cancel", rec.Code, http.StatusNoContent)
	for _, it := range append(shoppingItems(t, h, shared, bobToken), shoppingItems(t, h, personal, bobToken)...) {
		if it.State != "open" || it.AddedDuringTrip {
			t.Errorf("after cancelling: %+v, want open and unmarked", it)
		}
	}
	rec = doToken(t, h, http.MethodDelete, "/me/shopping-trip", bobToken, nil)
	expectStatus(t, "cancel again", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodPatch, personal+"/"+coffeeID, bobToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "cart after cancelling", rec.Code, http.StatusConflict)
}

// A member who leaves a household stops shopping its lists; deleting an
// account with an open trip works.
func TestShoppingTripMemberLeaves(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	carolID, carolToken := register(t, h, "carol")
	lists, sharedID := householdWithCarol(t, h, bobToken)
	household := strings.TrimSuffix(lists, "/shopping-lists")
	carolListID := shoppingLists(t, h, "/me/shopping-lists", carolToken)[0].ID

	startTrip(t, h, carolToken, sharedID, carolListID)
	startTrip(t, h, bobToken, sharedID)
	rec := doToken(t, h, http.MethodDelete, household+"/members/"+carolID, bobToken, nil)
	expectStatus(t, "remove carol", rec.Code, http.StatusNoContent)
	if trip := openTrip(t, h, carolToken); len(trip.Lists) != 1 || trip.Lists[0].ID != carolListID {
		t.Errorf("carol's trip after leaving: %+v, want only her own list", trip.Lists)
	}

	rec = doToken(t, h, http.MethodDelete, "/auth/account", bobToken, map[string]any{"password": "correct horse battery"})
	expectStatus(t, "bob deletes his account during a trip", rec.Code, http.StatusNoContent)
}
