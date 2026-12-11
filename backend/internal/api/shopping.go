package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
)

// shoppingListResponse is one shopping list.
type shoppingListResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
	Archived  bool   `json:"archived"`
}

// shoppingScope returns the scope in the path (rule S1): the household for
// /households/{household}/..., which every member may use, otherwise the
// logged-in user. Foreign households answer 404, like foreign ledgers.
func (s *Server) shoppingScope(w http.ResponseWriter, r *http.Request) (shopping.Scope, bool) {
	if householdID := r.PathValue("household"); householdID != "" {
		_, _, ok := s.requireHouseholdMember(w, r)
		return shopping.Scope{HouseholdID: householdID}, ok
	}
	userID, ok := s.requireUser(w, r)
	return shopping.Scope{UserID: userID}, ok
}

// GET /me/shopping-lists, GET /households/{household}/shopping-lists
func (s *Server) listShoppingLists(w http.ResponseWriter, r *http.Request) {
	scope, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	lists, err := s.shopping.Lists(r.Context(), scope, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]shoppingListResponse, len(lists))
	for i, l := range lists {
		out[i] = shoppingListResponse{ID: l.ID, Name: l.Name, IsDefault: l.IsDefault, Archived: l.Archived}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/shopping-lists, POST /households/{household}/shopping-lists
func (s *Server) createShoppingList(w http.ResponseWriter, r *http.Request) {
	scope, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.shopping.CreateList(r.Context(), scope, req.Name, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH /me/shopping-lists/{list}, PATCH /households/{household}/shopping-lists/{list}
func (s *Server) updateShoppingList(w http.ResponseWriter, r *http.Request) {
	scope, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name      *string `json:"name"`
		Archived  *bool   `json:"archived"`
		IsDefault *bool   `json:"is_default"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := shopping.ListPatch{Name: req.Name, Archived: req.Archived, Default: req.IsDefault}
	noContentOrFail(w, s.shopping.UpdateList(r.Context(), scope, r.PathValue("list"), patch, s.now()))
}
