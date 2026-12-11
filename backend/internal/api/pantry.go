package api

import "net/http"

type pantryItemResponse struct {
	ArticleID   string `json:"article_id"`
	ArticleName string `json:"article_name"`
	State       string `json:"state"`
	Quantity    *int64 `json:"quantity"`
	UpdatedBy   string `json:"updated_by"`
	UpdatedAt   string `json:"updated_at"`
}

// GET .../pantry: out first, then low, then stocked (rule I1).
func (s *Server) listPantry(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	items, err := s.shopping.Pantry(r.Context(), scope)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]pantryItemResponse, len(items))
	for i, p := range items {
		out[i] = pantryItemResponse{ArticleID: p.ArticleID, ArticleName: p.ArticleName, State: p.State,
			Quantity: p.Quantity, UpdatedBy: p.UpdatedBy, UpdatedAt: p.UpdatedAt}
	}
	writeJSON(w, http.StatusOK, out)
}

// PUT .../pantry/{article}: the article becomes a pantry item, stocked (I1).
func (s *Server) addToPantry(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	if err := s.shopping.AddToPantry(r.Context(), scope, r.PathValue("article"), actor.UserID, s.now()); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PATCH .../pantry/{article} {"state": "stocked" | "low" | "out"} (I2, I3).
func (s *Server) setPantryState(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		State string `json:"state"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	err := s.shopping.SetPantryState(r.Context(), scope, r.PathValue("article"), req.State, actor.UserID, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE .../pantry/{article}: the article is no pantry item anymore.
func (s *Server) removeFromPantry(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	if err := s.shopping.RemoveFromPantry(r.Context(), scope, r.PathValue("article")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
