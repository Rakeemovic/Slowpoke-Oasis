package shopping

import (
	"context"
	"database/sql"
	"math/big"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// RecipePrice is what a recipe costs (rule M5). PerServingCents counts only
// what is used: each ingredient at the cheapest price per base unit of its
// active products. PurchaseCents is what buying the ingredients for Servings
// alone costs, by the optimization (O5). Incomplete marks a price that misses
// an ingredient without a known price; "to taste" ones are never priced.
type RecipePrice struct {
	Servings        int
	PerServingCents int64
	PurchaseCents   int64
	Incomplete      bool
}

// RecipePrice prices a recipe of the scope for servings (0 = its own).
func (s *Store) RecipePrice(ctx context.Context, sc Scope, recipeID string, servings int) (RecipePrice, error) {
	var price RecipePrice
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		recipe, err := recipeRow(ctx, tx, sc, recipeID)
		if err != nil {
			return err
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
		products, err := productsOf(ctx, tx, `SELECT article_id FROM recipe_ingredient WHERE recipe_id = ?`, recipeID)
		if err != nil {
			return err
		}
		price = priceRecipe(recipe.Servings, servings, ings, products)
		return nil
	})
	return price, err
}

// priceRecipe computes a RecipePrice; recipeServings is what the amounts are for.
func priceRecipe(recipeServings, servings int, ings []Ingredient, products map[string][]catalogProduct) RecipePrice {
	price := RecipePrice{Servings: servings}
	used := new(big.Rat)
	for _, ing := range ings {
		if ing.Amount == 0 {
			continue
		}
		cheapest := cheapestPerUnit(products[ing.ArticleID])
		if cheapest == nil {
			price.Incomplete = true
		} else {
			used.Add(used, new(big.Rat).Mul(cheapest, new(big.Rat).SetInt64(ing.Amount)))
		}
		plan := planItem(scaleUp(ing.Amount, servings, recipeServings), 0, "", products[ing.ArticleID], "")
		if plan.CostCents == nil {
			price.Incomplete = true
		} else {
			price.PurchaseCents += *plan.CostCents
		}
	}
	price.PerServingCents = roundHalfUp(used.Quo(used, new(big.Rat).SetInt64(int64(recipeServings))))
	return price
}

// cheapestPerUnit is the lowest price per base unit among the active products
// with a known price, nil without one.
func cheapestPerUnit(products []catalogProduct) *big.Rat {
	var best *big.Rat
	for _, p := range products {
		if p.archived || p.PriceCents == nil {
			continue
		}
		perUnit := big.NewRat(*p.PriceCents, p.PackageAmount)
		if best == nil || perUnit.Cmp(best) < 0 {
			best = perUnit
		}
	}
	return best
}

// roundHalfUp rounds a non-negative fraction to the nearest integer, halves up.
func roundHalfUp(r *big.Rat) int64 {
	num := new(big.Int).Mul(r.Num(), big.NewInt(2))
	num.Add(num, r.Denom())
	return num.Quo(num, new(big.Int).Mul(r.Denom(), big.NewInt(2))).Int64()
}
