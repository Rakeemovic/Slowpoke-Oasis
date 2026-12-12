package shopping

import (
	"context"
	"math/big"
	"testing"
)

// M5: the price per serving counts what is used at the cheapest price per
// unit; the purchase price buys whole packages for the servings asked.
func TestRecipePrice(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	flour, _ := newArticle(t, s, me, NewArticle{Name: "Flour", Dimension: "mass",
		Product: &NewProduct{PackageAmount: 1000, PriceCents: ptr[int64](100)}})
	if _, err := s.CreateProduct(ctx, me, alice, flour, NewProduct{PackageAmount: 500, PriceCents: ptr[int64](80)}, testNow); err != nil {
		t.Fatal(err)
	}
	salt, _ := newArticle(t, s, me, NewArticle{Name: "Salt", Dimension: "mass"})
	recipe, err := s.CreateRecipe(ctx, me, alice, RecipeInput{Name: "Bread", Servings: 4,
		Ingredients: []IngredientInput{{ArticleID: flour, Amount: 600}, {ArticleID: salt}}}, testNow)
	if err != nil {
		t.Fatal(err)
	}

	for servings, want := range map[int]RecipePrice{
		0: {Servings: 4, PerServingCents: 15, PurchaseCents: 100},
		8: {Servings: 8, PerServingCents: 15, PurchaseCents: 180},
	} {
		got, err := s.RecipePrice(ctx, me, recipe, servings)
		if err != nil || got != want {
			t.Errorf("servings %d: %+v (%v), want %+v", servings, got, err, want)
		}
	}

	yeast, _ := newArticle(t, s, me, NewArticle{Name: "Yeast", Dimension: "count"})
	ings := []IngredientInput{{ArticleID: flour, Amount: 600}, {ArticleID: yeast, Amount: 1}}
	if err := s.UpdateRecipe(ctx, me, alice, recipe, RecipePatch{Ingredients: &ings}, testNow); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RecipePrice(ctx, me, recipe, 0)
	if !got.Incomplete || got.PerServingCents != 15 || got.PurchaseCents != 100 {
		t.Errorf("without a yeast price: %+v", got)
	}
}

func TestRoundHalfUp(t *testing.T) {
	for _, c := range []struct{ a, b, want int64 }{{5, 2, 3}, {7, 3, 2}, {8, 3, 3}, {0, 1, 0}} {
		if got := roundHalfUp(big.NewRat(c.a, c.b)); got != c.want {
			t.Errorf("%d/%d → %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
