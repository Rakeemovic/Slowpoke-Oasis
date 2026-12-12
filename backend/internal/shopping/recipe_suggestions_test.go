package shopping

import (
	"context"
	"testing"
)

// M6: recipes using articles with a rest come first by how many they use;
// archived recipes and other scopes are not suggested.
func TestRecipeSuggestions(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me, home := Scope{UserID: "u1"}, Scope{HouseholdID: "h1"}
	list := newList(t, s, me, "Weekly")
	cream, _ := newArticle(t, s, me, NewArticle{Name: "Cream", Dimension: "volume", Product: &NewProduct{PackageAmount: 200}})
	spinach, _ := newArticle(t, s, me, NewArticle{Name: "Spinach", Dimension: "mass", Product: &NewProduct{PackageAmount: 500}})
	rice, _ := newArticle(t, s, me, NewArticle{Name: "Rice", Dimension: "mass", Product: &NewProduct{PackageAmount: 1000}})
	for _, a := range []NewArticleItem{{ArticleID: cream, Amount: 150}, {ArticleID: spinach, Amount: 300}, {ArticleID: rice, Amount: 1000}} {
		if _, _, err := s.AddArticle(ctx, me, list, "u1", a, testNow); err != nil {
			t.Fatal(err)
		}
	}
	recipe := func(sc Scope, name string, articles ...string) string {
		t.Helper()
		var ings []IngredientInput
		for _, a := range articles {
			ings = append(ings, IngredientInput{ArticleID: a, Amount: 100})
		}
		id, err := s.CreateRecipe(ctx, sc, alice, RecipeInput{Name: name, Servings: 2, Ingredients: ings}, testNow)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	sauce := recipe(me, "Sauce", cream)
	lasagne := recipe(me, "Lasagne", rice, spinach, cream)
	recipe(me, "Plain rice", rice)
	old := recipe(me, "Old soup", cream)
	if err := s.UpdateRecipe(ctx, me, alice, old, RecipePatch{Archived: ptr(true)}, testNow); err != nil {
		t.Fatal(err)
	}
	homeRice, _ := newArticle(t, s, home, NewArticle{Name: "Rice", Dimension: "mass"})
	recipe(home, "Flat rice", homeRice)

	got, err := s.RecipeSuggestions(ctx, me, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].RecipeID != lasagne || len(got[0].Articles) != 2 || got[1].RecipeID != sauce {
		t.Errorf("suggestions: %+v", got)
	}
}
