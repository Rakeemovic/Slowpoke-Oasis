package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
)

// nullable is a JSON field that tells a missing field (Set false) from null
// (Set true, Value nil), for values where zero is valid, like a price.
type nullable[T any] struct {
	Set   bool
	Value *T
}

func (n *nullable[T]) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		return nil
	}
	n.Value = new(T)
	return json.Unmarshal(data, n.Value)
}

// articleResponse is an article of the catalog with its products. Optional
// fields are null when not set.
type articleResponse struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Dimension  string            `json:"dimension"`
	PieceGrams *int              `json:"piece_grams"`
	Aisle      *string           `json:"aisle"`
	CategoryID *string           `json:"category_id"`
	Archived   bool              `json:"archived"`
	CreatedBy  string            `json:"created_by"`
	Products   []productResponse `json:"products"`
}

// productResponse is a product; a null name means the article's name, a null
// price an unknown one.
type productResponse struct {
	ID            string  `json:"id"`
	Name          *string `json:"name"`
	PackageAmount int64   `json:"package_amount"`
	PriceCents    *int64  `json:"price_cents"`
	ShopID        *string `json:"shop_id"`
	IsDefault     bool    `json:"is_default"`
	Archived      bool    `json:"archived"`
	CreatedBy     string  `json:"created_by"`
}

// productRequest is a product to add.
type productRequest struct {
	Name          string `json:"name"`
	PackageAmount int64  `json:"package_amount"`
	PriceCents    *int64 `json:"price_cents"`
	ShopID        string `json:"shop_id"`
}

func (p productRequest) product() shopping.NewProduct {
	return shopping.NewProduct{Name: p.Name, PackageAmount: p.PackageAmount, PriceCents: p.PriceCents, ShopID: p.ShopID}
}

// failCatalog answers a used article name with the existing article (rule
// C1), any other error as usual.
func failCatalog(w http.ResponseWriter, err error) {
	var used *shopping.ArticleNameUsedError
	if errors.As(err, &used) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": used.Error(), "article_id": used.ArticleID})
		return
	}
	fail(w, err)
}

// GET .../articles
func (s *Server) listArticles(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	articles, err := s.shopping.Articles(r.Context(), scope)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]articleResponse, len(articles))
	for i, a := range articles {
		out[i] = articleResponse{
			ID: a.ID, Name: a.Name, Dimension: a.Dimension, PieceGrams: nullIfZeroInt(a.PieceGrams),
			Aisle: nullIfEmpty(a.Aisle), CategoryID: nullIfEmpty(a.CategoryID), Archived: a.Archived, CreatedBy: a.CreatedBy,
			Products: make([]productResponse, len(a.Products)),
		}
		for j, p := range a.Products {
			out[i].Products[j] = productResponse{
				ID: p.ID, Name: nullIfEmpty(p.Name), PackageAmount: p.PackageAmount, PriceCents: p.PriceCents,
				ShopID: nullIfEmpty(p.ShopID), IsDefault: p.IsDefault, Archived: p.Archived, CreatedBy: p.CreatedBy,
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST .../articles, optionally with the first product.
func (s *Server) createArticle(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name       string          `json:"name"`
		Dimension  string          `json:"dimension"`
		PieceGrams int             `json:"piece_grams"`
		Aisle      string          `json:"aisle"`
		CategoryID string          `json:"category_id"`
		Product    *productRequest `json:"product"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	in := shopping.NewArticle{
		Name: req.Name, Dimension: req.Dimension, PieceGrams: req.PieceGrams, Aisle: req.Aisle, CategoryID: req.CategoryID,
	}
	if req.Product != nil {
		product := req.Product.product()
		in.Product = &product
	}
	articleID, productID, err := s.shopping.CreateArticle(r.Context(), scope, actor, in, s.now())
	if err != nil {
		failCatalog(w, err)
		return
	}
	out := map[string]string{"id": articleID}
	if productID != "" {
		out["product_id"] = productID
	}
	writeJSON(w, http.StatusCreated, out)
}

// PATCH .../articles/{article}
func (s *Server) updateArticle(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name       *string `json:"name"`
		Dimension  *string `json:"dimension"`
		PieceGrams *int    `json:"piece_grams"`
		Aisle      *string `json:"aisle"`
		CategoryID *string `json:"category_id"`
		Archived   *bool   `json:"archived"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := shopping.ArticlePatch{
		Name: req.Name, Dimension: req.Dimension, PieceGrams: req.PieceGrams, Aisle: req.Aisle,
		CategoryID: req.CategoryID, Archived: req.Archived,
	}
	if err := s.shopping.UpdateArticle(r.Context(), scope, actor, r.PathValue("article"), patch); err != nil {
		failCatalog(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE .../articles/{article}: deletes, or archives while in use (rule C11).
func (s *Server) removeArticle(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	archived, err := s.shopping.RemoveArticle(r.Context(), scope, actor, r.PathValue("article"), s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"archived": archived})
}

// POST .../articles/{article}/copy into the catalog of the household in
// "household_id" or, without one, of the user (rule S3): 201 for a new copy,
// 200 when an article of that name is used.
func (s *Server) copyArticle(w http.ResponseWriter, r *http.Request) {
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
	id, created, err := s.shopping.CopyArticle(r.Context(), scope, r.PathValue("article"), target, targetActor, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"id": id, "created": created})
}

// POST .../articles/{article}/products
func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req productRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.shopping.CreateProduct(r.Context(), scope, actor, r.PathValue("article"), req.product(), s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH .../articles/{article}/products/{product}. "price_cents": null makes
// the price unknown; an empty name or shop removes it.
func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	var req struct {
		Name          *string         `json:"name"`
		PackageAmount *int64          `json:"package_amount"`
		PriceCents    nullable[int64] `json:"price_cents"`
		ShopID        *string         `json:"shop_id"`
		IsDefault     *bool           `json:"is_default"`
		Archived      *bool           `json:"archived"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := shopping.ProductPatch{
		Name: req.Name, PackageAmount: req.PackageAmount, SetPrice: req.PriceCents.Set, PriceCents: req.PriceCents.Value,
		ShopID: req.ShopID, Default: req.IsDefault, Archived: req.Archived,
	}
	noContentOrFail(w, s.shopping.UpdateProduct(r.Context(), scope, actor, r.PathValue("article"), r.PathValue("product"), patch, s.now()))
}

// DELETE .../articles/{article}/products/{product}: deletes, or archives while in use (rule C11).
func (s *Server) removeProduct(w http.ResponseWriter, r *http.Request) {
	scope, actor, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	archived, err := s.shopping.RemoveProduct(r.Context(), scope, actor, r.PathValue("article"), r.PathValue("product"), s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"archived": archived})
}

func nullIfZeroInt(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

// priceResponse is one price change; a null price became unknown.
type priceResponse struct {
	PriceCents *int64 `json:"price_cents"`
	ChangedAt  string `json:"changed_at"`
	ChangedBy  string `json:"changed_by"`
}

// GET .../articles/{article}/products/{product}/prices, oldest first (rule C9).
func (s *Server) listProductPrices(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	prices, err := s.shopping.Prices(r.Context(), scope, r.PathValue("article"), r.PathValue("product"))
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]priceResponse, len(prices))
	for i, p := range prices {
		out[i] = priceResponse{PriceCents: p.PriceCents, ChangedAt: p.ChangedAt, ChangedBy: p.ChangedBy}
	}
	writeJSON(w, http.StatusOK, out)
}
