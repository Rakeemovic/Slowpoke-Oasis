package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// checkoutScene is bob's trip over the household "Flat" (carol is a member)
// and his personal list: in his cart are rice (household article, 2 × 1,20 €,
// Groceries), candles (household free text) and a pen (personal free text,
// added while shopping). Carol has beer in her cart; soap is unavailable.
type checkoutScene struct {
	h                                     http.Handler
	bobToken                              string
	personalLedger, householdLedger       string
	flatCats, myCats                      map[string]categoryResponse
	shared, personal                      string // items paths
	riceArticle, householdID              string
	rice, candles, pen, beer, soap, stays string
}

func newCheckoutScene(t *testing.T) *checkoutScene {
	t.Helper()
	h := newTestHandler(t)
	sc := &checkoutScene{h: h}
	_, sc.bobToken = register(t, h, "bob")
	_, carolToken := register(t, h, "carol")
	bob := sc.bobToken
	rec := doToken(t, h, http.MethodGet, "/me", bob, nil)
	sc.personalLedger = decodeField(t, rec.Body.Bytes(), "personal_ledger_id")
	rec = doToken(t, h, http.MethodPost, "/households", bob, map[string]any{"name": "Flat"})
	sc.householdID, sc.householdLedger = decodeID(t, rec.Body.Bytes()), decodeField(t, rec.Body.Bytes(), "ledger_id")
	rec = doToken(t, h, http.MethodPost, "/households/"+sc.householdID+"/members", bob, map[string]any{"username": "carol"})
	expectStatus(t, "add carol", rec.Code, http.StatusNoContent)
	sc.flatCats, sc.myCats = listCategoriesOf(t, h, bob, sc.householdLedger), listCategoriesOf(t, h, bob, sc.personalLedger)

	sharedLists := "/households/" + sc.householdID + "/shopping-lists"
	sharedID := shoppingLists(t, h, sharedLists, bob)[0].ID
	sc.shared = sharedLists + "/" + sharedID + "/items"
	personalID := shoppingLists(t, h, "/me/shopping-lists", bob)[0].ID
	sc.personal = "/me/shopping-lists/" + personalID + "/items"

	sc.riceArticle = createArticle(t, h, "/households/"+sc.householdID+"/articles", bob, map[string]any{
		"name": "Rice", "dimension": "mass", "category_id": sc.flatCats["Groceries"].ID,
		"product": map[string]any{"package_amount": 500, "price_cents": 120},
	})
	sc.rice = addShoppingItem(t, h, sc.shared, bob, map[string]any{"article_id": sc.riceArticle, "packages": 2})
	sc.candles = addShoppingItem(t, h, sc.shared, bob, map[string]any{"free_text": "Candles", "aisle": "household"})
	sc.beer = addShoppingItem(t, h, sc.shared, bob, map[string]any{"free_text": "Beer"})
	sc.soap = addShoppingItem(t, h, sc.shared, bob, map[string]any{"free_text": "Soap"})
	sc.stays = addShoppingItem(t, h, sc.personal, bob, map[string]any{"free_text": "Stays open"})
	sc.expectPreview(t, "no trip", map[string]any{"receipt_mode": "single"}, http.StatusNotFound)
	startTrip(t, h, bob, sharedID, personalID)
	startTrip(t, h, carolToken, sharedID)
	sc.expectPreview(t, "empty cart", map[string]any{"receipt_mode": "single"}, http.StatusConflict)

	// Added while shopping: spontaneous by default (B2).
	sc.pen = addShoppingItem(t, h, sc.personal, bob, map[string]any{"free_text": "Pen"})
	for item, path := range map[string]string{sc.rice: sc.shared, sc.candles: sc.shared, sc.pen: sc.personal} {
		rec := doToken(t, h, http.MethodPatch, path+"/"+item, bob, map[string]any{"state": "in_cart"})
		expectStatus(t, "into the cart", rec.Code, http.StatusNoContent)
	}
	rec = doToken(t, h, http.MethodPatch, sc.shared+"/"+sc.beer, carolToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "carol's cart", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, sc.shared+"/"+sc.soap, bob, map[string]any{"state": "unavailable"})
	expectStatus(t, "soap unavailable", rec.Code, http.StatusNoContent)
	return sc
}

