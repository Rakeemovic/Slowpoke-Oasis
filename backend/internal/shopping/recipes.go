package shopping

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for recipes.
var (
	ErrRecipeNotFound      = errors.New("recipe not found")
	ErrInvalidRecipeName   = errors.New("recipe name must have between 1 and 100 characters")
	ErrInvalidServings     = errors.New("servings must be between 1 and 99")
	ErrInvalidRecipeNote   = errors.New("a recipe note has at most 2000 characters")
	ErrInvalidStep         = errors.New("a step has between 1 and 1000 characters")
	ErrTooManyIngredients  = errors.New("a recipe has at most 60 ingredients")
	ErrTooManySteps        = errors.New("a recipe has at most 50 steps")
	ErrDuplicateIngredient = errors.New("an article is an ingredient of a recipe at most once")
	ErrRecipeArchived      = errors.New("the recipe is archived; restore it first")
	ErrRecipeLimit         = errors.New("a scope has at most 500 recipes, archived ones included")
)

const (
	maxIngredients = 60
	maxSteps       = 50
	// maxRecipes keeps a scope's recipe list bounded; archived ones count too.
	maxRecipes = 500
)

// Recipe is a recipe of a scope (rules M1-M3). Ingredients and Steps are
// only filled by Recipe, not by Recipes.
type Recipe struct {
	ID          string
	Name        string
	Servings    int
	Note        string
	Archived    bool
	CreatedBy   string
	Ingredients []Ingredient
	Steps       []string
}

// Ingredient is an article of the recipe's scope. Amount is in the article's
// base unit, 0 meaning "to taste"; Unit is only how to show it (rule M2).
type Ingredient struct {
	ArticleID       string
	ArticleName     string
	ArticleArchived bool
	Amount          int64
	Unit            string
}

// IngredientInput names an article and its amount in Unit (empty = base unit).
type IngredientInput struct {
	ArticleID string
	Amount    int64
	Unit      string
}

// RecipeInput is a whole recipe as the app sends it.
type RecipeInput struct {
	Name        string
	Servings    int
	Note        string
	Ingredients []IngredientInput
	Steps       []string
}

// RecipePatch changes a recipe. Nil fields stay unchanged; ingredients and
// steps are replaced as a whole. Archived archives (true) or restores (false).
type RecipePatch struct {
	Name        *string
	Servings    *int
	Note        *string
	Ingredients *[]IngredientInput
	Steps       *[]string
	Archived    *bool
}

func (p RecipePatch) changesContent() bool {
	return p.Name != nil || p.Servings != nil || p.Note != nil || p.Ingredients != nil || p.Steps != nil
}

// Recipes returns the recipes of a scope, active ones first, by name.
func (s *Store) Recipes(ctx context.Context, sc Scope) ([]Recipe, error) {
	cond, arg := sc.where()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, servings, coalesce(note, ''), archived_at IS NOT NULL, created_by FROM recipe
		WHERE `+cond+` ORDER BY archived_at IS NOT NULL, lower(name), id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recipes := []Recipe{}
	for rows.Next() {
		var r Recipe
		if err := rows.Scan(&r.ID, &r.Name, &r.Servings, &r.Note, &r.Archived, &r.CreatedBy); err != nil {
			return nil, err
		}
		recipes = append(recipes, r)
	}
	return recipes, rows.Err()
}

// Recipe returns a recipe with its ingredients and steps, both in order.
func (s *Store) Recipe(ctx context.Context, sc Scope, recipeID string) (Recipe, error) {
	var r Recipe
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if r, err = recipeRow(ctx, tx, sc, recipeID); err != nil {
			return err
		}
		if r.Ingredients, err = ingredients(ctx, tx, recipeID); err != nil {
			return err
		}
		r.Steps, err = steps(ctx, tx, recipeID)
		return err
	})
	return r, err
}

// CreateRecipe adds a recipe to a scope and returns its ID.
func (s *Store) CreateRecipe(ctx context.Context, sc Scope, a Actor, in RecipeInput, now time.Time) (string, error) {
	name, note, err := cleanRecipe(in.Name, in.Servings, in.Note)
	if err != nil {
		return "", err
	}
	id := store.NewID()
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := insertRecipe(ctx, tx, sc, a, id, name, in.Servings, note, now); err != nil {
			return err
		}
		if err := replaceIngredients(ctx, tx, sc, id, in.Ingredients); err != nil {
			return err
		}
		return replaceSteps(ctx, tx, id, in.Steps)
	})
	return id, err
}

