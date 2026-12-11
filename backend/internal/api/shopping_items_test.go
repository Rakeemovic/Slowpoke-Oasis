package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// shoppingItems reads the items at base and fails the test on an error.
func shoppingItems(t *testing.T, h http.Handler, base, token string) []shoppingItemResponse {
	t.Helper()
	rec := doToken(t, h, http.MethodGet, base, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d, body %s", base, rec.Code, rec.Body)
	}
	var items []shoppingItemResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return items
}

// addShoppingItem adds an item at base and returns its ID.
func addShoppingItem(t *testing.T, h http.Handler, base, token string, body map[string]any) string {
	t.Helper()
	rec := doToken(t, h, http.MethodPost, base, token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add %v: status %d, body %s", body, rec.Code, rec.Body)
	}
	return decodeID(t, rec.Body.Bytes())
}

// S7, S5: free-text items, their limits and archived lists.
func TestShoppingItemRules(t *testing.T) {
	h := newTestHandler(t)
	bobID, token := register(t, h, "bob")
	listID := shoppingLists(t, h, "/me/shopping-lists", token)[0].ID
	base := "/me/shopping-lists/" + listID + "/items"

	milkID := addShoppingItem(t, h, base, token, map[string]any{"free_text": " Milk ", "quantity_note": "2 l", "aisle": "dairy"})
	for name, body := range map[string]map[string]any{
		"blank text":     {"free_text": " "},
		"long text":      {"free_text": strings.Repeat("a", 101)},
		"long note":      {"free_text": "Eggs", "quantity_note": strings.Repeat("x", 31)},
		"unknown aisle":  {"free_text": "Eggs", "aisle": "garden"},
		"no text at all": {"quantity_note": "3"},
	} {
		rec := doToken(t, h, http.MethodPost, base, token, body)
		expectStatus(t, name, rec.Code, http.StatusBadRequest)
	}

	items := shoppingItems(t, h, base, token)
	if len(items) != 1 || *items[0].FreeText != "Milk" || *items[0].QuantityNote != "2 l" ||
		*items[0].Aisle != "dairy" || items[0].State != "open" || items[0].AddedBy != bobID {
		t.Fatalf("items: %+v, want open Milk (2 l, dairy) by bob", items)
	}

	// An empty note or aisle removes it.
	rec := doToken(t, h, http.MethodPatch, base+"/"+milkID, token, map[string]any{"free_text": "Oat milk", "quantity_note": "", "aisle": ""})
	expectStatus(t, "edit", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, base+"/"+milkID, token, map[string]any{"state": "bought"})
	expectStatus(t, "unknown state", rec.Code, http.StatusBadRequest)
	items = shoppingItems(t, h, base, token)
	if *items[0].FreeText != "Oat milk" || items[0].QuantityNote != nil || items[0].Aisle != nil {
		t.Errorf("after the edit: %+v, want Oat milk without note and aisle", items[0])
	}

	// An archived list is read-only.
	otherID := createShoppingList(t, h, "/me/shopping-lists", token, "Party")
	other := "/me/shopping-lists/" + otherID + "/items"
	chipsID := addShoppingItem(t, h, other, token, map[string]any{"free_text": "Chips"})
	rec = doToken(t, h, http.MethodPatch, "/me/shopping-lists/"+otherID, token, map[string]any{"archived": true})
	expectStatus(t, "archive", rec.Code, http.StatusNoContent)
	if len(shoppingItems(t, h, other, token)) != 1 {
		t.Error("an archived list still shows its items")
	}
	rec = doToken(t, h, http.MethodPost, other, token, map[string]any{"free_text": "Dip"})
	expectStatus(t, "add to an archived list", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPatch, other+"/"+chipsID, token, map[string]any{"state": "unavailable"})
	expectStatus(t, "change on an archived list", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodDelete, other+"/"+chipsID, token, nil)
	expectStatus(t, "delete on an archived list", rec.Code, http.StatusConflict)

	// An item belongs to its list.
	rec = doToken(t, h, http.MethodDelete, base+"/"+chipsID, token, nil)
	expectStatus(t, "item of another list", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodDelete, base+"/"+milkID, token, nil)
	expectStatus(t, "delete", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodDelete, base+"/"+milkID, token, nil)
	expectStatus(t, "delete again", rec.Code, http.StatusNotFound)
}

// S7: at most 300 items per list.
func TestShoppingItemLimit(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	base := "/me/shopping-lists/" + shoppingLists(t, h, "/me/shopping-lists", token)[0].ID + "/items"
	for i := 1; i <= 300; i++ {
		addShoppingItem(t, h, base, token, map[string]any{"free_text": fmt.Sprintf("Item %d", i)})
	}
	rec := doToken(t, h, http.MethodPost, base, token, map[string]any{"free_text": "One too many"})
	expectStatus(t, "301st item", rec.Code, http.StatusConflict)
}

