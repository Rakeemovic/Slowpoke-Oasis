package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/ledger"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
)

// shoppingListResponse is one shopping list.
type shoppingListResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
	Archived  bool   `json:"archived"`
	// ShopID is null when the list names no shop.
	ShopID *string `json:"shop_id"`
}

// shoppingScope returns the scope in the path (rule S1): the household for
// /households/{household}/..., which every member may use, otherwise the
// logged-in user. Foreign households answer 404, like foreign ledgers.
// It also returns the acting member; in their own scope a user counts as owner.
func (s *Server) shoppingScope(w http.ResponseWriter, r *http.Request) (shopping.Scope, shopping.Actor, bool) {
	if householdID := r.PathValue("household"); householdID != "" {
		userID, role, ok := s.requireHouseholdMember(w, r)
		return shopping.Scope{HouseholdID: householdID}, shopping.Actor{UserID: userID, IsOwner: role == ledger.RoleOwner}, ok
	}
	userID, ok := s.requireUser(w, r)
	return shopping.Scope{UserID: userID}, shopping.Actor{UserID: userID, IsOwner: true}, ok
}

// GET /me/shopping-lists, GET /households/{household}/shopping-lists
func (s *Server) listShoppingLists(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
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
		out[i] = shoppingListResponse{ID: l.ID, Name: l.Name, IsDefault: l.IsDefault, Archived: l.Archived, ShopID: nullIfEmpty(l.ShopID)}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/shopping-lists, POST /households/{household}/shopping-lists
func (s *Server) createShoppingList(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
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
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name      *string `json:"name"`
		Archived  *bool   `json:"archived"`
		IsDefault *bool   `json:"is_default"`
		ShopID    *string `json:"shop_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := shopping.ListPatch{Name: req.Name, Archived: req.Archived, Default: req.IsDefault, ShopID: req.ShopID}
	noContentOrFail(w, s.shopping.UpdateList(r.Context(), scope, r.PathValue("list"), patch, s.now()))
}

// shoppingItemResponse is one item on a shopping list. Optional fields are null
// when not set.
type shoppingItemResponse struct {
	ID           string  `json:"id"`
	FreeText     string  `json:"free_text"`
	QuantityNote *string `json:"quantity_note"`
	Aisle        *string `json:"aisle"`
	State        string  `json:"state"`
	InCartBy     *string `json:"in_cart_by"`
	AddedBy      string  `json:"added_by"`
	// AddedDuringTrip is true for items their author added while shopping (B2).
	AddedDuringTrip bool `json:"added_during_trip"`
}

// GET .../shopping-lists/{list}/items
func (s *Server) listShoppingItems(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	items, err := s.shopping.Items(r.Context(), scope, r.PathValue("list"))
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]shoppingItemResponse, len(items))
	for i, it := range items {
		out[i] = shoppingItemResponse{
			ID: it.ID, FreeText: it.FreeText, QuantityNote: nullIfEmpty(it.QuantityNote),
			Aisle: nullIfEmpty(it.Aisle), State: it.State, InCartBy: nullIfEmpty(it.InCartBy), AddedBy: it.AddedBy,
			AddedDuringTrip: it.AddedDuringTrip,
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST .../shopping-lists/{list}/items
func (s *Server) createShoppingItem(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		FreeText     string `json:"free_text"`
		QuantityNote string `json:"quantity_note"`
		Aisle        string `json:"aisle"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	item := shopping.NewItem{FreeText: req.FreeText, QuantityNote: req.QuantityNote, Aisle: req.Aisle}
	id, err := s.shopping.CreateItem(r.Context(), scope, r.PathValue("list"), actor.UserID, item, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH .../shopping-lists/{list}/items/{item}
func (s *Server) updateShoppingItem(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		FreeText     *string `json:"free_text"`
		QuantityNote *string `json:"quantity_note"`
		Aisle        *string `json:"aisle"`
		State        *string `json:"state"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := shopping.ItemPatch{FreeText: req.FreeText, QuantityNote: req.QuantityNote, Aisle: req.Aisle, State: req.State}
	noContentOrFail(w, s.shopping.UpdateItem(r.Context(), scope, r.PathValue("list"), r.PathValue("item"), actor.UserID, patch))
}

// DELETE .../shopping-lists/{list}/items/{item}
func (s *Server) deleteShoppingItem(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	noContentOrFail(w, s.shopping.DeleteItem(r.Context(), scope, r.PathValue("list"), r.PathValue("item")))
}

// shoppingTripResponse is the user's open shopping trip.
type shoppingTripResponse struct {
	ID        string                     `json:"id"`
	StartedAt string                     `json:"started_at"`
	Lists     []shoppingTripListResponse `json:"lists"`
}

// shoppingTripListResponse is a list of the trip; HouseholdID is null for a
// personal list.
type shoppingTripListResponse struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	HouseholdID *string `json:"household_id"`
}

// POST /me/shopping-trip
func (s *Server) startShoppingTrip(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		ListIDs []string `json:"list_ids"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.shopping.StartTrip(r.Context(), userID, req.ListIDs, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// GET /me/shopping-trip
func (s *Server) getShoppingTrip(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	trip, err := s.shopping.OpenTrip(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return
	}
	out := shoppingTripResponse{ID: trip.ID, StartedAt: trip.StartedAt, Lists: make([]shoppingTripListResponse, len(trip.Lists))}
	for i, l := range trip.Lists {
		out.Lists[i] = shoppingTripListResponse{ID: l.ID, Name: l.Name, HouseholdID: nullIfEmpty(l.HouseholdID)}
	}
	writeJSON(w, http.StatusOK, out)
}

// DELETE /me/shopping-trip
func (s *Server) cancelShoppingTrip(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	noContentOrFail(w, s.shopping.CancelTrip(r.Context(), userID))
}

// shopResponse is a shop of a scope.
type shopResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Archived  bool   `json:"archived"`
	CreatedBy string `json:"created_by"`
}

// GET .../shops
func (s *Server) listShops(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	shops, err := s.shopping.Shops(r.Context(), scope)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]shopResponse, len(shops))
	for i, sh := range shops {
		out[i] = shopResponse{ID: sh.ID, Name: sh.Name, Archived: sh.Archived, CreatedBy: sh.CreatedBy}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST .../shops
func (s *Server) createShop(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.shopping.CreateShop(r.Context(), scope, actor, req.Name, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH .../shops/{shop}
func (s *Server) updateShop(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Archived *bool   `json:"archived"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	noContentOrFail(w, s.shopping.UpdateShop(r.Context(), scope, actor, r.PathValue("shop"), shopping.ShopPatch{Name: req.Name, Archived: req.Archived}))
}

// DELETE .../shops/{shop}: deletes, or archives while in use (rule C11).
func (s *Server) removeShop(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	archived, err := s.shopping.RemoveShop(r.Context(), scope, actor, r.PathValue("shop"), s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"archived": archived})
}
