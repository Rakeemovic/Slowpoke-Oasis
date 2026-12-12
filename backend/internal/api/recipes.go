package api

import (
	"net/http"
	"strconv"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
)

type ingredientJSON struct {
	ArticleID string `json:"article_id"`
	Amount    int64  `json:"amount"`
	Unit      string `json:"unit,omitempty"`
}

type ingredientResponse struct {
	ingredientJSON
	ArticleName     string `json:"article_name"`
	ArticleArchived bool   `json:"article_archived"`
}

type recipeResponse struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Servings    int                  `json:"servings"`
	Note        string               `json:"note,omitempty"`
	Archived    bool                 `json:"archived"`
	CreatedBy   string               `json:"created_by"`
	Ingredients []ingredientResponse `json:"ingredients,omitempty"`
	Steps       []string             `json:"steps,omitempty"`
	Price       *recipePriceJSON     `json:"price,omitempty"`
}

// recipePriceJSON is a recipe's price (rule M5), only in the detail.
type recipePriceJSON struct {
	Servings        int   `json:"servings"`
	PerServingCents int64 `json:"per_serving_cents"`
	PurchaseCents   int64 `json:"purchase_cents"`
	Incomplete      bool  `json:"incomplete"`
}

func toRecipeResponse(r shopping.Recipe) recipeResponse {
	out := recipeResponse{ID: r.ID, Name: r.Name, Servings: r.Servings, Note: r.Note, Archived: r.Archived,
		CreatedBy: r.CreatedBy, Steps: r.Steps}
	for _, ing := range r.Ingredients {
		out.Ingredients = append(out.Ingredients, ingredientResponse{
			ingredientJSON:  ingredientJSON{ArticleID: ing.ArticleID, Amount: ing.Amount, Unit: ing.Unit},
			ArticleName:     ing.ArticleName,
			ArticleArchived: ing.ArticleArchived,
		})
	}
	return out
}

func ingredientInputs(in []ingredientJSON) []shopping.IngredientInput {
	out := make([]shopping.IngredientInput, len(in))
	for i, ing := range in {
		out[i] = shopping.IngredientInput{ArticleID: ing.ArticleID, Amount: ing.Amount, Unit: ing.Unit}
	}
	return out
}

// GET .../recipes: active first, by name, without ingredients and steps.
func (s *Server) listRecipes(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	recipes, err := s.shopping.Recipes(r.Context(), scope)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]recipeResponse, len(recipes))
	for i, rc := range recipes {
		out[i] = toRecipeResponse(rc)
	}
	writeJSON(w, http.StatusOK, out)
}

// GET .../recipes/{recipe}?servings=: with ingredients and steps in order
// and the price for servings, by default the recipe's own (rule M5).
func (s *Server) getRecipe(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	servings := 0
	if v := r.URL.Query().Get("servings"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			fail(w, shopping.ErrInvalidServings)
			return
		}
		servings = n
	}
	recipe, err := s.shopping.Recipe(r.Context(), scope, r.PathValue("recipe"))
	if err != nil {
		fail(w, err)
		return
	}
	price, err := s.shopping.RecipePrice(r.Context(), scope, recipe.ID, servings)
	if err != nil {
		fail(w, err)
		return
	}
	out := toRecipeResponse(recipe)
	out.Price = &recipePriceJSON{Servings: price.Servings, PerServingCents: price.PerServingCents,
		PurchaseCents: price.PurchaseCents, Incomplete: price.Incomplete}
	writeJSON(w, http.StatusOK, out)
}

// POST .../recipes with the whole recipe (rules M1-M3).
func (s *Server) createRecipe(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name        string           `json:"name"`
		Servings    int              `json:"servings"`
		Note        string           `json:"note"`
		Ingredients []ingredientJSON `json:"ingredients"`
		Steps       []string         `json:"steps"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.shopping.CreateRecipe(r.Context(), scope, actor, shopping.RecipeInput{
		Name: req.Name, Servings: req.Servings, Note: req.Note,
		Ingredients: ingredientInputs(req.Ingredients), Steps: req.Steps,
	}, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH .../recipes/{recipe}: given fields change; ingredients and steps are
// replaced as a whole; "archived" archives or restores.
func (s *Server) updateRecipe(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name        *string           `json:"name"`
		Servings    *int              `json:"servings"`
		Note        *string           `json:"note"`
		Ingredients *[]ingredientJSON `json:"ingredients"`
		Steps       *[]string         `json:"steps"`
		Archived    *bool             `json:"archived"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := shopping.RecipePatch{Name: req.Name, Servings: req.Servings, Note: req.Note, Steps: req.Steps,
		Archived: req.Archived}
	if req.Ingredients != nil {
		inputs := ingredientInputs(*req.Ingredients)
		patch.Ingredients = &inputs
	}
	noContentOrFail(w, s.shopping.UpdateRecipe(r.Context(), scope, actor, r.PathValue("recipe"), patch, s.now()))
}

// DELETE .../recipes/{recipe}: deletes for good; list sources stay (M8).
func (s *Server) deleteRecipe(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	noContentOrFail(w, s.shopping.DeleteRecipe(r.Context(), scope, actor, r.PathValue("recipe")))
}

// POST .../shopping-lists/{list}/recipes: puts a recipe on the list (rules
// M4, I5) and reports per article what happened.
func (s *Server) addRecipeToList(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		RecipeID string `json:"recipe_id"`
		Servings int    `json:"servings"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.shopping.AddRecipeToList(r.Context(), scope, r.PathValue("list"), req.RecipeID, actor.UserID,
		req.Servings, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{
		"added": res.Added, "from_pantry": res.FromPantry, "to_taste": res.ToTaste, "archived": res.Archived,
	})
}

// DELETE .../shopping-lists/{list}/recipes/{recipe}: takes all its sources
// off the list.
func (s *Server) removeRecipeFromList(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	noContentOrFail(w, s.shopping.RemoveRecipeFromList(r.Context(), scope, r.PathValue("list"), r.PathValue("recipe")))
}

// GET .../shopping-lists/{list}/recipe-suggestions: recipes that use up the
// rests of the list's items (rule M6).
func (s *Server) recipeSuggestions(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	suggestions, err := s.shopping.RecipeSuggestions(r.Context(), scope, r.PathValue("list"))
	if err != nil {
		fail(w, err)
		return
	}
	type suggestion struct {
		RecipeID string   `json:"recipe_id"`
		Name     string   `json:"name"`
		Servings int      `json:"servings"`
		Articles []string `json:"article_ids"`
	}
	out := make([]suggestion, len(suggestions))
	for i, sg := range suggestions {
		out[i] = suggestion{RecipeID: sg.RecipeID, Name: sg.Name, Servings: sg.Servings, Articles: sg.Articles}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST .../recipes/{recipe}/copy {"household_id"}: copies the recipe into
// that household's scope, or the user's own without one (rule M7).
func (s *Server) copyRecipe(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		HouseholdID string `json:"household_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	target, targetActor, ok := s.targetScope(w, r, actor.UserID, req.HouseholdID)
	if !ok {
		return
	}
	id, err := s.shopping.CopyRecipe(r.Context(), scope, r.PathValue("recipe"), target, targetActor, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}
