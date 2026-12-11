package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/ledger"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
)

// estimateLineResponse is a number of packages of one product.
type estimateLineResponse struct {
	ProductID     string `json:"product_id"`
	PackageAmount int64  `json:"package_amount"`
	Count         int    `json:"count"`
	PriceCents    *int64 `json:"price_cents"`
}

// itemEstimateResponse is the plan for one item (O5, O6); free-text items
// have no packages and a null cost.
type itemEstimateResponse struct {
	ItemID    string                 `json:"item_id"`
	Packages  []estimateLineResponse `json:"packages"`
	Bought    int64                  `json:"bought"`
	Rest      int64                  `json:"rest"`
	CostCents *int64                 `json:"cost_cents"`
}

// categoryEstimateResponse is the estimate of one category next to what is
// left of its budget this month (plan minus actual, null without a plan, O8).
type categoryEstimateResponse struct {
	CategoryID      string `json:"category_id"`
	EstimateCents   int64  `json:"estimate_cents"`
	BudgetLeftCents *int64 `json:"budget_left_cents"`
}

type estimateSafeToSpend struct {
	AmountCents int64 `json:"amount_cents"`
	PerDayCents int64 `json:"per_day_cents"`
}

// GET .../shopping-lists/{list}/estimate?date=
func (s *Server) shoppingEstimate(w http.ResponseWriter, r *http.Request) {
	scope, _, ok := s.shoppingScope(w, r)
	if !ok {
		return
	}
	today, ok := s.today(w, r)
	if !ok {
		return
	}
	est, err := s.shopping.Estimate(r.Context(), scope, r.PathValue("list"))
	if err != nil {
		fail(w, err)
		return
	}

	out := struct {
		LedgerID           *string                    `json:"ledger_id"`
		Items              []itemEstimateResponse     `json:"items"`
		Categories         []categoryEstimateResponse `json:"categories"`
		UncategorizedCents int64                      `json:"uncategorized_cents"`
		UnpricedItems      []string                   `json:"unpriced_items"`
		TotalCents         int64                      `json:"total_cents"`
		SafeToSpend        *estimateSafeToSpend       `json:"safe_to_spend"`
	}{
		LedgerID: nullIfEmpty(est.LedgerID), Items: make([]itemEstimateResponse, len(est.Items)),
		Categories: make([]categoryEstimateResponse, len(est.Categories)), UncategorizedCents: est.UncategorizedCents,
		UnpricedItems: append([]string{}, est.UnpricedItems...), TotalCents: est.TotalCents,
	}
	for i, it := range est.Items {
		out.Items[i] = itemEstimateFrom(it)
	}
	left := map[string]*int64{}
	if est.LedgerID != "" {
		b, err := s.store.Budget(r.Context(), ledger.BudgetQuery{LedgerID: est.LedgerID, Today: today})
		if err != nil {
			fail(w, err)
			return
		}
		for _, c := range b.Categories {
			if c.PlannedCents != 0 {
				rest := c.PlannedCents - c.ActualCents
				left[c.CategoryID] = &rest
			}
		}
		sts, err := s.store.SafeToSpend(r.Context(), est.LedgerID, today)
		if err != nil {
			fail(w, err)
			return
		}
		out.SafeToSpend = &estimateSafeToSpend{AmountCents: sts.AmountCents, PerDayCents: sts.PerDayCents}
	}
	for i, c := range est.Categories {
		out.Categories[i] = categoryEstimateResponse{CategoryID: c.CategoryID, EstimateCents: c.Cents, BudgetLeftCents: left[c.CategoryID]}
	}
	writeJSON(w, http.StatusOK, out)
}

func itemEstimateFrom(it shopping.ItemEstimate) itemEstimateResponse {
	out := itemEstimateResponse{
		ItemID: it.ItemID, Packages: make([]estimateLineResponse, len(it.Lines)),
		Bought: it.Bought, Rest: it.Rest, CostCents: it.CostCents,
	}
	for i, l := range it.Lines {
		out.Packages[i] = estimateLineResponse{
			ProductID: l.ProductID, PackageAmount: l.PackageAmount, Count: l.Count, PriceCents: l.PriceCents,
		}
	}
	return out
}
