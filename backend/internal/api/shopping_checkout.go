package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/shopping"
)

// checkoutRequest is what the shopper corrects before booking (B4-B6).
type checkoutRequest struct {
	ReceiptMode string `json:"receipt_mode"`
	Items       []struct {
		ItemID      string `json:"item_id"`
		PaidCents   *int64 `json:"paid_cents"`
		CategoryID  string `json:"category_id"`
		Spontaneous *bool  `json:"spontaneous"`
		// Only used when finishing (B7, B11); the preview checks them.
		PriceFromNowOn bool `json:"price_from_now_on"`
		AddToCatalog   bool `json:"add_to_catalog"`
	} `json:"items"`
	Receipts []struct {
		LedgerID    string `json:"ledger_id"`
		TotalCents  *int64 `json:"total_cents"`
		CategoryID  string `json:"category_id"`
		Spontaneous bool   `json:"spontaneous"`
	} `json:"receipts"`
	LedgerDifferences []ledgerAmountJSON `json:"ledger_differences"`
}

type ledgerAmountJSON struct {
	LedgerID string `json:"ledger_id"`
	Cents    int64  `json:"cents"`
}

func (req checkoutRequest) input() shopping.CheckoutInput {
	in := shopping.CheckoutInput{ReceiptMode: req.ReceiptMode}
	for _, it := range req.Items {
		in.Items = append(in.Items, shopping.ItemCorrection{
			ItemID: it.ItemID, PaidCents: it.PaidCents, CategoryID: it.CategoryID, Spontaneous: it.Spontaneous,
			PriceFromNowOn: it.PriceFromNowOn, AddToCatalog: it.AddToCatalog,
		})
	}
	for _, r := range req.Receipts {
		in.Receipts = append(in.Receipts, shopping.ReceiptInput{
			LedgerID: r.LedgerID, TotalCents: r.TotalCents, CategoryID: r.CategoryID, Spontaneous: r.Spontaneous,
		})
	}
	for _, d := range req.LedgerDifferences {
		in.LedgerDifferences = append(in.LedgerDifferences, shopping.LedgerAmount{LedgerID: d.LedgerID, Cents: d.Cents})
	}
	return in
}

// checkoutResponse is what finishing the trip would book.
type checkoutResponse struct {
	ReceiptMode string                    `json:"receipt_mode"`
	Items       []checkoutItemResponse    `json:"items"`
	Receipts    []checkoutReceiptResponse `json:"receipts"`
	Bookings    []checkoutBookingResponse `json:"bookings"`
	TotalCents  int64                     `json:"total_cents"`
}

type checkoutItemResponse struct {
	ItemID        string `json:"item_id"`
	ListID        string `json:"list_id"`
	LedgerID      string `json:"ledger_id"`
	CategoryID    string `json:"category_id"`
	Spontaneous   bool   `json:"spontaneous"`
	EstimateCents *int64 `json:"estimate_cents"`
	PaidCents     int64  `json:"paid_cents"`
}

type checkoutReceiptResponse struct {
	LedgerID        *string            `json:"ledger_id"`
	TotalCents      *int64             `json:"total_cents"`
	ItemsCents      int64              `json:"items_cents"`
	DifferenceCents int64              `json:"difference_cents"`
	Ledgers         []ledgerAmountJSON `json:"ledgers,omitempty"`
}

type checkoutBookingResponse struct {
	LedgerID        string `json:"ledger_id"`
	CategoryID      string `json:"category_id"`
	Spontaneous     bool   `json:"spontaneous"`
	ItemsCents      int64  `json:"items_cents"`
	DifferenceCents int64  `json:"difference_cents"`
	AmountCents     int64  `json:"amount_cents"`
}

// cartItemResponse is an in-cart item before corrections; category and
// estimate may be missing (B4).
type cartItemResponse struct {
	ItemID        string  `json:"item_id"`
	ListID        string  `json:"list_id"`
	LedgerID      string  `json:"ledger_id"`
	Name          string  `json:"name"`
	ArticleID     *string `json:"article_id"`
	CategoryID    *string `json:"category_id"`
	Spontaneous   bool    `json:"spontaneous"`
	EstimateCents *int64  `json:"estimate_cents"`
	OneProduct    bool    `json:"one_product"`
}

