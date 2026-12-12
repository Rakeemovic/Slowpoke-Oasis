package shopping

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// RecipeOnList reports what adding a recipe to a list did, by article ID
// (rules M4, I5): Added got a recipe source; the others were left out.
type RecipeOnList struct {
	Added      []string
	FromPantry []string
	ToTaste    []string
	Archived   []string
}

// AddRecipeToList puts an active recipe of the scope on an active list of
// the same scope for servings (0 = the recipe's own). Each ingredient gets a
// recipe source with its amount scaled to servings, rounded up, on the
// article's item, which is created if needed (rule M4); the same recipe twice
// gives two sources. Ingredients "to taste", of archived articles or covered
// by the pantry (I5) are left out and reported.
func (s *Store) AddRecipeToList(ctx context.Context, sc Scope, listID, recipeID, userID string, servings int, now time.Time) (RecipeOnList, error) {
	out := RecipeOnList{Added: []string{}, FromPantry: []string{}, ToTaste: []string{}, Archived: []string{}}
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, sc, listID); err != nil {
			return err
		}
		recipe, err := recipeRow(ctx, tx, sc, recipeID)
		if err != nil {
			return err
		}
		if recipe.Archived {
			return ErrRecipeArchived
		}
		if servings == 0 {
			servings = recipe.Servings
		}
		if servings < 1 || servings > 99 {
			return ErrInvalidServings
		}
		ings, err := ingredients(ctx, tx, recipeID)
		if err != nil {
			return err
		}
		duringTrip, err := onTrip(ctx, tx, userID, listID)
		if err != nil {
			return err
		}
		stock := pantryStates{tx}
		for _, ing := range ings {
			covered, err := stock.Covers(ctx, ing.ArticleID)
			switch {
			case err != nil:
				return err
			case ing.Amount == 0:
				out.ToTaste = append(out.ToTaste, ing.ArticleID)
				continue
			case ing.ArticleArchived:
				out.Archived = append(out.Archived, ing.ArticleID)
				continue
			case covered:
				out.FromPantry = append(out.FromPantry, ing.ArticleID)
				continue
			}
			amount := min(scaleUp(ing.Amount, servings, recipe.Servings), maxAmount)
			itemID, err := articleItemOn(ctx, tx, listID, ing.ArticleID, userID, duringTrip, now)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO shopping_item_source (id, item_id, kind, amount, recipe_id, servings)
				VALUES (?, ?, 'recipe', ?, ?, ?)`, store.NewID(), itemID, amount, recipeID, servings); err != nil {
				return err
			}
			if err := syncNeed(ctx, tx, itemID); err != nil {
				return err
			}
			out.Added = append(out.Added, ing.ArticleID)
		}
		return nil
	})
	return out, err
}

// RemoveRecipeFromList takes every source of the recipe off an active list
// of the scope; an item left without any source goes too, unless it is in a
// cart. The recipe may be archived.
func (s *Store) RemoveRecipeFromList(ctx context.Context, sc Scope, listID, recipeID string) error {
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, sc, listID); err != nil {
			return err
		}
		if _, err := recipeRow(ctx, tx, sc, recipeID); err != nil {
			return err
		}
		items := `SELECT item_id FROM shopping_item_source
			WHERE kind = 'recipe' AND recipe_id = ? AND item_id IN (SELECT id FROM shopping_item WHERE list_id = ?)`
		ids, err := queryIDs(ctx, tx, items, recipeID, listID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shopping_item_source
			WHERE kind = 'recipe' AND recipe_id = ? AND item_id IN (SELECT id FROM shopping_item WHERE list_id = ?)`,
			recipeID, listID); err != nil {
			return err
		}
		return afterSourcesRemoved(ctx, tx, ids)
	})
}

// scaleUp returns amount × servings ÷ of, rounded up (rule M4).
func scaleUp(amount int64, servings, of int) int64 {
	return (amount*int64(servings) + int64(of) - 1) / int64(of)
}

// articleItemOn returns the article's item on the list, putting the article
// there without amounts if it is not yet (rule S9).
func articleItemOn(ctx context.Context, tx *sql.Tx, listID, articleID, userID string, duringTrip bool, now time.Time) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM shopping_item WHERE list_id = ? AND article_id = ?`,
		listID, articleID).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	if err := checkRoom(ctx, tx, listID); err != nil {
		return "", err
	}
	return insertArticleItem(ctx, tx, listID, articleID, userID, duringTrip, now)
}

// insertArticleItem puts an article on a list without amounts or sources.
func insertArticleItem(ctx context.Context, tx *sql.Tx, listID, articleID, userID string, duringTrip bool, now time.Time) (string, error) {
	id := store.NewID()
	_, err := tx.ExecContext(ctx, `
		INSERT INTO shopping_item (id, list_id, article_id, added_by, added_during_trip, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, listID, articleID, userID, duringTrip, store.Timestamp(now))
	return id, err
}

// afterSourcesRemoved deletes those of the items that have no source left,
// unless they are in a cart, and recomputes the need of the others.
func afterSourcesRemoved(ctx context.Context, tx *sql.Tx, itemIDs []string) error {
	for _, id := range itemIDs {
		res, err := tx.ExecContext(ctx, `
			DELETE FROM shopping_item WHERE id = ? AND state != 'in_cart'
			AND NOT EXISTS (SELECT 1 FROM shopping_item_source s WHERE s.item_id = shopping_item.id)`, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if err := syncNeed(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// queryIDs returns the first column of a query's rows.
func queryIDs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
