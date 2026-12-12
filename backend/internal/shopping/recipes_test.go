package shopping

import (
	"context"
	"errors"
	"testing"
)

func ptr[T any](v T) *T { return &v }

// M1-M3: a recipe stores amounts in the base unit with the unit to show, "to
// taste" without one, and its steps in order; its scope keeps it to itself.
func TestRecipeKeepsIngredientsAndSteps(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	flour, _ := newArticle(t, s, me, NewArticle{Name: "Flour", Dimension: "mass"})
	salt, _ := newArticle(t, s, me, NewArticle{Name: "Salt", Dimension: "mass"})

	id, err := s.CreateRecipe(ctx, me, alice, RecipeInput{
		Name: " Bread ", Servings: 4,
		Ingredients: []IngredientInput{{ArticleID: flour, Amount: 1, Unit: "kg"}, {ArticleID: salt}},
		Steps:       []string{"Mix", " Bake "},
	}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Recipe(ctx, me, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Bread" || len(r.Ingredients) != 2 || r.Ingredients[0].Amount != 1000 || r.Ingredients[0].Unit != "kg" ||
		r.Ingredients[1].Amount != 0 || r.Ingredients[1].Unit != "" || len(r.Steps) != 2 || r.Steps[1] != "Bake" {
		t.Errorf("recipe: %+v", r)
	}
	if _, err := s.Recipe(ctx, Scope{HouseholdID: "h1"}, id); !errors.Is(err, ErrRecipeNotFound) {
		t.Errorf("recipe from another scope: %v", err)
	}

	for name, in := range map[string]struct {
		input RecipeInput
		want  error
	}{
		"twice":       {RecipeInput{Name: "x", Servings: 1, Ingredients: []IngredientInput{{ArticleID: salt}, {ArticleID: salt}}}, ErrDuplicateIngredient},
		"wrong unit":  {RecipeInput{Name: "x", Servings: 1, Ingredients: []IngredientInput{{ArticleID: flour, Amount: 1, Unit: "l"}}}, ErrInvalidUnit},
		"servings":    {RecipeInput{Name: "x", Servings: 100}, ErrInvalidServings},
		"empty step":  {RecipeInput{Name: "x", Servings: 1, Steps: []string{" "}}, ErrInvalidStep},
		"unknown":     {RecipeInput{Name: "x", Servings: 1, Ingredients: []IngredientInput{{ArticleID: "nope"}}}, ErrInvalidArticle},
		"name length": {RecipeInput{Name: "", Servings: 1}, ErrInvalidRecipeName},
	} {
		if _, err := s.CreateRecipe(ctx, me, alice, in.input, testNow); !errors.Is(err, in.want) {
			t.Errorf("%s: %v, want %v", name, err, in.want)
		}
	}
}

// C11, C2: an article a recipe uses is archived instead of deleted and keeps
// its dimension; the recipe may keep it, a new recipe may not take it.
func TestRecipeIngredientsReferToTheCatalog(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	me := Scope{UserID: "u1"}
	oil, _ := newArticle(t, s, me, NewArticle{Name: "Oil", Dimension: "volume"})
	id, err := s.CreateRecipe(ctx, me, alice, RecipeInput{Name: "Salad", Servings: 2,
		Ingredients: []IngredientInput{{ArticleID: oil, Amount: 2, Unit: "tbsp"}}}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateArticle(ctx, me, alice, oil, ArticlePatch{Dimension: ptr("count")}); !errors.Is(err, ErrDimensionInUse) {
		t.Errorf("dimension change: %v, want ErrDimensionInUse", err)
	}
	if archived, err := s.RemoveArticle(ctx, me, alice, oil, testNow); err != nil || !archived {
		t.Fatalf("remove: archived %v, %v", archived, err)
	}
	same := []IngredientInput{{ArticleID: oil, Amount: 30}}
	if err := s.UpdateRecipe(ctx, me, alice, id, RecipePatch{Ingredients: &same}, testNow); err != nil {
		t.Errorf("keeping an archived ingredient: %v", err)
	}
	if _, err := s.CreateRecipe(ctx, me, alice, RecipeInput{Name: "Other", Servings: 1, Ingredients: same}, testNow); !errors.Is(err, ErrArticleArchived) {
		t.Errorf("new recipe with an archived article: %v", err)
	}
}

// Archived recipes are read-only until restored; only the author or the
// owner archives, restores or deletes.
func TestArchivingAndDeletingRecipes(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	home := Scope{HouseholdID: "h1"}
	id, err := s.CreateRecipe(ctx, home, alice, RecipeInput{Name: "Soup", Servings: 2}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	bob := Actor{UserID: "u2"}
	if err := s.UpdateRecipe(ctx, home, bob, id, RecipePatch{Archived: ptr(true)}, testNow); !errors.Is(err, ErrNotCreator) {
		t.Errorf("archive by another member: %v", err)
	}
	if err := s.DeleteRecipe(ctx, home, bob, id); !errors.Is(err, ErrNotCreator) {
		t.Errorf("delete by another member: %v", err)
	}
	if err := s.UpdateRecipe(ctx, home, alice, id, RecipePatch{Archived: ptr(true)}, testNow); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateRecipe(ctx, home, alice, id, RecipePatch{Servings: ptr(3)}, testNow); !errors.Is(err, ErrRecipeArchived) {
		t.Errorf("change while archived: %v", err)
	}
	if err := s.UpdateRecipe(ctx, home, alice, id, RecipePatch{Archived: ptr(false), Servings: ptr(3)}, testNow); err != nil {
		t.Errorf("restore with a change: %v", err)
	}

	// M8: a list source of the recipe stays with its amount when it goes.
	list := newList(t, s, home, "Flat")
	carrots, _ := newArticle(t, s, home, NewArticle{Name: "Carrots", Dimension: "mass"})
	item, _, _ := s.AddArticle(ctx, home, list, "u1", NewArticleItem{ArticleID: carrots}, testNow)
	if _, err := db.Exec(`INSERT INTO shopping_item_source (id, item_id, kind, amount, recipe_id, servings)
		VALUES ('src', ?, 'recipe', 400, ?, 2)`, item, id); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRecipe(ctx, home, alice, id); err != nil {
		t.Fatal(err)
	}
	var amount int64
	var recipeID *string
	if err := db.QueryRow(`SELECT amount, recipe_id FROM shopping_item_source WHERE id = 'src'`).Scan(&amount, &recipeID); err != nil || amount != 400 || recipeID != nil {
		t.Errorf("source after delete: amount %d, recipe %v, %v", amount, recipeID, err)
	}
}

// S12: moving an item into another scope turns its recipe sources into its
// manual source, as recipes stay in their scope.
func TestMovingTurnsRecipeSourcesManual(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	me, home := Scope{UserID: "u1"}, Scope{HouseholdID: "h1"}
	mine, shared := newList(t, s, me, "Weekly"), newList(t, s, home, "Flat")
	rice, _ := newArticle(t, s, home, NewArticle{Name: "Rice", Dimension: "mass"})
	recipe, _ := s.CreateRecipe(ctx, home, alice, RecipeInput{Name: "Risotto", Servings: 2}, testNow)
	item, _, _ := s.AddArticle(ctx, home, shared, "u1", NewArticleItem{ArticleID: rice, Amount: 100}, testNow)
	if _, err := db.Exec(`INSERT INTO shopping_item_source (id, item_id, kind, amount, recipe_id, servings)
		VALUES ('src', ?, 'recipe', 300, ?, 2)`, item, recipe); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveItem(ctx, home, shared, item, me, mine, alice, testNow); err != nil {
		t.Fatal(err)
	}
	it := itemByID(t, s, me, mine, item)
	if need(it) != 400 || len(it.Sources) != 1 || it.Sources[0].Kind != "manual" {
		t.Errorf("moved item: need %d, sources %+v; want one manual source of 400 g", need(it), it.Sources)
	}
}