// GET /me/shopping-trip/cart
func (s *Server) shoppingCart(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	items, err := s.shopping.Cart(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]cartItemResponse, len(items))
	for i, it := range items {
		out[i] = cartItemResponse{
			ItemID: it.ItemID, ListID: it.ListID, LedgerID: it.LedgerID, Name: it.Name(),
			ArticleID: nullIfEmpty(it.ArticleID()), CategoryID: nullIfEmpty(it.CategoryID),
			Spontaneous: it.Spontaneous, EstimateCents: it.EstimateCents, OneProduct: it.OneProduct(),
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/shopping-trip/preview
func (s *Server) previewCheckout(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req checkoutRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	c, err := s.shopping.PreviewCheckout(r.Context(), userID, req.input())
	if err != nil {
		fail(w, err)
		return
	}
	out := newCheckoutResponse(c)
	writeJSON(w, http.StatusOK, out)
}

func newCheckoutResponse(c shopping.Checkout) checkoutResponse {
	out := checkoutResponse{ReceiptMode: c.ReceiptMode, TotalCents: c.TotalCents}
	for _, it := range c.Items {
		out.Items = append(out.Items, checkoutItemResponse{
			ItemID: it.ItemID, ListID: it.ListID, LedgerID: it.LedgerID, CategoryID: it.CategoryID,
			Spontaneous: it.Spontaneous, EstimateCents: it.EstimateCents, PaidCents: it.PaidCents,
		})
	}
	for _, rc := range c.Receipts {
		resp := checkoutReceiptResponse{LedgerID: nullIfEmpty(rc.LedgerID), TotalCents: rc.TotalCents,
			ItemsCents: rc.ItemsCents, DifferenceCents: rc.DifferenceCents}
		for _, l := range rc.Ledgers {
			resp.Ledgers = append(resp.Ledgers, ledgerAmountJSON{LedgerID: l.LedgerID, Cents: l.Cents})
		}
		out.Receipts = append(out.Receipts, resp)
	}
	for _, b := range c.Bookings {
		out.Bookings = append(out.Bookings, checkoutBookingResponse{
			LedgerID: b.LedgerID, CategoryID: b.CategoryID, Spontaneous: b.Spontaneous,
			ItemsCents: b.ItemsCents, DifferenceCents: b.DifferenceCents, AmountCents: b.AmountCents(),
		})
	}
	return out
}

// finishRequest is the checkout plus who paid each household's part (B8).
type finishRequest struct {
	checkoutRequest
	HouseholdPayments []struct {
		LedgerID string `json:"ledger_id"`
		Mode     string `json:"mode"`
	} `json:"household_payments"`
}

// finishResponse is what was booked: the checkout with the expense of each
// booking, and the transfers for parts the shopper paid personally.
type finishResponse struct {
	TripID string `json:"trip_id"`
	checkoutResponse
	TransactionIDs []string          `json:"transaction_ids"`
	Advances       []advanceResponse `json:"advances"`
}

type advanceResponse struct {
	LedgerID      string `json:"ledger_id"`
	AmountCents   int64  `json:"amount_cents"`
	TransactionID string `json:"transaction_id"`
}

// POST /me/shopping-trip/finish?date=YYYY-MM-DD
func (s *Server) finishShoppingTrip(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.today(w, r)
	if !ok {
		return
	}
	var req finishRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	in := shopping.FinishInput{CheckoutInput: req.input(), BookedOn: today}
	for _, p := range req.HouseholdPayments {
		in.HouseholdPayments = append(in.HouseholdPayments, shopping.HouseholdPayment{LedgerID: p.LedgerID, Mode: p.Mode})
	}
	f, err := s.shopping.FinishTrip(r.Context(), userID, in, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	out := finishResponse{TripID: f.TripID, checkoutResponse: newCheckoutResponse(f.Checkout),
		TransactionIDs: f.TransactionIDs, Advances: []advanceResponse{}}
	for _, a := range f.Advances {
		out.Advances = append(out.Advances, advanceResponse{LedgerID: a.LedgerID, AmountCents: a.AmountCents,
			TransactionID: a.TransactionID})
	}
	writeJSON(w, http.StatusOK, out)
}
