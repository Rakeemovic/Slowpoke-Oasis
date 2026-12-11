package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// B4-B6: the preview books the shopper's cart per ledger, category and
// spontaneous flag and spreads a single receipt's difference.
func TestCheckoutPreview(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	_, carolToken := register(t, h, "carol")
	rec := doToken(t, h, http.MethodGet, "/me", bobToken, nil)
	personalLedger := decodeField(t, rec.Body.Bytes(), "personal_ledger_id")
	rec = doToken(t, h, http.MethodPost, "/households", bobToken, map[string]any{"name": "Flat"})
	householdID, householdLedger := decodeID(t, rec.Body.Bytes()), decodeField(t, rec.Body.Bytes(), "ledger_id")
	rec = doToken(t, h, http.MethodPost, "/households/"+householdID+"/members", bobToken, map[string]any{"username": "carol"})
	expectStatus(t, "add carol", rec.Code, http.StatusNoContent)
	flatCats, myCats := listCategoriesOf(t, h, bobToken, householdLedger), listCategoriesOf(t, h, bobToken, personalLedger)

	sharedLists := "/households/" + householdID + "/shopping-lists"
	sharedID := shoppingLists(t, h, sharedLists, bobToken)[0].ID
	shared := sharedLists + "/" + sharedID + "/items"
	personalID := shoppingLists(t, h, "/me/shopping-lists", bobToken)[0].ID
	personal := "/me/shopping-lists/" + personalID + "/items"

	preview := func(body map[string]any) *checkoutResponse {
		t.Helper()
		rec := doToken(t, h, http.MethodPost, "/me/shopping-trip/preview", bobToken, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("preview %v: status %d, body %s", body, rec.Code, rec.Body)
		}
		var out checkoutResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return &out
	}
	expectPreview := func(name string, body map[string]any, status int) {
		t.Helper()
		rec := doToken(t, h, http.MethodPost, "/me/shopping-trip/preview", bobToken, body)
		expectStatus(t, name, rec.Code, status)
	}
	single := map[string]any{"receipt_mode": "single"}

	expectPreview("no trip", single, http.StatusNotFound)
	rice := createArticle(t, h, "/households/"+householdID+"/articles", bobToken, map[string]any{
		"name": "Rice", "dimension": "mass", "category_id": flatCats["Groceries"].ID,
		"product": map[string]any{"package_amount": 500, "price_cents": 120},
	})
	riceItem := addShoppingItem(t, h, shared, bobToken, map[string]any{"article_id": rice, "packages": 2})
	candles := addShoppingItem(t, h, shared, bobToken, map[string]any{"free_text": "Candles"})
	beer := addShoppingItem(t, h, shared, bobToken, map[string]any{"free_text": "Beer"})
	addShoppingItem(t, h, personal, bobToken, map[string]any{"free_text": "Stays open"})
	startTrip(t, h, bobToken, sharedID, personalID)
	startTrip(t, h, carolToken, sharedID)
	expectPreview("empty cart", single, http.StatusConflict)

	// Added while shopping: spontaneous by default (B2).
	pen := addShoppingItem(t, h, personal, bobToken, map[string]any{"free_text": "Pen"})
	for item, path := range map[string]string{riceItem: shared, candles: shared, pen: personal} {
		rec := doToken(t, h, http.MethodPatch, path+"/"+item, bobToken, map[string]any{"state": "in_cart"})
		expectStatus(t, "into the cart", rec.Code, http.StatusNoContent)
	}
	// Carol's cart is hers.
	rec = doToken(t, h, http.MethodPatch, shared+"/"+beer, carolToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "carol's cart", rec.Code, http.StatusNoContent)

	expectPreview("free text without price", single, http.StatusBadRequest)
	corrections := func(candlesCategory string) []map[string]any {
		return []map[string]any{
			{"item_id": candles, "paid_cents": 300, "category_id": candlesCategory},
			{"item_id": pen, "paid_cents": 150, "category_id": myCats["Leisure"].ID},
		}
	}
	expectPreview("category of another ledger", map[string]any{"receipt_mode": "single",
		"items": corrections(myCats["Household"].ID)}, http.StatusBadRequest)
	expectPreview("item not in the cart", map[string]any{"receipt_mode": "single",
		"items": []map[string]any{{"item_id": beer, "paid_cents": 100}}}, http.StatusBadRequest)

	out := preview(map[string]any{"receipt_mode": "single", "items": corrections(flatCats["Household"].ID),
		"receipts": []map[string]any{{"total_cents": 600}}})
	if len(out.Items) != 3 || out.Items[0].EstimateCents == nil || *out.Items[0].EstimateCents != 240 || out.TotalCents != 690 {
		t.Fatalf("items: %+v, total %d", out.Items, out.TotalCents)
	}
	// −90 over the ledgers: household 540 → −70, personal 150 → −20 (larger
	// remainder); in the household 240/300 → −31/−39.
	r := out.Receipts[0]
	if r.DifferenceCents != -90 || len(r.Ledgers) != 2 || r.Ledgers[0] != (ledgerAmountJSON{householdLedger, -70}) {
		t.Errorf("receipt: %+v", r)
	}
	want := []checkoutBookingResponse{
		{householdLedger, flatCats["Groceries"].ID, false, 240, -31, 209},
		{householdLedger, flatCats["Household"].ID, false, 300, -39, 261},
		{personalLedger, myCats["Leisure"].ID, true, 150, -20, 130},
	}
	if len(out.Bookings) != len(want) {
		t.Fatalf("bookings: %+v", out.Bookings)
	}
	for i, b := range want {
		if out.Bookings[i] != b {
			t.Errorf("booking %d: %+v, want %+v", i, out.Bookings[i], b)
		}
	}

	expectPreview("zero total", map[string]any{"receipt_mode": "split", "items": corrections(flatCats["Household"].ID),
		"receipts": []map[string]any{{"ledger_id": personalLedger, "total_cents": 0, "category_id": myCats["Leisure"].ID}}},
		http.StatusBadRequest)
	expectPreview("difference empties a booking", map[string]any{"receipt_mode": "split",
		"items": corrections(flatCats["Household"].ID), "receipts": []map[string]any{
			{"ledger_id": householdLedger, "total_cents": 240, "category_id": flatCats["Household"].ID}}},
		http.StatusUnprocessableEntity)

	// Nothing was stored: the items stay in the cart.
	if items := shoppingItems(t, h, personal, bobToken); items[1].State != "in_cart" {
		t.Errorf("after preview: %+v", items)
	}
}