func (sc *checkoutScene) expectPreview(t *testing.T, name string, body map[string]any, status int) {
	t.Helper()
	rec := doToken(t, sc.h, http.MethodPost, "/me/shopping-trip/preview", sc.bobToken, body)
	expectStatus(t, name, rec.Code, status)
}

// corrections price the free-text items and give them categories.
func (sc *checkoutScene) corrections(candlesCategory string) []map[string]any {
	return []map[string]any{
		{"item_id": sc.candles, "paid_cents": 300, "category_id": candlesCategory},
		{"item_id": sc.pen, "paid_cents": 150, "category_id": sc.myCats["Leisure"].ID},
	}
}

// singleReceipt is the checkout with one receipt of 6,00 € for 6,90 € of items.
func (sc *checkoutScene) singleReceipt() map[string]any {
	return map[string]any{"receipt_mode": "single", "items": sc.corrections(sc.flatCats["Household"].ID),
		"receipts": []map[string]any{{"total_cents": 600}}}
}

// −90 over the ledgers: household 540 → −70, personal 150 → −20 (larger
// remainder); in the household 240/300 → −31/−39.
func (sc *checkoutScene) wantBookings() []checkoutBookingResponse {
	return []checkoutBookingResponse{
		{sc.householdLedger, sc.flatCats["Groceries"].ID, false, 240, -31, 209},
		{sc.householdLedger, sc.flatCats["Household"].ID, false, 300, -39, 261},
		{sc.personalLedger, sc.myCats["Leisure"].ID, true, 150, -20, 130},
	}
}

func expectBookings(t *testing.T, got, want []checkoutBookingResponse) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("bookings: %+v, want %+v", got, want)
	}
	for i, b := range want {
		if got[i] != b {
			t.Errorf("booking %d: %+v, want %+v", i, got[i], b)
		}
	}
}

// B4-B6: the preview books the shopper's cart per ledger, category and
// spontaneous flag and spreads a single receipt's difference.
func TestCheckoutPreview(t *testing.T) {
	sc := newCheckoutScene(t)
	single := map[string]any{"receipt_mode": "single"}
	sc.expectPreview(t, "free text without price", single, http.StatusBadRequest)
	sc.expectPreview(t, "category of another ledger", map[string]any{"receipt_mode": "single",
		"items": sc.corrections(sc.myCats["Household"].ID)}, http.StatusBadRequest)
	sc.expectPreview(t, "item not in the cart", map[string]any{"receipt_mode": "single",
		"items": []map[string]any{{"item_id": sc.beer, "paid_cents": 100}}}, http.StatusBadRequest)

	rec := doToken(t, sc.h, http.MethodPost, "/me/shopping-trip/preview", sc.bobToken, sc.singleReceipt())
	expectStatus(t, "preview", rec.Code, http.StatusOK)
	var out checkoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 3 || out.Items[0].EstimateCents == nil || *out.Items[0].EstimateCents != 240 || out.TotalCents != 690 {
		t.Fatalf("items: %+v, total %d", out.Items, out.TotalCents)
	}
	r := out.Receipts[0]
	if r.DifferenceCents != -90 || len(r.Ledgers) != 2 || r.Ledgers[0] != (ledgerAmountJSON{sc.householdLedger, -70}) {
		t.Errorf("receipt: %+v", r)
	}
	expectBookings(t, out.Bookings, sc.wantBookings())

	corrected := sc.corrections(sc.flatCats["Household"].ID)
	sc.expectPreview(t, "zero total", map[string]any{"receipt_mode": "split", "items": corrected,
		"receipts": []map[string]any{{"ledger_id": sc.personalLedger, "total_cents": 0}}}, http.StatusBadRequest)
	sc.expectPreview(t, "difference empties a booking", map[string]any{"receipt_mode": "split", "items": corrected,
		"receipts": []map[string]any{{"ledger_id": sc.householdLedger, "total_cents": 240,
			"category_id": sc.flatCats["Household"].ID}}}, http.StatusUnprocessableEntity)

	// Nothing was stored: the items stay in the cart.
	if items := shoppingItems(t, sc.h, sc.personal, sc.bobToken); items[1].State != "in_cart" {
		t.Errorf("after preview: %+v", items)
	}
}