// insertRecipe adds a recipe row to a scope that has room for it (M1).
func insertRecipe(ctx context.Context, tx *sql.Tx, sc Scope, a Actor, id, name string, servings int, note string, now time.Time) error {
	cond, arg := sc.where()
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM recipe WHERE `+cond, arg).Scan(&count); err != nil {
		return err
	}
	if count >= maxRecipes {
		return ErrRecipeLimit
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO recipe (id, user_id, household_id, name, servings, note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, store.NullIfEmpty(sc.UserID), store.NullIfEmpty(sc.HouseholdID), name, servings,
		store.NullIfEmpty(note), a.UserID, store.Timestamp(now))
	return err
}

// UpdateRecipe changes, archives or restores a recipe. An archived recipe
// only changes together with its restore (409 otherwise); archiving and
// restoring are for the author and the household owner.
func (s *Store) UpdateRecipe(ctx context.Context, sc Scope, a Actor, recipeID string, p RecipePatch, now time.Time) error {
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := recipeRow(ctx, tx, sc, recipeID)
		if err != nil {
			return err
		}
		if p.Archived != nil && !a.mayRemove(current.CreatedBy) {
			return ErrNotCreator
		}
		restoring := p.Archived != nil && !*p.Archived
		if current.Archived && !restoring && p.changesContent() {
			return ErrRecipeArchived
		}
		if err := applyRecipeFields(ctx, tx, current, p); err != nil {
			return err
		}
		if p.Ingredients != nil {
			if err := replaceIngredients(ctx, tx, sc, recipeID, *p.Ingredients); err != nil {
				return err
			}
		}
		if p.Steps != nil {
			if err := replaceSteps(ctx, tx, recipeID, *p.Steps); err != nil {
				return err
			}
		}
		switch {
		case p.Archived == nil:
		case *p.Archived:
			_, err = tx.ExecContext(ctx,
				`UPDATE recipe SET archived_at = coalesce(archived_at, ?) WHERE id = ?`, store.Timestamp(now), recipeID)
		default:
			_, err = tx.ExecContext(ctx, `UPDATE recipe SET archived_at = NULL WHERE id = ?`, recipeID)
		}
		return err
	})
}

// applyRecipeFields writes the changed name, servings and note.
func applyRecipeFields(ctx context.Context, tx *sql.Tx, current Recipe, p RecipePatch) error {
	name, servings, note := current.Name, current.Servings, current.Note
	if p.Name != nil {
		name = *p.Name
	}
	if p.Servings != nil {
		servings = *p.Servings
	}
	if p.Note != nil {
		note = *p.Note
	}
	name, note, err := cleanRecipe(name, servings, note)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE recipe SET name = ?, servings = ?, note = ? WHERE id = ?`,
		name, servings, store.NullIfEmpty(note), current.ID)
	return err
}

// DeleteRecipe deletes a recipe for good. Sources it brought onto lists stay
// with their amounts and no longer name it (rule M8, foreign key ON DELETE SET NULL).
func (s *Store) DeleteRecipe(ctx context.Context, sc Scope, a Actor, recipeID string) error {
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := recipeRow(ctx, tx, sc, recipeID)
		if err != nil {
			return err
		}
		if !a.mayRemove(current.CreatedBy) {
			return ErrNotCreator
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM recipe WHERE id = ?`, recipeID)
		return err
	})
}

// cleanRecipe checks name, servings and note (rule M1) and trims them.
func cleanRecipe(name string, servings int, note string) (string, string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return "", "", ErrInvalidRecipeName
	}
	if servings < 1 || servings > 99 {
		return "", "", ErrInvalidServings
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 2000 {
		return "", "", ErrInvalidRecipeNote
	}
	return name, note, nil
}

// replaceIngredients sets a recipe's ingredients to in, in order (rule M2).
// Each must be an article of the scope, active unless the recipe already
// used it, so an archived article does not block saving the recipe.
func replaceIngredients(ctx context.Context, tx *sql.Tx, sc Scope, recipeID string, in []IngredientInput) error {
	if len(in) > maxIngredients {
		return ErrTooManyIngredients
	}
	had := map[string]bool{}
	current, err := ingredients(ctx, tx, recipeID)
	if err != nil {
		return err
	}
	for _, ing := range current {
		had[ing.ArticleID] = true
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recipe_ingredient WHERE recipe_id = ?`, recipeID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, ing := range in {
		if seen[ing.ArticleID] {
			return ErrDuplicateIngredient
		}
		seen[ing.ArticleID] = true
		amount, unit, err := ingredientAmount(ctx, tx, sc, ing, had[ing.ArticleID])
		if err != nil {
			return err
		}
		if err := insertIngredient(ctx, tx, sc, recipeID, i, ing.ArticleID, amount, unit); err != nil {
			return err
		}
	}
	return nil
}

// insertIngredient stores an ingredient with its amount in the base unit.
func insertIngredient(ctx context.Context, tx *sql.Tx, sc Scope, recipeID string, position int, articleID string, amount int64, unit string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO recipe_ingredient (recipe_id, article_id, user_id, household_id, position, amount, unit)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		recipeID, articleID, store.NullIfEmpty(sc.UserID), store.NullIfEmpty(sc.HouseholdID), position,
		amount, store.NullIfEmpty(unit))
	return err
}

