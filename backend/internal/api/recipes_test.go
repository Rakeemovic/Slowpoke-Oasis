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
		got.Ingredients[0].Amount != 1000 || got.Ingredients[0].ArticleName != "Flour" || len(got.Steps) != 2 ||
		got.Price == nil || got.Price.Servings != 2 || !got.Price.Incomplete {
		t.Errorf("recipe %s (%v)", rec.Body, err)
	}
	rec = doToken(t, h, http.MethodGet, "/me/recipes/"+id+"?servings=x", token, nil)
	expectStatus(t, "price for invalid servings", rec.Code, http.StatusBadRequest)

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

// M4, I5: putting a recipe on a list and taking it off again.
func TestRecipeOnListEndpoints(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	flour := createArticle(t, h, "/me/articles", token, map[string]any{"name": "Flour", "dimension": "mass"})
	salt := createArticle(t, h, "/me/articles", token, map[string]any{"name": "Salt", "dimension": "mass"})
	rec := doToken(t, h, http.MethodPost, "/me/recipes", token, map[string]any{"name": "Bread", "servings": 2,
		"ingredients": []map[string]any{{"article_id": flour, "amount": 500}, {"article_id": salt, "amount": 0}}})
	expectStatus(t, "create recipe", rec.Code, http.StatusCreated)
	recipe := decodeID(t, rec.Body.Bytes())
	list := createShoppingList(t, h, "/me/shopping-lists", token, "Baking")

	rec = doToken(t, h, http.MethodPost, "/me/shopping-lists/"+list+"/recipes", token,
		map[string]any{"recipe_id": recipe, "servings": 4})
	expectStatus(t, "add", rec.Code, http.StatusOK)
	var res map[string][]string
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || len(res["added"]) != 1 || len(res["to_taste"]) != 1 ||
		res["from_pantry"] == nil || res["archived"] == nil {
		t.Errorf("add result %s (%v)", rec.Body, err)
	}
	rec = doToken(t, h, http.MethodPost, "/me/shopping-lists/"+list+"/recipes", token,
		map[string]any{"recipe_id": recipe, "servings": 100})
	expectStatus(t, "too many servings", rec.Code, http.StatusBadRequest)

	// Flour has no product, so no rest and no suggestion.
	rec = doToken(t, h, http.MethodGet, "/me/shopping-lists/"+list+"/recipe-suggestions", token, nil)
	expectStatus(t, "suggestions", rec.Code, http.StatusOK)
	if body := rec.Body.String(); body != "[]\n" {
		t.Errorf("suggestions: %s", body)
	}

	rec = doToken(t, h, http.MethodDelete, "/me/shopping-lists/"+list+"/recipes/"+recipe, token, nil)
	expectStatus(t, "remove", rec.Code, http.StatusNoContent)
	rec = doToken(t, h, http.MethodGet, "/me/shopping-lists/"+list+"/items", token, nil)
	if body := rec.Body.String(); body != "[]\n" {
		t.Errorf("items after removing: %s", body)
	}

	// M7: copies into a household's scope, not into its own.
	rec = doToken(t, h, http.MethodPost, "/households", token, map[string]any{"name": "Flat"})
	household := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, "/me/recipes/"+recipe+"/copy", token, map[string]any{"household_id": household})
	expectStatus(t, "copy", rec.Code, http.StatusCreated)
	rec = doToken(t, h, http.MethodGet, "/households/"+household+"/recipes/"+decodeID(t, rec.Body.Bytes()), token, nil)
	expectStatus(t, "get copy", rec.Code, http.StatusOK)
	rec = doToken(t, h, http.MethodPost, "/me/recipes/"+recipe+"/copy", token, map[string]any{})
	expectStatus(t, "copy into the same scope", rec.Code, http.StatusBadRequest)
}
