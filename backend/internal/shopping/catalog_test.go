package shopping

import (
	"context"
	"errors"
	"testing"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

var alice = Actor{UserID: "u1", IsOwner: true}

// S3: a product only points to an article and a shop of its own scope.
func TestCatalogStaysInItsScope(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	personal, household := Scope{UserID: "u1"}, Scope{HouseholdID: "h1"}
	sharedID, _, err := s.CreateArticle(ctx, household, alice, NewArticle{Name: "Rice", Dimension: "mass"}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO shop (id, household_id, name, created_by, created_at) VALUES ('s1', 'h1', 'Market', 'u1', '')`); err != nil {
		t.Fatal(err)
	}

	// The app answers 404 or 400 before the database sees it ...
	if _, err := s.CreateProduct(ctx, personal, alice, sharedID, NewProduct{PackageAmount: 500}, testNow); !errors.Is(err, ErrArticleNotFound) {
		t.Errorf("product of a household article in the personal scope: %v", err)
	}
	mineID, _, err := s.CreateArticle(ctx, personal, alice, NewArticle{Name: "Rice", Dimension: "mass"}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProduct(ctx, personal, alice, mineID, NewProduct{PackageAmount: 500, ShopID: "s1"}, testNow); !errors.Is(err, ErrInvalidShop) {
		t.Errorf("personal product in a household shop: %v", err)
	}

	// ... and the composite foreign keys hold behind it.
	for _, q := range []string{
		`INSERT INTO product (id, article_id, user_id, package_amount, created_by, created_at) VALUES ('p1', '` + sharedID + `', 'u1', 1, 'u1', '')`,
		`INSERT INTO product (id, article_id, user_id, package_amount, shop_id, created_by, created_at) VALUES ('p2', '` + mineID + `', 'u1', 1, 's1', 'u1', '')`,
		`INSERT INTO shopping_list (id, user_id, name, shop_id, created_at) VALUES ('l1', 'u1', 'Weekly', 's1', '')`,
	} {
		if _, err := db.Exec(q); !store.IsConstraintViolation(err) {
			t.Errorf("%s: err %v, want constraint violation", q, err)
		}
	}
}

// C11, C8: in use, an article or product is archived, not deleted; the
// oldest active product takes over as the default.
func TestCatalogArchivesWhatIsInUse(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	sc := Scope{UserID: "u1"}
	articleID, firstID, err := s.CreateArticle(ctx, sc, alice,
		NewArticle{Name: "Milk", Dimension: "volume", Product: &NewProduct{PackageAmount: 1000}}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := s.CreateProduct(ctx, sc, alice, articleID, NewProduct{Name: "Oat", PackageAmount: 1000}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	listID, err := s.CreateList(ctx, sc, "Weekly", testNow)
	if err != nil {
		t.Fatal(err)
	}
	// Article items come with #140; until then the test writes one directly.
	if _, err := db.Exec(`INSERT INTO shopping_item (id, list_id, article_id, product_id, added_by, created_at)
		VALUES ('i1', ?, ?, ?, 'u1', '')`, listID, articleID, firstID); err != nil {
		t.Fatal(err)
	}

	archived, err := s.RemoveProduct(ctx, sc, alice, articleID, firstID, testNow)
	if err != nil || !archived {
		t.Fatalf("remove the product in use: archived %v, err %v", archived, err)
	}
	archived, err = s.RemoveArticle(ctx, sc, alice, articleID, testNow)
	if err != nil || !archived {
		t.Fatalf("remove the article in use: archived %v, err %v", archived, err)
	}
	articles, err := s.Articles(ctx, sc)
	if err != nil {
		t.Fatal(err)
	}
	a := articles[0]
	if !a.Archived || len(a.Products) != 2 || a.Products[0].ID != secondID || !a.Products[0].IsDefault ||
		!a.Products[1].Archived || a.Products[1].IsDefault {
		t.Errorf("after archiving: %+v, want the archived article with Oat as default", a)
	}

	// An archived article takes no new products until restored.
	if _, err := s.CreateProduct(ctx, sc, alice, articleID, NewProduct{PackageAmount: 500}, testNow); !errors.Is(err, ErrArticleArchived) {
		t.Errorf("product on an archived article: %v", err)
	}
}

// C9: history rows cannot be changed and go only with their product.
func TestPriceHistoryIsFixed(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	sc := Scope{UserID: "u1"}
	price := int64(250)
	articleID, productID, err := s.CreateArticle(ctx, sc, alice,
		NewArticle{Name: "Tea", Dimension: "count", Product: &NewProduct{PackageAmount: 20, PriceCents: &price}}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE product_price SET price_cents = 1`); !store.IsConstraintViolation(err) {
		t.Errorf("changing a history row: err %v, want constraint violation", err)
	}
	if _, err := s.RemoveProduct(ctx, sc, alice, articleID, productID, testNow); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow(`SELECT count(*) FROM product_price`).Scan(&left); err != nil || left != 0 {
		t.Errorf("history rows after deleting the product: %d, err %v", left, err)
	}
}

// C5: an article books to an active expense category of the ledger its scope
// books into; a category archived later stays on the article.
func TestArticleCategoryComesFromTheScopesLedger(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	personal, household := Scope{UserID: "u1"}, Scope{HouseholdID: "h1"}
	for _, q := range []string{
		`INSERT INTO ledger (id, name, user_id, is_primary, created_at) VALUES ('l-main', 'Personal', 'u1', 1, '')`,
		`INSERT INTO ledger (id, name, user_id, created_at) VALUES ('l-other', 'Savings', 'u1', '')`,
		`INSERT INTO ledger (id, name, household_id, created_at) VALUES ('l-home', 'Flat', 'h1', '')`,
		`INSERT INTO category (id, ledger_id, name) VALUES ('c-main', 'l-main', 'Groceries')`,
		`INSERT INTO category (id, ledger_id, name) VALUES ('c-other', 'l-other', 'Groceries')`,
		`INSERT INTO category (id, ledger_id, name) VALUES ('c-home', 'l-home', 'Groceries')`,
		`INSERT INTO category (id, ledger_id, name, is_income) VALUES ('c-salary', 'l-main', 'Salary', 1)`,
		`INSERT INTO category (id, ledger_id, name, archived) VALUES ('c-old', 'l-main', 'Old', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}

	refused := []struct {
		scope    Scope
		category string
		want     error
	}{
		{personal, "c-other", ErrInvalidCategory},  // not the primary ledger
		{personal, "c-home", ErrInvalidCategory},   // another scope's ledger
		{household, "c-main", ErrInvalidCategory},  // a member's personal ledger
		{personal, "c-salary", ErrInvalidCategory}, // income
		{personal, "nope", ErrInvalidCategory},
		{personal, "c-old", ErrCategoryArchived},
	}
	for _, r := range refused {
		_, _, err := s.CreateArticle(ctx, r.scope, alice, NewArticle{Name: "Rice", Dimension: "mass", CategoryID: r.category}, testNow)
		if !errors.Is(err, r.want) {
			t.Errorf("category %s in %+v: got %v, want %v", r.category, r.scope, err, r.want)
		}
	}

	if _, _, err := s.CreateArticle(ctx, household, alice, NewArticle{Name: "Rice", Dimension: "mass", CategoryID: "c-home"}, testNow); err != nil {
		t.Errorf("household category: %v", err)
	}
	id, _, err := s.CreateArticle(ctx, personal, alice, NewArticle{Name: "Rice", Dimension: "mass", CategoryID: "c-main"}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	category := func() string {
		a, err := s.Articles(ctx, personal)
		if err != nil {
			t.Fatal(err)
		}
		return a[0].CategoryID
	}
	if got := category(); got != "c-main" {
		t.Errorf("category = %q, want c-main", got)
	}

	// Archived later, the category stays while other fields change.
	if _, err := db.Exec(`UPDATE category SET archived = 1 WHERE id = 'c-main'`); err != nil {
		t.Fatal(err)
	}
	aisle := "pantry_goods"
	if err := s.UpdateArticle(ctx, personal, alice, id, ArticlePatch{Aisle: &aisle}); err != nil {
		t.Errorf("patch with an archived category kept: %v", err)
	}
	same := "c-main"
	if err := s.UpdateArticle(ctx, personal, alice, id, ArticlePatch{CategoryID: &same}); err != nil {
		t.Errorf("sending the unchanged category again: %v", err)
	}
	if got := category(); got != "c-main" {
		t.Errorf("category = %q, want c-main kept", got)
	}
	none := ""
	if err := s.UpdateArticle(ctx, personal, alice, id, ArticlePatch{CategoryID: &none}); err != nil {
		t.Fatal(err)
	}
	if got := category(); got != "" {
		t.Errorf("category = %q, want removed", got)
	}
}
