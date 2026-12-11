package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// articles reads the catalog at base and fails the test on an error.
func articles(t *testing.T, h http.Handler, base, token string) []articleResponse {
	t.Helper()
	rec := doToken(t, h, http.MethodGet, base, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d, body %s", base, rec.Code, rec.Body)
	}
	var out []articleResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return out
}

// createArticle adds an article at base and returns its ID.
func createArticle(t *testing.T, h http.Handler, base, token string, body map[string]any) string {
	t.Helper()
	rec := doToken(t, h, http.MethodPost, base, token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create article %v: status %d, body %s", body, rec.Code, rec.Body)
	}
	return decodeID(t, rec.Body.Bytes())
}

// C1-C4, C6, C7: articles and the fields of their products.
func TestCatalogArticleRules(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	base := "/me/articles"

	riceID := createArticle(t, h, base, token, map[string]any{
		"name": " Rice ", "dimension": "mass", "aisle": "pantry_goods",
		"product": map[string]any{"package_amount": 1000, "price_cents": 189},
	})
	rec := doToken(t, h, http.MethodPost, base, token, map[string]any{"name": "rice", "dimension": "mass"})
	expectStatus(t, "name used, other case", rec.Code, http.StatusConflict)
	var used struct {
		ArticleID string `json:"article_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &used); err != nil || used.ArticleID != riceID {
		t.Errorf("conflict answer %s, want article_id %s", rec.Body, riceID)
	}

	for name, body := range map[string]map[string]any{
		"blank name":        {"name": " ", "dimension": "mass"},
		"unknown dimension": {"name": "Eggs", "dimension": "weight"},
		"piece grams":       {"name": "Eggs", "dimension": "count", "piece_grams": 100001},
		"unknown aisle":     {"name": "Eggs", "dimension": "count", "aisle": "garden"},
		"package amount":    {"name": "Eggs", "dimension": "count", "product": map[string]any{"package_amount": 0}},
		"negative price":    {"name": "Eggs", "dimension": "count", "product": map[string]any{"package_amount": 6, "price_cents": -1}},
		"long product name": {"name": "Eggs", "dimension": "count", "product": map[string]any{"package_amount": 6, "name": fmt.Sprintf("%051d", 0)}},
	} {
		rec := doToken(t, h, http.MethodPost, base, token, body)
		expectStatus(t, name, rec.Code, http.StatusBadRequest)
	}

	// C2: the dimension is fixed once a product uses it.
	rec = doToken(t, h, http.MethodPatch, base+"/"+riceID, token, map[string]any{"dimension": "count"})
	expectStatus(t, "dimension with products", rec.Code, http.StatusConflict)
	eggsID := createArticle(t, h, base, token, map[string]any{"name": "Eggs", "dimension": "mass"})
	rec = doToken(t, h, http.MethodPatch, base+"/"+eggsID, token, map[string]any{"dimension": "count", "piece_grams": 60})
	expectStatus(t, "dimension without products", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, base+"/"+eggsID, token, map[string]any{"archived": true})
	expectStatus(t, "archive through PATCH", rec.Code, http.StatusBadRequest)

	list := articles(t, h, base, token)
	if len(list) != 2 || list[0].Name != "Eggs" || *list[0].PieceGrams != 60 || list[0].Dimension != "count" ||
		list[1].Name != "Rice" || *list[1].Aisle != "pantry_goods" || len(list[1].Products) != 1 ||
		!list[1].Products[0].IsDefault || *list[1].Products[0].PriceCents != 189 || list[1].Products[0].Name != nil {
		t.Fatalf("catalog: %+v", list)
	}

	// C11: without references an article is deleted.
	rec = doToken(t, h, http.MethodDelete, base+"/"+eggsID, token, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"archived\":false}\n" {
		t.Errorf("delete eggs: status %d, body %s", rec.Code, rec.Body)
	}
	if len(articles(t, h, base, token)) != 1 {
		t.Error("eggs are still in the catalog")
	}
}

// C7, C8: products, the default product and prices.
func TestCatalogProducts(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	base := "/me/articles"
	milkID := createArticle(t, h, base, token, map[string]any{"name": "Milk", "dimension": "volume"})
	products := base + "/" + milkID + "/products"

	addProduct := func(body map[string]any) string {
		t.Helper()
		rec := doToken(t, h, http.MethodPost, products, token, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("add product %v: status %d, body %s", body, rec.Code, rec.Body)
		}
		return decodeID(t, rec.Body.Bytes())
	}
	wholeID := addProduct(map[string]any{"name": "Whole", "package_amount": 1000, "price_cents": 119})
	oatID := addProduct(map[string]any{"name": "Oat", "package_amount": 1000})

	rec := doToken(t, h, http.MethodPatch, products+"/"+oatID, token, map[string]any{"is_default": true, "price_cents": 0})
	expectStatus(t, "oat becomes the default, free", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, products+"/"+wholeID, token, map[string]any{"price_cents": nil, "name": ""})
	expectStatus(t, "whole milk price unknown", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, products+"/"+wholeID, token, map[string]any{"is_default": false})
	expectStatus(t, "is_default false", rec.Code, http.StatusBadRequest)

	got := articles(t, h, base, token)[0].Products
	if got[0].ID != oatID || !got[0].IsDefault || *got[0].PriceCents != 0 ||
		got[1].ID != wholeID || got[1].IsDefault || got[1].PriceCents != nil || got[1].Name != nil {
		t.Fatalf("products: %+v, want free Oat as default, then Whole without name and price", got)
	}

	// The default goes; the oldest active product takes over.
	rec = doToken(t, h, http.MethodDelete, products+"/"+oatID, token, nil)
	expectStatus(t, "delete oat", rec.Code, http.StatusOK)
	if got := articles(t, h, base, token)[0].Products; len(got) != 1 || !got[0].IsDefault {
		t.Errorf("after deleting the default: %+v, want whole milk as default", got)
	}

	// C7: at most 20 active products.
	for i := 2; i <= 20; i++ {
		addProduct(map[string]any{"package_amount": i})
	}
	rec = doToken(t, h, http.MethodPost, products, token, map[string]any{"package_amount": 21})
	expectStatus(t, "21st product", rec.Code, http.StatusConflict)
}

// Every member creates and edits; archiving, deleting and restoring is up to
// the creator and the owner. A member who leaves hands over to the placeholder.
func TestCatalogPermissions(t *testing.T) {
	h := newTestHandler(t)
	_, bobToken := register(t, h, "bob")
	carolID, carolToken := register(t, h, "carol")
	_, erinToken := register(t, h, "erin")
	_, daveToken := register(t, h, "dave")
	rec := doToken(t, h, http.MethodPost, "/households", bobToken, map[string]any{"name": "Flat"})
	householdID := decodeID(t, rec.Body.Bytes())
	for _, name := range []string{"carol", "erin"} {
		rec = doToken(t, h, http.MethodPost, "/households/"+householdID+"/members", bobToken, map[string]any{"username": name})
		expectStatus(t, "add "+name, rec.Code, http.StatusNoContent)
	}
	base := "/households/" + householdID + "/articles"

	teaID := createArticle(t, h, base, carolToken, map[string]any{"name": "Tea", "dimension": "count"})
	rec = doToken(t, h, http.MethodPatch, base+"/"+teaID, erinToken, map[string]any{"name": "Green tea"})
	expectStatus(t, "erin renames", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodDelete, base+"/"+teaID, erinToken, nil)
	expectStatus(t, "erin removes carol's article", rec.Code, http.StatusForbidden)
	rec = doToken(t, h, http.MethodGet, base, daveToken, nil)
	expectStatus(t, "outsider reads", rec.Code, http.StatusNotFound)
	rec = doToken(t, h, http.MethodDelete, base+"/"+teaID, bobToken, nil)
	expectStatus(t, "the owner removes it", rec.Code, http.StatusOK)

	coffeeID := createArticle(t, h, base, carolToken, map[string]any{
		"name": "Coffee", "dimension": "mass", "product": map[string]any{"package_amount": 500, "price_cents": 699},
	})
	rec = doToken(t, h, http.MethodDelete, "/households/"+householdID+"/members/"+carolID, bobToken, nil)
	expectStatus(t, "remove carol", rec.Code, http.StatusNoContent)
	if got := articles(t, h, base, bobToken); len(got) != 1 || got[0].ID != coffeeID || got[0].CreatedBy != "former-member" {
		t.Errorf("after carol left: %+v, want coffee by the placeholder", got)
	}
	prices := base + "/" + coffeeID + "/products/" + articles(t, h, base, bobToken)[0].Products[0].ID + "/prices"
	if rec = doToken(t, h, http.MethodGet, prices, bobToken, nil); !strings.Contains(rec.Body.String(), `"changed_by":"former-member"`) {
		t.Errorf("price history after carol left: %s, want the placeholder", rec.Body)
	}

	// Deleting an account with a personal catalog works.
	createArticle(t, h, "/me/articles", daveToken, map[string]any{
		"name": "Bread", "dimension": "count", "product": map[string]any{"package_amount": 1},
	})
	rec = doToken(t, h, http.MethodDelete, "/auth/account", daveToken, map[string]any{"password": "correct horse battery"})
	expectStatus(t, "dave deletes his account", rec.Code, http.StatusNoContent)
}

// C10, C11: shops, named by products and lists of the same scope.
func TestCatalogShops(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	rec := doToken(t, h, http.MethodPost, "/households", token, map[string]any{"name": "Flat"})
	householdID := decodeID(t, rec.Body.Bytes())

	addShop := func(base, name string) string {
		t.Helper()
		rec := doToken(t, h, http.MethodPost, base, token, map[string]any{"name": name})
		if rec.Code != http.StatusCreated {
			t.Fatalf("add shop %q: status %d, body %s", name, rec.Code, rec.Body)
		}
		return decodeID(t, rec.Body.Bytes())
	}
	marketID := addShop("/me/shops", "Market")
	sharedShopID := addShop("/households/"+householdID+"/shops", "Corner shop")
	rec = doToken(t, h, http.MethodPost, "/me/shops", token, map[string]any{"name": "market"})
	expectStatus(t, "shop name used", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPost, "/me/shops", token, map[string]any{"name": ""})
	expectStatus(t, "blank shop name", rec.Code, http.StatusBadRequest)

	// Products and lists name a shop of their own scope only.
	rec = doToken(t, h, http.MethodPost, "/me/articles", token, map[string]any{
		"name": "Rice", "dimension": "mass", "product": map[string]any{"package_amount": 500, "shop_id": sharedShopID},
	})
	expectStatus(t, "product in a household shop", rec.Code, http.StatusBadRequest)
	createArticle(t, h, "/me/articles", token, map[string]any{
		"name": "Rice", "dimension": "mass", "product": map[string]any{"package_amount": 500, "shop_id": marketID},
	})
	listID := shoppingLists(t, h, "/me/shopping-lists", token)[0].ID
	rec = doToken(t, h, http.MethodPatch, "/me/shopping-lists/"+listID, token, map[string]any{"shop_id": sharedShopID})
	expectStatus(t, "list at a household shop", rec.Code, http.StatusBadRequest)

	// In use, a shop is archived and offered no more until restored.
	rec = doToken(t, h, http.MethodDelete, "/me/shops/"+marketID, token, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"archived\":true}\n" {
		t.Errorf("remove the market: status %d, body %s", rec.Code, rec.Body)
	}
	rec = doToken(t, h, http.MethodPatch, "/me/shopping-lists/"+listID, token, map[string]any{"shop_id": marketID})
	expectStatus(t, "list at an archived shop", rec.Code, http.StatusConflict)
	rec = doToken(t, h, http.MethodPatch, "/me/shops/"+marketID, token, map[string]any{"archived": false})
	expectStatus(t, "restore the market", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, "/me/shopping-lists/"+listID, token, map[string]any{"shop_id": marketID})
	expectStatus(t, "list at the market", rec.Code, http.StatusNoContent)
	if lists := shoppingLists(t, h, "/me/shopping-lists", token); lists[0].ShopID == nil || *lists[0].ShopID != marketID {
		t.Errorf("list shop: %+v, want the market", lists[0])
	}

	// Unused, a shop is deleted.
	rec = doToken(t, h, http.MethodDelete, "/households/"+householdID+"/shops/"+sharedShopID, token, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"archived\":false}\n" {
		t.Errorf("remove the corner shop: status %d, body %s", rec.Code, rec.Body)
	}

	// At most 50 shops per scope.
	for i := 2; i <= 50; i++ {
		addShop("/me/shops", fmt.Sprintf("Shop %d", i))
	}
	rec = doToken(t, h, http.MethodPost, "/me/shops", token, map[string]any{"name": "One too many"})
	expectStatus(t, "51st shop", rec.Code, http.StatusConflict)
}

// C9: every price change of a product is kept, the first price included.
func TestCatalogPriceHistory(t *testing.T) {
	h := newTestHandler(t)
	bobID, token := register(t, h, "bob")
	_, daveToken := register(t, h, "dave")
	rec := doToken(t, h, http.MethodPost, "/me/articles", token, map[string]any{
		"name": "Coffee", "dimension": "mass", "product": map[string]any{"package_amount": 500, "price_cents": 699},
	})
	expectStatus(t, "create coffee", rec.Code, http.StatusCreated)
	var created struct {
		ID        string `json:"id"`
		ProductID string `json:"product_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	product := "/me/articles/" + created.ID + "/products/" + created.ProductID

	for _, price := range []any{799, 799, nil, 0} { // the repeated 799 is no change
		rec = doToken(t, h, http.MethodPatch, product, token, map[string]any{"price_cents": price})
		expectStatus(t, fmt.Sprintf("price %v", price), rec.Code, http.StatusNoContent)
	}
	rec = doToken(t, h, http.MethodPatch, product, token, map[string]any{"name": "Beans"})
	expectStatus(t, "rename only", rec.Code, http.StatusNoContent)

	rec = doToken(t, h, http.MethodGet, product+"/prices", token, nil)
	expectStatus(t, "read the history", rec.Code, http.StatusOK)
	var prices []priceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &prices); err != nil {
		t.Fatal(err)
	}
	got := make([]any, len(prices))
	for i, p := range prices {
		got[i] = nil
		if p.PriceCents != nil {
			got[i] = *p.PriceCents
		}
		if p.ChangedBy != bobID {
			t.Errorf("change %d by %s, want bob", i, p.ChangedBy)
		}
	}
	if fmt.Sprint(got) != "[699 799 <nil> 0]" {
		t.Errorf("history %v, want [699 799 <nil> 0]", got)
	}

	rec = doToken(t, h, http.MethodGet, product+"/prices", daveToken, nil)
	expectStatus(t, "another user's product", rec.Code, http.StatusNotFound)
}