// S11, S2: the cart in a household, and members who leave.
func TestShoppingItemCart(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	carolID, carolToken := register(t, h, "carol")
	_, daveToken := register(t, h, "dave")

	rec := doToken(t, h, http.MethodPost, "/households", bobToken, map[string]any{"name": "Flat"})
	householdID := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, "/households/"+householdID+"/members", bobToken, map[string]any{"username": "carol"})
	expectStatus(t, "add carol", rec.Code, http.StatusNoContent)
	lists := "/households/" + householdID + "/shopping-lists"
	listID := shoppingLists(t, h, lists, bobToken)[0].ID
	base := lists + "/" + listID + "/items"

	breadID := addShoppingItem(t, h, base, carolToken, map[string]any{"free_text": "Bread"})
	eggsID := addShoppingItem(t, h, base, carolToken, map[string]any{"free_text": "Eggs"})

	rec = doToken(t, h, http.MethodPatch, base+"/"+breadID, bobToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "in the cart without a trip", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPatch, base+"/"+breadID, bobToken, map[string]any{"state": "unavailable"})
	expectStatus(t, "unavailable without a trip", rec.Code, http.StatusNoContent)
	startTrip(t, h, bobToken, listID)
	startTrip(t, h, carolToken, listID)
	rec = doToken(t, h, http.MethodPatch, base+"/"+breadID, bobToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "bob takes the bread", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, base+"/"+breadID, carolToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "carol takes bob's bread", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPatch, base+"/"+breadID, carolToken, map[string]any{"state": "open"})
	expectStatus(t, "carol resets bob's bread", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, base+"/"+eggsID, carolToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "carol takes the eggs", rec.Code, http.StatusNoContent)

	items := shoppingItems(t, h, base, bobToken)
	if items[0].State != "open" || items[0].InCartBy != nil || items[1].State != "in_cart" || *items[1].InCartBy != carolID {
		t.Fatalf("items: %+v, want bread open and eggs in carol's cart", items)
	}

	rec = doToken(t, h, http.MethodGet, base, daveToken, nil)
	expectStatus(t, "outsider reads", rec.Code, http.StatusNotFound)

	// Carol leaves: her items stay under the placeholder, her cart empties.
	rec = doToken(t, h, http.MethodDelete, "/households/"+householdID+"/members/"+carolID, bobToken, nil)
	expectStatus(t, "remove carol", rec.Code, http.StatusNoContent)
	for _, it := range shoppingItems(t, h, base, bobToken) {
		if it.AddedBy != "former-member" || it.State != "open" || it.InCartBy != nil {
			t.Errorf("after carol left: %+v, want open and added by the placeholder", it)
		}
	}

	// Bob deletes his account with items on his personal and the household list
	// (the household goes with him, as he is the last member).
	personal := "/me/shopping-lists/" + shoppingLists(t, h, "/me/shopping-lists", bobToken)[0].ID + "/items"
	addShoppingItem(t, h, personal, bobToken, map[string]any{"free_text": "Coffee"})
	addShoppingItem(t, h, base, bobToken, map[string]any{"free_text": "Tea"})
	rec = doToken(t, h, http.MethodDelete, "/auth/account", bobToken, map[string]any{"password": "correct horse battery"})
	expectStatus(t, "bob deletes his account", rec.Code, http.StatusNoContent)
}

// S8, S9, S12: article items over the API, moved into the personal list and
// copied into the personal catalog; another household answers 404.
func TestShoppingArticleItemsMoveAndCopy(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	_, otherToken := register(t, h, "dave")
	household := func(token string) string {
		rec := doToken(t, h, http.MethodPost, "/households", token, map[string]any{"name": "Flat"})
		return decodeID(t, rec.Body.Bytes())
	}
	home, otherHousehold := "/households/"+household(token), household(otherToken)
	shared := shoppingLists(t, h, home+"/shopping-lists", token)[0].ID
	mine := shoppingLists(t, h, "/me/shopping-lists", token)[0].ID

	rice := createArticle(t, h, home+"/articles", token, map[string]any{"name": "Rice", "dimension": "mass", "aisle": "pantry_goods"})
	base := home + "/shopping-lists/" + shared + "/items"
	item := addShoppingItem(t, h, base, token, map[string]any{"article_id": rice, "amount": 300})
	rec := doToken(t, h, http.MethodPost, base, token, map[string]any{"article_id": rice, "amount": 200})
	expectStatus(t, "add again", rec.Code, http.StatusOK)
	rec = doToken(t, h, http.MethodPost, base, token, map[string]any{"article_id": rice, "free_text": "Rice"})
	expectStatus(t, "article with text", rec.Code, http.StatusBadRequest)
	items := shoppingItems(t, h, base, token)
	if len(items) != 1 || items[0].FreeText != nil || *items[0].ArticleName != "Rice" || *items[0].AmountNeeded != 500 || len(items[0].Sources) != 1 {
		t.Fatalf("items: %+v, want rice with 500 g", items)
	}
	if *items[0].ArticleDimension != "mass" || *items[0].ArticleAisle != "pantry_goods" || items[0].Aisle != nil {
		t.Errorf("article fields: %+v, want mass and the article's aisle beside the item's", items[0])
	}

	move := base + "/" + item + "/move"
	rec = doToken(t, h, http.MethodPost, move, token, map[string]any{"household_id": otherHousehold, "list_id": mine})
	expectStatus(t, "move into another household", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodPost, move, token, map[string]any{"list_id": mine})
	expectStatus(t, "move", rec.Code, http.StatusOK)
	if moved := shoppingItems(t, h, "/me/shopping-lists/"+mine+"/items", token); len(moved) != 1 || *moved[0].AmountNeeded != 500 {
		t.Errorf("personal list: %+v", moved)
	}

	copyURL := home + "/articles/" + rice + "/copy"
	rec = doToken(t, h, http.MethodPost, copyURL, token, map[string]any{})
	expectStatus(t, "copy to an existing name", rec.Code, http.StatusOK)
	tea := createArticle(t, h, home+"/articles", token, map[string]any{"name": "Tea", "dimension": "count"})
	rec = doToken(t, h, http.MethodPost, home+"/articles/"+tea+"/copy", token, map[string]any{})
	expectStatus(t, "copy", rec.Code, http.StatusCreated)
}
