package shopping

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// M4, I5: a recipe puts its scaled ingredients on a list as recipe sources;
// "to taste", archived and pantry-covered ones stay off. Removing it takes
// its sources back and items left without one.
func TestRecipeOnAList(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	list := newList(t, s, me, "Weekly")
	pasta, _ := newArticle(t, s, me, NewArticle{Name: "Pasta", Dimension: "mass"})
	cream, _ := newArticle(t, s, me, NewArticle{Name: "Cream", Dimension: "volume"})
	salt, _ := newArticle(t, s, me, NewArticle{Name: "Salt", Dimension: "mass"})
	oil, _ := newArticle(t, s, me, NewArticle{Name: "Oil", Dimension: "volume"})
	cheese, _ := newArticle(t, s, me, NewArticle{Name: "Cheese", Dimension: "mass"})
	recipe, err := s.CreateRecipe(ctx, me, alice, RecipeInput{Name: "Pasta", Servings: 3, Ingredients: []IngredientInput{
		{ArticleID: pasta, Amount: 250}, {ArticleID: cream, Amount: 100}, {ArticleID: salt},
		{ArticleID: oil, Amount: 10}, {ArticleID: cheese, Amount: 50},
	}}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddToPantry(ctx, me, oil, "u1", testNow); err != nil {
		t.Fatal(err)
	}
	if archived, err := s.RemoveArticle(ctx, me, alice, cheese, testNow); err != nil || !archived {
		t.Fatalf("archive cheese: %v %v", archived, err)
	}
	// Cream is on the list already, by hand.
	creamItem, _, _ := s.AddArticle(ctx, me, list, "u1", NewArticleItem{ArticleID: cream, Amount: 200}, testNow)

	res, err := s.AddRecipeToList(ctx, me, list, recipe, "u1", 2, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Added, []string{pasta, cream}) || !slices.Equal(res.ToTaste, []string{salt}) ||
		!slices.Equal(res.FromPantry, []string{oil}) || !slices.Equal(res.Archived, []string{cheese}) {
		t.Errorf("result: %+v", res)
	}
	// Twice, with the recipe's own servings: a second source.
	if _, err := s.AddRecipeToList(ctx, me, list, recipe, "u1", 0, testNow); err != nil {
		t.Fatal(err)
	}
	items, _ := s.Items(ctx, me, list)
	if len(items) != 2 {
		t.Fatalf("items: %+v", items)
	}
	var pastaItem Item
	for _, it := range items {
		if it.ArticleID == pasta {
			pastaItem = it
		}
	}
	// 250 × 2 ÷ 3 = 166.7 → 167, plus 250 for 3 servings.
	if need(pastaItem) != 417 || !slices.Equal(sourceKinds(pastaItem), []string{"recipe", "recipe"}) {
		t.Errorf("pasta: need %d, sources %+v", need(pastaItem), pastaItem.Sources)
	}
	if it := itemByID(t, s, me, list, creamItem); need(it) != 200+67+100 {
		t.Errorf("cream need %d, want 367", need(it))
	}

	if err := s.RemoveRecipeFromList(ctx, me, list, recipe); err != nil {
		t.Fatal(err)
	}
	items, _ = s.Items(ctx, me, list)
	if len(items) != 1 || items[0].ID != creamItem || need(items[0]) != 200 {
		t.Errorf("after removing: %+v", items)
	}

	if _, err := s.AddRecipeToList(ctx, me, list, recipe, "u1", 100, testNow); !errors.Is(err, ErrInvalidServings) {
		t.Errorf("100 servings: %v", err)
	}
	if _, err := s.AddRecipeToList(ctx, Scope{HouseholdID: "h1"}, newList(t, s, Scope{HouseholdID: "h1"}, "Flat"),
		recipe, "u1", 0, testNow); !errors.Is(err, ErrRecipeNotFound) {
		t.Errorf("recipe of another scope: %v", err)
	}
	if err := s.UpdateRecipe(ctx, me, alice, recipe, RecipePatch{Archived: ptr(true)}, testNow); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddRecipeToList(ctx, me, list, recipe, "u1", 0, testNow); !errors.Is(err, ErrRecipeArchived) {
		t.Errorf("archived recipe: %v", err)
	}
}
