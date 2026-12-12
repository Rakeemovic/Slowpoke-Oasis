package shopping

import (
	"context"
	"errors"
	"testing"
)

// M7: a copied recipe finds its articles by name in the target scope or
// copies them with their products; another dimension there means "to taste".
func TestCopyRecipe(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me, home := Scope{UserID: "u1"}, Scope{HouseholdID: "h1"}
	flour, _ := newArticle(t, s, home, NewArticle{Name: "Flour", Dimension: "mass", Product: &NewProduct{PackageAmount: 1000}})
	eggs, _ := newArticle(t, s, home, NewArticle{Name: "Eggs", Dimension: "count"})
	milk, _ := newArticle(t, s, home, NewArticle{Name: "Milk", Dimension: "volume"})
	myEggs, _ := newArticle(t, s, me, NewArticle{Name: "eggs", Dimension: "count"})
	myMilk, _ := newArticle(t, s, me, NewArticle{Name: "Milk", Dimension: "mass"})
	recipe, err := s.CreateRecipe(ctx, home, alice, RecipeInput{Name: "Pancakes", Servings: 2, Note: "Hot pan",
		Ingredients: []IngredientInput{{ArticleID: flour, Amount: 200}, {ArticleID: eggs, Amount: 2}, {ArticleID: milk, Amount: 300, Unit: "ml"}},
		Steps:       []string{"Mix", "Fry"}}, testNow)
	if err != nil {
		t.Fatal(err)
	}

	id, err := s.CopyRecipe(ctx, home, recipe, me, alice, testNow)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Recipe(ctx, me, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Pancakes" || r.Servings != 2 || r.Note != "Hot pan" || len(r.Steps) != 2 || len(r.Ingredients) != 3 {
		t.Fatalf("copy: %+v", r)
	}
	if r.Ingredients[0].ArticleID == flour || r.Ingredients[0].Amount != 200 ||
		r.Ingredients[1].ArticleID != myEggs || r.Ingredients[1].Amount != 2 ||
		r.Ingredients[2].ArticleID != myMilk || r.Ingredients[2].Amount != 0 || r.Ingredients[2].Unit != "" {
		t.Errorf("ingredients: %+v", r.Ingredients)
	}
	arts, _ := s.Articles(ctx, me)
	for _, a := range arts {
		if a.ID == r.Ingredients[0].ArticleID && (len(a.Products) != 1 || a.CategoryID != "") {
			t.Errorf("copied flour: %+v", a)
		}
	}
	if _, err := s.CopyRecipe(ctx, home, recipe, home, alice, testNow); !errors.Is(err, ErrSameScope) {
		t.Errorf("same scope: %v", err)
	}
}