// B4: the cart lists the defaults, also for free text without price or category.
func TestShoppingCart(t *testing.T) {
	sc := newCheckoutScene(t)
	rec := doToken(t, sc.h, http.MethodGet, "/me/shopping-trip/cart", sc.bobToken, nil)
	expectStatus(t, "cart", rec.Code, http.StatusOK)
	var items []cartItemResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items: %+v", items)
	}
	rice, candles, pen := items[0], items[1], items[2]
	if rice.ItemID != sc.rice || rice.Name != "Rice" || rice.LedgerID != sc.householdLedger || !rice.OneProduct ||
		rice.EstimateCents == nil || *rice.EstimateCents != 240 || rice.CategoryID == nil || rice.Spontaneous {
		t.Errorf("rice: %+v", rice)
	}
	if candles.Name != "Candles" || candles.ArticleID != nil || candles.CategoryID != nil || candles.EstimateCents != nil ||
		candles.OneProduct {
		t.Errorf("candles: %+v", candles)
	}
	if pen.LedgerID != sc.personalLedger || !pen.Spontaneous {
		t.Errorf("pen: %+v", pen)
	}
}

// B8-B12: finishing books the preview's bookings, advances the household's
// part from the personal ledger and takes the bought items off the lists.
func TestFinishShoppingTrip(t *testing.T) {
	sc := newCheckoutScene(t)
	finish := func(body map[string]any) (int, finishResponse) {
		rec := doToken(t, sc.h, http.MethodPost, "/me/shopping-trip/finish?date=2026-12-11", sc.bobToken, body)
		var out finishResponse
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code, out
	}
	body := sc.singleReceipt()
	for name, payments := range map[string][]map[string]any{
		"personal ledger": {{"ledger_id": sc.personalLedger, "mode": "personal"}},
		"unknown mode":    {{"ledger_id": sc.householdLedger, "mode": "carol"}},
		"named twice":     {{"ledger_id": sc.householdLedger, "mode": "personal"}, {"ledger_id": sc.householdLedger, "mode": "personal"}},
		"unknown ledger":  {{"ledger_id": "nope", "mode": "personal"}},
	} {
		body["household_payments"] = payments
		if code, _ := finish(body); code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, code)
		}
	}

	body["household_payments"] = []map[string]any{{"ledger_id": sc.householdLedger, "mode": "personal"}}
	code, out := finish(body)
	if code != http.StatusOK {
		t.Fatalf("finish: status %d", code)
	}
	expectBookings(t, out.Bookings, sc.wantBookings())
	if len(out.TransactionIDs) != 3 || len(out.Advances) != 1 || out.Advances[0].AmountCents != 470 {
		t.Errorf("finished: %+v", out)
	}

	// The household got two expenses and the advance; bob's ledger the pen
	// (spontaneous) and the advance out.
	flat := listTransactionsAs(t, sc.h, sc.bobToken, sc.householdLedger)
	mine := listTransactionsAs(t, sc.h, sc.bobToken, sc.personalLedger)
	if len(flat) != 3 || len(mine) != 2 {
		t.Fatalf("household %+v, personal %+v", flat, mine)
	}
	notes := map[string]int64{}
	for _, tx := range append(flat, mine...) {
		notes[tx.Type+" "+tx.Note] += tx.AmountCents
	}
	want := map[string]int64{
		"expense Shopping 11.12. (1 item)":              -209 - 261 - 130,
		"transfer_in Shopping 11.12., paid personally":  470,
		"transfer_out Shopping 11.12., paid personally": -470,
	}
	for k, v := range want {
		if notes[k] != v {
			t.Errorf("%s: %d, want %d (all: %v)", k, notes[k], v, notes)
		}
	}
	for _, tx := range mine {
		if tx.Type == "expense" && !tx.IsSpontaneous {
			t.Errorf("pen not spontaneous: %+v", tx)
		}
	}

	// Bought items left the lists; soap is open again; carol's beer stays in her cart.
	shared := shoppingItems(t, sc.h, sc.shared, sc.bobToken)
	if len(shared) != 2 || shared[0].ID != sc.beer || shared[0].State != "in_cart" || shared[1].State != "open" {
		t.Errorf("household list: %+v", shared)
	}
	if personal := shoppingItems(t, sc.h, sc.personal, sc.bobToken); len(personal) != 1 || personal[0].ID != sc.stays {
		t.Errorf("personal list: %+v", personal)
	}
	rec := doToken(t, sc.h, http.MethodGet, "/me/shopping-trip", sc.bobToken, nil)
	expectStatus(t, "trip is over", rec.Code, http.StatusNotFound)
	if code, _ := finish(body); code != http.StatusNotFound {
		t.Errorf("finish again: status %d, want 404", code)
	}
}

