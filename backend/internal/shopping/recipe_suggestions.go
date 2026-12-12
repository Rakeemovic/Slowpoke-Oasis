package shopping

import (
	"context"
	"slices"
	"strings"
)

// RecipeSuggestion is an active recipe that uses up rests of a list (rule
// M6): Articles are its ingredients whose items leave a rest.
type RecipeSuggestion struct {
	RecipeID string
	Name     string
	Servings int
	Articles []string
}

// RecipeSuggestions suggests the scope's active recipes that contain an
// article whose item on the list leaves a rest by the estimate (O6), the
// most such ingredients first, then by name.
func (s *Store) RecipeSuggestions(ctx context.Context, sc Scope, listID string) ([]RecipeSuggestion, error) {
	est, err := s.Estimate(ctx, sc, listID)
	if err != nil {
		return nil, err
	}
	var rests []any
	for _, it := range est.Items {
		if it.Rest > 0 {
			rests = append(rests, it.ArticleID)
		}
	}
	out := []RecipeSuggestion{}
	if len(rests) == 0 {
		return out, nil
	}
	cond, arg := sc.where()
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.name, r.servings, i.article_id
		FROM recipe r JOIN recipe_ingredient i ON i.recipe_id = r.id
		WHERE r.archived_at IS NULL AND r.`+cond+` AND i.article_id IN (?`+strings.Repeat(", ?", len(rests)-1)+`)
		ORDER BY r.id, i.position`, append([]any{arg}, rests...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r RecipeSuggestion
		var articleID string
		if err := rows.Scan(&r.RecipeID, &r.Name, &r.Servings, &articleID); err != nil {
			return nil, err
		}
		if n := len(out); n > 0 && out[n-1].RecipeID == r.RecipeID {
			out[n-1].Articles = append(out[n-1].Articles, articleID)
			continue
		}
		r.Articles = []string{articleID}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.SortStableFunc(out, func(a, b RecipeSuggestion) int {
		if d := len(b.Articles) - len(a.Articles); d != 0 {
			return d
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out, nil
}
