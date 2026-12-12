package shopping

import (
	"context"
	"database/sql"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// CopyRecipe copies a recipe with its ingredients and steps into another
// scope and returns the copy's ID (rule M7). Each ingredient's article is
// found there by name, restored if archived, or copied with its active
// products and without a category (like CopyArticle). An ingredient whose
// article there measures in another dimension becomes "to taste". The copy
// is active, also of an archived recipe.
func (s *Store) CopyRecipe(ctx context.Context, from Scope, recipeID string, to Scope, a Actor, now time.Time) (string, error) {
	if from == to {
		return "", ErrSameScope
	}
	id := store.NewID()
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		r, err := recipeRow(ctx, tx, from, recipeID)
		if err != nil {
			return err
		}
		ings, err := ingredients(ctx, tx, recipeID)
		if err != nil {
			return err
		}
		texts, err := steps(ctx, tx, recipeID)
		if err != nil {
			return err
		}
		if err := insertRecipe(ctx, tx, to, a, id, r.Name, r.Servings, r.Note, now); err != nil {
			return err
		}
		for i, ing := range ings {
			source, err := articleRow(ctx, tx, from, ing.ArticleID)
			if err != nil {
				return err
			}
			articleID, _, err := articleIn(ctx, tx, source, to, a, now)
			if err != nil {
				return err
			}
			target, err := articleRow(ctx, tx, to, articleID)
			if err != nil {
				return err
			}
			amount, unit := ing.Amount, ing.Unit
			if target.Dimension != source.Dimension {
				amount, unit = 0, ""
			}
			if err := insertIngredient(ctx, tx, to, id, i, articleID, amount, unit); err != nil {
				return err
			}
		}
		return replaceSteps(ctx, tx, id, texts)
	})
	return id, err
}
