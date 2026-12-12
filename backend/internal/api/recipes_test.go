package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// M1-M3, M8: recipes over HTTP, with their status codes.
func TestRecipeEndpoints(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	flour := createArticle(t, h, "/me/articles", token, map[string]any{"name": "Flour", "dimension": "mass"})

	rec := doToken(t, h, http.MethodPost, "/me/recipes", token, map[string]any{
		"name": "Bread", "servings": 2,
		"ingredients": []map[string]any{{"article_id": flour, "amount": 1, "unit": "kg"}},
		"steps":       []string{"Mix", "Bake"},
	})
	expectStatus(t, "create", rec.Code, http.StatusCreated)
	id := decodeID(t, rec.Body.Bytes())

	rec = doToken(t, h, http.MethodGet, "/me/recipes/"+id, token, nil)
	expectStatus(t, "get", rec.Code, http.StatusOK)
	var got recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Ingredients) != 1 ||
		got.Ingredients[0].Amount != 1000 || got.Ingredients[0].ArticleName != "Flour" || len(got.Steps) != 2 {
		t.Errorf("recipe %s (%v)", rec.Body, err)
	}

	rec = doToken(t, h, http.MethodPatch, "/me/recipes/"+id, token, map[string]any{"servings": 0})
	expectStatus(t, "invalid servings", rec.Code, http.StatusBadRequest)
	rec = doToken(t, h, http.MethodPatch, "/me/recipes/"+id, token, map[string]any{"archived": true})
	expectStatus(t, "archive", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodPatch, "/me/recipes/"+id, token, map[string]any{"name": "Rolls"})
	expectStatus(t, "change archived", rec.Code, http.StatusConflict)

	rec = doToken(t, h, http.MethodGet, "/me/recipes", token, nil)
	var list []recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 || !list[0].Archived {
		t.Errorf("list %s (%v)", rec.Body, err)
	}

	rec = doToken(t, h, http.MethodDelete, "/me/recipes/"+id, token, nil)
	expectStatus(t, "delete", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodGet, "/me/recipes/"+id, token, nil)
	expectStatus(t, "get deleted", rec.Code, http.StatusNotFound)
}