// B7, B9, B11: finishing may set a price from now on, stores a category
// chosen for an article without one and turns free text into an article.
func TestFinishShoppingTripUpdatesCatalog(t *testing.T) {
	sc := newCheckoutScene(t)
	catalog := "/households/" + sc.householdID + "/articles"
	tea := createArticle(t, sc.h, catalog, sc.bobToken, map[string]any{"name": "Tea", "dimension": "count"})
	teaItem := addShoppingItem(t, sc.h, sc.shared, sc.bobToken, map[string]any{"article_id": tea})
	rec := doToken(t, sc.h, http.MethodPatch, sc.shared+"/"+teaItem, sc.bobToken, map[string]any{"state": "in_cart"})
	expectStatus(t, "tea into the cart", rec.Code, http.StatusNoContent)

	groceries, household := sc.flatCats["Groceries"].ID, sc.flatCats["Household"].ID
	items := []map[string]any{
		{"item_id": sc.rice, "paid_cents": 261, "price_from_now_on": true},
		{"item_id": sc.candles, "paid_cents": 300, "category_id": household, "add_to_catalog": true},
		{"item_id": sc.pen, "paid_cents": 150, "category_id": sc.myCats["Leisure"].ID},
		{"item_id": teaItem, "paid_cents": 199, "category_id": groceries},
	}
	body := map[string]any{"receipt_mode": "single", "items": items}
	items[1]["price_from_now_on"] = true
	sc.expectPreview(t, "price for free text", body, http.StatusBadRequest)
	items[1]["price_from_now_on"] = false
	items[0]["add_to_catalog"] = true
	sc.expectPreview(t, "article into the catalog", body, http.StatusBadRequest)
	items[0]["add_to_catalog"] = false

	rec = doToken(t, sc.h, http.MethodPost, "/me/shopping-trip/finish?date=2026-12-11", sc.bobToken, body)
	expectStatus(t, "finish", rec.Code, http.StatusOK)

	byName := map[string]articleResponse{}
	for _, a := range articles(t, sc.h, catalog, sc.bobToken) {
		byName[a.Name] = a
	}
	// 2,61 € for two packages: 1,31 € each from now on (rounded).
	if p := byName["Rice"].Products[0].PriceCents; p == nil || *p != 131 {
		t.Errorf("rice price: %v, want 131", p)
	}
	if c := byName["Tea"].CategoryID; c == nil || *c != groceries {
		t.Errorf("tea category: %v, want the chosen one", c)
	}
	candles, ok := byName["Candles"]
	if !ok || candles.Dimension != "count" || len(candles.Products) != 0 || candles.CategoryID == nil ||
		*candles.CategoryID != household || candles.Aisle == nil || *candles.Aisle != "household" {
		t.Errorf("candles in the catalog: %+v", candles)
	}
}
