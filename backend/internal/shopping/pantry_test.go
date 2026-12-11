package shopping

import (
	"context"
	"errors"
	"testing"
)

func pantryState(t *testing.T, s *Store, sc Scope, articleID string) string {
	t.Helper()
	items, err := s.Pantry(context.Background(), sc)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range items {
		if p.ArticleID == articleID {
			return p.State
		}
	}
	return ""
}

func sourceKinds(it Item) []string {
	var kinds []string
	for _, src := range it.Sources {
		kinds = append(kinds, src.Kind)
	}
	return kinds
}

// I1-I3: out puts the article on the default list, stocked or low take the
// request back; an item someone added by hand stays.
func TestPantryStates(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	lists, err := s.Lists(ctx, me, testNow)
	if err != nil {
		t.Fatal(err)
	}
	list := lists[0].ID
	oil, _ := newArticle(t, s, me, NewArticle{Name: "Oil", Dimension: "volume"})

	for range 2 {
		if err := s.AddToPantry(ctx, me, oil, "u1", testNow); err != nil {
			t.Fatal(err)
		}
	}
	if got := pantryState(t, s, me, oil); got != PantryStocked {
		t.Fatalf("new pantry item: %q, want stocked", got)
	}

	// Out without an item: a new one on the default list, only from the pantry.
	if err := s.SetPantryState(ctx, me, oil, PantryOut, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	items, _ := s.Items(ctx, me, list)
	if len(items) != 1 || items[0].ArticleID != oil || len(items[0].Sources) != 1 || items[0].Sources[0].Kind != "pantry" {
		t.Fatalf("after out: %+v", items)
	}
	if err := s.SetPantryState(ctx, me, oil, PantryStocked, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	if items, _ := s.Items(ctx, me, list); len(items) != 0 {
		t.Errorf("back in stock, the pantry's item stays: %+v", items)
	}

	// Out with an item added by hand: only the source is added, and low takes it away again.
	id, _, err := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: oil, Amount: 500}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPantryState(ctx, me, oil, PantryOut, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, list, id); len(it.Sources) != 2 || need(it) != 500 {
		t.Errorf("out on a listed article: %+v", it)
	}
	if err := s.SetPantryState(ctx, me, oil, PantryLow, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, list, id); len(it.Sources) != 1 || it.Sources[0].Kind != "manual" || need(it) != 500 {
		t.Errorf("low keeps the manual item: %+v", sourceKinds(it))
	}

	// Stock (I6): stocked and low cover an article, out does not.
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	covers, err := pantryStates{tx}.Covers(ctx, oil)
	tx.Rollback()
	if err != nil || !covers {
		t.Errorf("low covers: %v, %v", covers, err)
	}

	// Removing the pantry item takes its request off the list.
	if err := s.SetPantryState(ctx, me, oil, PantryOut, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveFromPantry(ctx, me, oil); err != nil {
		t.Fatal(err)
	}
	if it := itemByID(t, s, me, list, id); len(it.Sources) != 1 {
		t.Errorf("after removing: %v", sourceKinds(it))
	}

	household := Scope{HouseholdID: "h1"}
	tea, _ := newArticle(t, s, household, NewArticle{Name: "Tea", Dimension: "count"})
	if err := s.AddToPantry(ctx, me, tea, "u1", testNow); !errors.Is(err, ErrArticleNotFound) {
		t.Errorf("another scope's article: %v", err)
	}
	if err := s.SetPantryState(ctx, me, oil, PantryOut, "u1", testNow); !errors.Is(err, ErrPantryItemNotFound) {
		t.Errorf("no pantry item: %v", err)
	}
	if err := s.AddToPantry(ctx, me, oil, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPantryState(ctx, me, oil, "empty", "u1", testNow); !errors.Is(err, ErrInvalidPantryState) {
		t.Errorf("unknown state: %v", err)
	}
}

// I4: buying an article that is a pantry item stocks it again, whatever
// brought it on the list, and drops the pantry's other requests.
func TestFinishingATripRestocksThePantry(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO ledger (id, name, user_id, is_primary, created_at) VALUES ('l1', 'Personal', 'u1', 1, '2026-01-01')`,
		`INSERT INTO pot (id, ledger_id, name, kind, is_default) VALUES ('main', 'l1', 'Main', 'monthly', 1)`,
		`INSERT INTO category (id, ledger_id, name) VALUES ('food', 'l1', 'Groceries')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	me := Scope{UserID: "u1"}
	lists, err := s.Lists(ctx, me, testNow)
	if err != nil {
		t.Fatal(err)
	}
	list, other := lists[0].ID, newList(t, s, me, "Market")
	price := int64(399)
	oil, _ := newArticle(t, s, me, NewArticle{Name: "Oil", Dimension: "volume", CategoryID: "food",
		Product: &NewProduct{PackageAmount: 1000, PriceCents: &price}})
	if err := s.AddToPantry(ctx, me, oil, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	// Bought from the other list, added by hand; the pantry's request waits on the default list.
	bought, _, err := s.AddArticle(ctx, me, other, "u1", NewArticleItem{ArticleID: oil}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPantryState(ctx, me, oil, PantryOut, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartTrip(ctx, "u1", []string{other}, testNow); err != nil {
		t.Fatal(err)
	}
	inCart := StateInCart
	if err := s.UpdateItem(ctx, me, other, bought, "u1", ItemPatch{State: &inCart}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinishTrip(ctx, "u1", FinishInput{BookedOn: "2026-12-11",
		CheckoutInput: CheckoutInput{ReceiptMode: ReceiptSingle}}, testNow); err != nil {
		t.Fatal(err)
	}
	if got := pantryState(t, s, me, oil); got != PantryStocked {
		t.Errorf("after buying: %q, want stocked", got)
	}
	if items, _ := s.Items(ctx, me, list); len(items) != 0 {
		t.Errorf("the pantry's request stays: %+v", items)
	}
}
