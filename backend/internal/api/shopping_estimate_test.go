package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// O7, O8: the estimate sums the list per category next to the remaining
// budget of the month and the ledger's safe to spend.
func TestShoppingEstimateOverHTTP(t *testing.T) {
	h := newTestHandler(t)
	_, token := register(t, h, "bob")
	rec := doToken(t, h, http.MethodGet, "/me", token, nil)
	ledgerID := decodeField(t, rec.Body.Bytes(), "personal_ledger_id")
	groceries := listCategoriesOf(t, h, token, ledgerID)["Groceries"].ID
	rec = doToken(t, h, http.MethodGet, "/ledgers/"+ledgerID+"/balance?date=2026-12-11", token, nil)
	mainPot := decodeField(t, rec.Body.Bytes(), "default_pot_id")
	rec = doToken(t, h, http.MethodPut, "/ledgers/"+ledgerID+"/pots/"+mainPot+"/lines/"+groceries+"?date=2026-12-11", token,
		map[string]any{"amount_cents": 5000, "scope": "this_month"})
	expectStatus(t, "plan groceries", rec.Code, http.StatusNoContent)

	rice := createArticle(t, h, "/me/articles", token, map[string]any{
		"name": "Rice", "dimension": "mass", "category_id": groceries,
		"product": map[string]any{"package_amount": 500, "price_cents": 120},
	})
	list := shoppingLists(t, h, "/me/shopping-lists", token)[0].ID
	addShoppingItem(t, h, "/me/shopping-lists/"+list+"/items", token, map[string]any{"article_id": rice, "amount": 1, "unit": "kg"})

	rec = doToken(t, h, http.MethodGet, "/me/shopping-lists/"+list+"/estimate?date=2026-12-11", token, nil)
	expectStatus(t, "estimate", rec.Code, http.StatusOK)
	var est struct {
		Items []struct {
			Packages []struct {
				Count int `json:"count"`
			} `json:"packages"`
			Rest int64 `json:"rest"`
		} `json:"items"`
		Categories  []categoryEstimateResponse `json:"categories"`
		TotalCents  int64                      `json:"total_cents"`
		SafeToSpend *estimateSafeToSpend       `json:"safe_to_spend"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &est); err != nil {
		t.Fatal(err)
	}
	if len(est.Items) != 1 || est.Items[0].Packages[0].Count != 2 || est.Items[0].Rest != 0 || est.TotalCents != 240 {
		t.Errorf("estimate: %s", rec.Body)
	}
	if len(est.Categories) != 1 || est.Categories[0].EstimateCents != 240 ||
		est.Categories[0].BudgetLeftCents == nil || *est.Categories[0].BudgetLeftCents != 5000 || est.SafeToSpend == nil {
		t.Errorf("budget: %s", rec.Body)
	}
}