// ingredientAmount checks the ingredient's article and converts its amount
// into the base unit (O1, O2). "To taste" (0) keeps no unit.
func ingredientAmount(ctx context.Context, tx *sql.Tx, sc Scope, in IngredientInput, used bool) (int64, string, error) {
	article, err := articleRow(ctx, tx, sc, in.ArticleID)
	if errors.Is(err, ErrArticleNotFound) {
		return 0, "", ErrInvalidArticle
	}
	if err != nil {
		return 0, "", err
	}
	if article.Archived && !used {
		return 0, "", ErrArticleArchived
	}
	if in.Amount < 0 || in.Amount > maxAmount {
		return 0, "", ErrInvalidAmount
	}
	if in.Amount == 0 {
		return 0, "", nil
	}
	amount, err := toBase(in.Amount, in.Unit, article)
	if err != nil {
		return 0, "", err
	}
	if amount > maxAmount {
		return 0, "", ErrInvalidAmount
	}
	return amount, in.Unit, nil
}

// replaceSteps sets a recipe's steps to texts, in order (rule M3).
func replaceSteps(ctx context.Context, tx *sql.Tx, recipeID string, texts []string) error {
	if len(texts) > maxSteps {
		return ErrTooManySteps
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recipe_step WHERE recipe_id = ?`, recipeID); err != nil {
		return err
	}
	for i, text := range texts {
		text = strings.TrimSpace(text)
		if n := utf8.RuneCountInString(text); n < 1 || n > 1000 {
			return ErrInvalidStep
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO recipe_step (recipe_id, position, text) VALUES (?, ?, ?)`, recipeID, i, text); err != nil {
			return err
		}
	}
	return nil
}

func recipeRow(ctx context.Context, tx *sql.Tx, sc Scope, recipeID string) (Recipe, error) {
	cond, arg := sc.where()
	var r Recipe
	err := tx.QueryRowContext(ctx, `
		SELECT id, name, servings, coalesce(note, ''), archived_at IS NOT NULL, created_by
		FROM recipe WHERE id = ? AND `+cond, recipeID, arg).
		Scan(&r.ID, &r.Name, &r.Servings, &r.Note, &r.Archived, &r.CreatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrRecipeNotFound
	}
	return r, err
}

func ingredients(ctx context.Context, tx *sql.Tx, recipeID string) ([]Ingredient, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT i.article_id, a.name, a.archived_at IS NOT NULL, i.amount, coalesce(i.unit, '')
		FROM recipe_ingredient i JOIN article a ON a.id = i.article_id
		WHERE i.recipe_id = ? ORDER BY i.position`, recipeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Ingredient{}
	for rows.Next() {
		var ing Ingredient
		if err := rows.Scan(&ing.ArticleID, &ing.ArticleName, &ing.ArticleArchived, &ing.Amount, &ing.Unit); err != nil {
			return nil, err
		}
		list = append(list, ing)
	}
	return list, rows.Err()
}

func steps(ctx context.Context, tx *sql.Tx, recipeID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT text FROM recipe_step WHERE recipe_id = ? ORDER BY position`, recipeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []string{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		list = append(list, text)
	}
	return list, rows.Err()
}
