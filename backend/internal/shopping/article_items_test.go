package shopping

import (
	"context"
	"errors"
	"testing"
)

// newList creates a list and returns its ID.
func newList(t *testing.T, s *Store, sc Scope, name string) string {
	t.Helper()
	id, err := s.CreateList(context.Background(), sc, name, testNow)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func newArticle(t *testing.T, s *Store, sc Scope, in NewArticle) (string, string) {
	t.Helper()
	a, p, err := s.CreateArticle(context.Background(), sc, alice, in, testNow)
	if err != nil {
		t.Fatal(err)
	}
	return a, p
}

func itemByID(t *testing.T, s *Store, sc Scope, listID, itemID string) Item {
	t.Helper()
	items, err := s.Items(context.Background(), sc, listID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.ID == itemID {
			return it
		}
	}
	t.Fatalf("item %s not on list %s: %+v", itemID, listID, items)
	return Item{}
}

func need(it Item) int64 {
	if it.AmountNeeded == nil {
		return 0
	}
	return *it.AmountNeeded
}

// S8, S9: an article is on a list once; adding it again adds amounts or packages.
func TestAddingAnArticleAgainAddsToItsItem(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	list := newList(t, s, me, "Weekly")
	rice, pack := newArticle(t, s, me, NewArticle{Name: "Rice", Dimension: "mass", Product: &NewProduct{PackageAmount: 500}})

	id, merged, err := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: rice, Amount: 300}, testNow)
	if err != nil || merged {
		t.Fatalf("add: %v, merged %v", err, merged)
	}
	again, merged, err := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: rice, Amount: 200, ProductID: pack}, testNow)
	if err != nil || !merged || again != id {
		t.Fatalf("add again: %v, merged %v, id %s want %s", err, merged, again, id)
	}
	it := itemByID(t, s, me, list, id)
	if need(it) != 500 || it.Packages != 0 || it.ProductID != pack || len(it.Sources) != 1 || it.Sources[0].Kind != "manual" {
		t.Errorf("after adding 300 and 200: %+v", it)
	}

	// Without an amount the item gets a package more; on top of an amount
	// that is the first manual package.
	if _, _, err := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: rice}, testNow); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, list, id); it.Packages != 1 {
		t.Errorf("packages = %d, want 1", it.Packages)
	}
	oats, _ := newArticle(t, s, me, NewArticle{Name: "Oats", Dimension: "mass"})
	oatsItem, _, _ := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: oats}, testNow)
	if _, _, err := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: oats}, testNow); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, list, oatsItem); it.Packages != 2 || it.AmountNeeded != nil {
		t.Errorf("oats twice without amounts: %+v, want 2 packages", it)
	}

	// The database holds an article only once per list (S9) ...
	if _, err := db.Exec(`INSERT INTO shopping_item (id, list_id, article_id, added_by, created_at)
		VALUES ('dup', ?, ?, 'u1', '')`, list, rice); err == nil {
		t.Error("a second item of the same article was stored")
	}
	// ... and only articles and products of the list's scope (S3).
	household := Scope{HouseholdID: "h1"}
	shared, sharedPack := newArticle(t, s, household, NewArticle{Name: "Tea", Dimension: "count", Product: &NewProduct{PackageAmount: 20}})
	for name, q := range map[string]string{
		"article": `INSERT INTO shopping_item (id, list_id, article_id, added_by, created_at) VALUES ('x', '` + list + `', '` + shared + `', 'u1', '')`,
		"product": `UPDATE shopping_item SET product_id = '` + sharedPack + `' WHERE id = '` + id + `'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s of another scope was stored", name)
		}
	}
	if _, _, err := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: shared}, testNow); !errors.Is(err, ErrInvalidArticle) {
		t.Errorf("household article on a personal list: %v", err)
	}
	if _, _, err := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: rice, Packages: 100}, testNow); !errors.Is(err, ErrInvalidPackages) {
		t.Errorf("100 packages: %v", err)
	}
}

// S8: the manual choice is changed on the item; free text has none.
func TestPatchingAnArticleItem(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	list := newList(t, s, me, "Weekly")
	rice, _ := newArticle(t, s, me, NewArticle{Name: "Rice", Dimension: "mass"})
	id, _, _ := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: rice, Amount: 300}, testNow)

	amount, packages := int64(800), 3
	if err := s.UpdateItem(ctx, me, list, id, "u1", ItemPatch{Amount: &amount, Packages: &packages}); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, list, id); need(it) != 800 || it.Packages != 3 {
		t.Errorf("after patch: %+v", it)
	}
	zero, none := int64(0), 0
	if err := s.UpdateItem(ctx, me, list, id, "u1", ItemPatch{Amount: &zero, Packages: &none}); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, list, id); it.AmountNeeded != nil || it.Packages != 0 || len(it.Sources) != 1 {
		t.Errorf("after removing both: %+v, want the manual source without amount", it)
	}

	text := "Basmati"
	if err := s.UpdateItem(ctx, me, list, id, "u1", ItemPatch{FreeText: &text}); !errors.Is(err, ErrNotFreeText) {
		t.Errorf("text on an article item: %v", err)
	}
	free, _ := s.CreateItem(ctx, me, list, "u1", NewItem{FreeText: "Candles"}, testNow)
	if err := s.UpdateItem(ctx, me, list, free, "u1", ItemPatch{Packages: &packages}); !errors.Is(err, ErrNotArticleItem) {
		t.Errorf("packages on free text: %v", err)
	}
}

// S12: moving to another scope finds or copies the article there and takes
// amounts and sources along; a moved item starts open.
func TestMovingItemsBetweenScopes(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	me, home := Scope{UserID: "u1"}, Scope{HouseholdID: "h1"}
	mine, shared := newList(t, s, me, "Weekly"), newList(t, s, home, "Flat")

	rice, _ := newArticle(t, s, home, NewArticle{Name: "Rice", Dimension: "mass", Product: &NewProduct{PackageAmount: 500}})
	riceItem, _, _ := s.AddArticle(ctx, home, shared, "u1", NewArticleItem{ArticleID: rice, Amount: 300, Packages: 2}, testNow)
	if _, err := db.Exec(`UPDATE shopping_item SET state = 'unavailable' WHERE id = ?`, riceItem); err != nil {
		t.Fatal(err)
	}

	// No rice in the personal catalog: it is copied with its product.
	moved, err := s.MoveItem(ctx, home, shared, riceItem, me, mine, alice, testNow)
	if err != nil || moved != riceItem {
		t.Fatalf("move: %v, id %s", err, moved)
	}
	it := itemByID(t, s, me, mine, riceItem)
	if need(it) != 300 || it.Packages != 2 || it.State != StateOpen || it.ArticleID == rice {
		t.Errorf("moved rice: %+v", it)
	}
	articles, _ := s.Articles(ctx, me)
	if len(articles) != 1 || articles[0].Name != "Rice" || len(articles[0].Products) != 1 {
		t.Fatalf("personal catalog: %+v, want a copy of rice with its product", articles)
	}

	// Rice again from the household merges into the moved item.
	again, _, _ := s.AddArticle(ctx, home, shared, "u1", NewArticleItem{ArticleID: rice, Amount: 200, Packages: 1}, testNow)
	merged, err := s.MoveItem(ctx, home, shared, again, me, mine, alice, testNow)
	if err != nil || merged != riceItem {
		t.Fatalf("merge: %v, id %s want %s", err, merged, riceItem)
	}
	if it := itemByID(t, s, me, mine, riceItem); need(it) != 500 || it.Packages != 3 || len(it.Sources) != 1 {
		t.Errorf("merged rice: %+v, want 500 g and 3 packages", it)
	}

	// A personal "Milk" counted in pieces does not take liters along.
	newArticle(t, s, me, NewArticle{Name: "milk", Dimension: "count"})
	milk, _ := newArticle(t, s, home, NewArticle{Name: "Milk", Dimension: "volume"})
	milkItem, _, _ := s.AddArticle(ctx, home, shared, "u1", NewArticleItem{ArticleID: milk, Amount: 2000}, testNow)
	if _, err := s.MoveItem(ctx, home, shared, milkItem, me, mine, alice, testNow); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, mine, milkItem); it.AmountNeeded != nil {
		t.Errorf("milk in another unit: %+v, want the amount dropped", it)
	}

	// Free text moves as it is.
	free, _ := s.CreateItem(ctx, home, shared, "u1", NewItem{FreeText: "Candles", QuantityNote: "2"}, testNow)
	if _, err := s.MoveItem(ctx, home, shared, free, me, mine, alice, testNow); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, mine, free); it.FreeText != "Candles" || it.QuantityNote != "2" {
		t.Errorf("moved free text: %+v", it)
	}
	if left, _ := s.Items(ctx, home, shared); len(left) != 0 {
		t.Errorf("household list keeps %+v", left)
	}
	if _, err := s.MoveItem(ctx, home, shared, free, me, mine, alice, testNow); !errors.Is(err, ErrItemNotFound) {
		t.Errorf("moving from the wrong list: %v", err)
	}
}

// Copying an article uses one of the same name or copies the products.
func TestCopyArticleIntoAnotherCatalog(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me, home := Scope{UserID: "u1"}, Scope{HouseholdID: "h1"}
	if _, err := s.CreateShop(ctx, home, alice, "Market", testNow); err != nil {
		t.Fatal(err)
	}
	shops, _ := s.Shops(ctx, home)
	price := int64(129)
	tea, _ := newArticle(t, s, home, NewArticle{Name: "Tea", Dimension: "count", Aisle: "drinks",
		Product: &NewProduct{PackageAmount: 20, PriceCents: &price, ShopID: shops[0].ID}})

	id, created, err := s.CopyArticle(ctx, home, tea, me, alice, testNow)
	if err != nil || !created {
		t.Fatalf("copy: %v, created %v", err, created)
	}
	articles, _ := s.Articles(ctx, me)
	got := articles[0]
	if got.ID != id || got.Aisle != "drinks" || len(got.Products) != 1 || *got.Products[0].PriceCents != 129 ||
		got.Products[0].ShopID != "" || !got.Products[0].IsDefault {
		t.Errorf("copy: %+v", got)
	}

	if again, created, err := s.CopyArticle(ctx, home, tea, me, alice, testNow); err != nil || created || again != id {
		t.Errorf("second copy: %s, created %v, %v; want the first copy", again, created, err)
	}
	if _, _, err := s.CopyArticle(ctx, me, id, me, alice, testNow); !errors.Is(err, ErrSameScope) {
		t.Errorf("copy into its own catalog: %v", err)
	}
}

// O1, O2: input units convert into the base unit; only pieces and grams
// convert into each other, through the grams per piece, rounding up.
func TestToBase(t *testing.T) {
	flour := Article{Dimension: "mass"}
	eggs := Article{Dimension: "count", PieceGrams: 60}
	onions := Article{Dimension: "mass", PieceGrams: 150}
	oil := Article{Dimension: "volume"}
	for _, c := range []struct {
		amount  int64
		unit    string
		article Article
		want    int64
		err     error
	}{
		{500, "", flour, 500, nil},
		{2, "kg", flour, 2000, nil},
		{3, "tbsp", oil, 45, nil},
		{2, "tsp", oil, 10, nil},
		{1, "l", oil, 1000, nil},
		{2, "pc", onions, 300, nil},
		{130, "g", eggs, 3, nil}, // 130 g of 60 g eggs: round up to 3
		{6, "pc", eggs, 6, nil},
		{2, "pc", flour, 0, ErrNoPieceGrams},
		{1, "l", flour, 0, ErrInvalidUnit},
		{1, "cup", flour, 0, ErrInvalidUnit},
		{-1, "kg", flour, 0, ErrInvalidAmount},
	} {
		got, err := toBase(c.amount, c.unit, c.article)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%d %s of %+v: got %d, %v; want %d, %v", c.amount, c.unit, c.article, got, err, c.want, c.err)
		}
	}
}
