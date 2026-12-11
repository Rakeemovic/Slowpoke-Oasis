package shopping

import (
	"context"
	"testing"
)

// O4-O7: the estimate plans open and in-cart items with the eligible
// products, keeps the manual choice and sums up per category.
func TestEstimate(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	for _, q := range []string{
		`INSERT INTO ledger (id, name, user_id, is_primary, created_at) VALUES ('l1', 'Personal', 'u1', 1, '')`,
		`INSERT INTO category (id, ledger_id, name) VALUES ('c-food', 'l1', 'Groceries')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	list := newList(t, s, me, "Weekly")
	shop, _ := s.CreateShop(ctx, me, alice, "Market", testNow)
	other, _ := s.CreateShop(ctx, me, alice, "Corner", testNow)
	if err := s.UpdateList(ctx, me, list, ListPatch{ShopID: &shop}, testNow); err != nil {
		t.Fatal(err)
	}

	// Paste: the cheap 200 g tube is sold elsewhere, so the list's shop and
	// shop-less products count (O4).
	paste, _ := newArticle(t, s, me, NewArticle{Name: "Tomato paste", Dimension: "mass", CategoryID: "c-food",
		Product: &NewProduct{PackageAmount: 100, PriceCents: cents(90), ShopID: shop}})
	if _, err := s.CreateProduct(ctx, me, alice, paste, NewProduct{PackageAmount: 200, PriceCents: cents(100), ShopID: other}, testNow); err != nil {
		t.Fatal(err)
	}
	pasteItem, _, _ := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: paste, Amount: 150}, testNow)

	// Rice: manual packages win over the need; no category.
	rice, _ := newArticle(t, s, me, NewArticle{Name: "Rice", Dimension: "mass",
		Product: &NewProduct{PackageAmount: 1000, PriceCents: cents(200)}})
	riceItem, _, _ := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: rice, Amount: 300, Packages: 3}, testNow)

	// Salt has no price, candles are free text, tea is unavailable.
	salt, _ := newArticle(t, s, me, NewArticle{Name: "Salt", Dimension: "mass", Product: &NewProduct{PackageAmount: 500}})
	saltItem, _, _ := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: salt}, testNow)
	candles, _ := s.CreateItem(ctx, me, list, "u1", NewItem{FreeText: "Candles"}, testNow)
	tea, _ := newArticle(t, s, me, NewArticle{Name: "Tea", Dimension: "count", Product: &NewProduct{PackageAmount: 20, PriceCents: cents(300)}})
	teaItem, _, _ := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: tea}, testNow)
	unavailable := StateUnavailable
	if err := s.UpdateItem(ctx, me, list, teaItem, "u1", ItemPatch{State: &unavailable}); err != nil {
		t.Fatal(err)
	}

	est, err := s.Estimate(ctx, me, list)
	if err != nil {
		t.Fatal(err)
	}
	plans := map[string]string{}
	for _, it := range est.Items {
		plans[it.ItemID] = describe(it.Plan)
	}
	for id, want := range map[string]string{
		pasteItem: "2×" + productOf(t, s, me, paste, 100) + " rest 50 cost 180",
		riceItem:  "3×" + productOf(t, s, me, rice, 1000) + " rest 2700 cost 600",
		saltItem:  "1×" + productOf(t, s, me, salt, 500) + " rest 500 cost ?",
		candles:   " rest 0 cost ?",
	} {
		if plans[id] != want {
			t.Errorf("item %s: %q, want %q", id, plans[id], want)
		}
	}
	if _, ok := plans[teaItem]; ok {
		t.Error("an unavailable item was estimated")
	}
	if est.LedgerID != "l1" || len(est.Categories) != 1 || est.Categories[0] != (CategoryEstimate{"c-food", 180}) ||
		est.UncategorizedCents != 600 || est.TotalCents != 780 || len(est.UnpricedItems) != 2 {
		t.Errorf("sums: %+v", est)
	}
}

// productOf finds the product of an article with a package size.
func productOf(t *testing.T, s *Store, sc Scope, articleID string, amount int64) string {
	t.Helper()
	articles, err := s.Articles(context.Background(), sc)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range articles {
		for _, p := range a.Products {
			if a.ID == articleID && p.PackageAmount == amount {
				return p.ID
			}
		}
	}
	t.Fatalf("no %d package of %s", amount, articleID)
	return ""
}
