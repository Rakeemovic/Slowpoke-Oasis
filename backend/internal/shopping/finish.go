package shopping

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/ledger"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for finishing a trip (rules B8-B12).
var (
	ErrInvalidHouseholdPayment = errors.New(`household_payments need a household ledger of the checkout and the mode "household_pot" or "personal"`)
	ErrNoPersonalLedger        = errors.New("you need a personal ledger to book your part or advance a household's")
)

// How a household's part was paid (rule B8).
const (
	PaidFromHouseholdPot = "household_pot"
	PaidPersonally       = "personal"
)

// FinishInput is the checkout plus what finishing decides.
type FinishInput struct {
	CheckoutInput
	// HouseholdPayments says per household ledger who paid; unnamed ones are
	// paid from the household's main pot.
	HouseholdPayments []HouseholdPayment
	// BookedOn is the app's date (YYYY-MM-DD).
	BookedOn string
}

// HouseholdPayment is how one household ledger's part was paid.
type HouseholdPayment struct {
	LedgerID string
	Mode     string
}

// Finished is what finishing the trip booked.
type Finished struct {
	TripID   string
	Checkout Checkout
	// TransactionIDs are the expenses, in the order of Checkout.Bookings.
	TransactionIDs []string
	// Advances are the transfers for households the shopper paid for.
	Advances []Advance
}

// Advance is a transfer from the shopper's personal ledger to a household
// ledger for its part of the trip (B8).
type Advance struct {
	LedgerID      string
	AmountCents   int64
	TransactionID string // the household's incoming leg
}

// FinishTrip books the user's open trip and ends it, all in one database
// transaction (B10): one expense per ledger, category and spontaneous flag
// (B9), transfers for households the shopper paid for (B8), and the bought
// items leave their lists (B11).
func (s *Store) FinishTrip(ctx context.Context, userID string, in FinishInput, now time.Time) (Finished, error) {
	var out Finished
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		tripID, err := openTripID(ctx, tx, userID)
		if err != nil {
			return err
		}
		items, err := checkoutItems(ctx, tx, userID, in.Items)
		if err != nil {
			return err
		}
		checkout, err := settle(items, in.CheckoutInput)
		if err != nil {
			return err
		}
		out = Finished{TripID: tripID, Checkout: checkout}
		advanced, err := advancedLedgers(items, in.HouseholdPayments)
		if err != nil {
			return err
		}
		if out.TransactionIDs, err = bookExpenses(ctx, tx, userID, tripID, checkout, in.BookedOn, now); err != nil {
			return err
		}
		if out.Advances, err = bookAdvances(ctx, tx, userID, checkout, advanced, in.BookedOn, now); err != nil {
			return err
		}
		if err := updateCatalog(ctx, tx, Actor{UserID: userID}, items, now); err != nil {
			return err
		}
		if err := keepBoughtItems(ctx, tx, tripID, items); err != nil {
			return err
		}
		if err := restockPantry(ctx, tx, userID, items, now); err != nil {
			return err
		}
		return endTrip(ctx, tx, userID, tripID, checkout, now)
	})
	return out, err
}

// advancedLedgers checks the household payments and returns the household
// ledgers the shopper paid for personally.
func advancedLedgers(items []CheckoutItem, payments []HouseholdPayment) (map[string]bool, error) {
	households := map[string]bool{}
	for _, it := range items {
		if it.scope.HouseholdID != "" {
			households[it.LedgerID] = true
		}
	}
	advanced := map[string]bool{}
	seen := map[string]bool{}
	for _, p := range payments {
		if !households[p.LedgerID] || seen[p.LedgerID] || (p.Mode != PaidFromHouseholdPot && p.Mode != PaidPersonally) {
			return nil, ErrInvalidHouseholdPayment
		}
		seen[p.LedgerID] = true
		advanced[p.LedgerID] = p.Mode == PaidPersonally
	}
	return advanced, nil
}

// bookExpenses books one expense per booking from the main pot of its ledger
// (B9); round-ups apply as for any expense (T10).
func bookExpenses(ctx context.Context, tx *sql.Tx, userID, tripID string, c Checkout, bookedOn string,
	now time.Time) ([]string, error) {
	ids := make([]string, len(c.Bookings))
	for i, b := range c.Bookings {
		if b.LedgerID == "" {
			return nil, ErrNoPersonalLedger
		}
		count := 0
		for _, it := range c.Items {
			if it.LedgerID == b.LedgerID && it.CategoryID == b.CategoryID && it.Spontaneous == b.Spontaneous {
				count++
			}
		}
		id, err := ledger.CreateTransactionTx(ctx, tx, ledger.NewTransaction{
			LedgerID: b.LedgerID, UserID: userID, Type: ledger.TypeExpense, CategoryID: b.CategoryID,
			AmountCents: b.AmountCents(), BookedOn: bookedOn, Note: shoppingNote(bookedOn, count),
			IsSpontaneous: b.Spontaneous, ShoppingTripID: tripID,
		}, now)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}

// bookAdvances moves each personally paid household part from the shopper's
// primary personal ledger to the household's main pot (B8, X14).
func bookAdvances(ctx context.Context, tx *sql.Tx, userID string, c Checkout, advanced map[string]bool,
	bookedOn string, now time.Time) ([]Advance, error) {
	var out []Advance
	at := map[string]int{}
	for _, b := range c.Bookings {
		if !advanced[b.LedgerID] {
			continue
		}
		i, ok := at[b.LedgerID]
		if !ok {
			i = len(out)
			at[b.LedgerID] = i
			out = append(out, Advance{LedgerID: b.LedgerID})
		}
		out[i].AmountCents += b.AmountCents()
	}
	var personal string
	if len(out) == 0 {
		return nil, nil
	}
	err := tx.QueryRowContext(ctx, `SELECT id FROM ledger WHERE user_id = ? AND is_primary = 1`, userID).Scan(&personal)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoPersonalLedger
	}
	if err != nil {
		return nil, err
	}
	for i, a := range out {
		_, inID, err := ledger.CreateLinkedTransferTx(ctx, tx, ledger.LinkedTransfer{
			UserID: userID, FromLedgerID: personal, ToLedgerID: a.LedgerID, AmountCents: a.AmountCents,
			BookedOn: bookedOn, Note: "Shopping " + dayMonth(bookedOn) + ", paid personally",
		}, now)
		if err != nil {
			return nil, err
		}
		out[i].TransactionID = inID
	}
	return out, nil
}

// updateCatalog applies what the shopper chose for the catalog: a price from
// now on (B7, from paid_cents only, never from the spread difference), the
// category chosen for an article without one (B9), and free text turned into
// an article of the list's scope without a product (B11). A free text whose
// name the scope already has keeps that article. New articles are written
// into items, so the trip keeps them.
func updateCatalog(ctx context.Context, tx *sql.Tx, a Actor, items []CheckoutItem, now time.Time) error {
	for i, it := range items {
		if it.priceFromNowOn {
			line := it.plan.Lines[0]
			price := (it.PaidCents + int64(line.Count)/2) / int64(line.Count)
			if err := setPrice(ctx, tx, a, line.ProductID, &price, now); err != nil {
				return err
			}
		}
		if it.articleID != "" && it.articleLacksCategory {
			if _, err := tx.ExecContext(ctx,
				`UPDATE article SET category_id = ? WHERE id = ?`, it.CategoryID, it.articleID); err != nil {
				return err
			}
		}
		if it.addToCatalog {
			id, err := addFreeText(ctx, tx, a, it, now)
			if err != nil {
				return err
			}
			items[i].articleID = id
		}
	}
	return nil
}

// addFreeText makes an article of a bought free-text item and returns its ID,
// or the ID of the scope's article of that name.
func addFreeText(ctx context.Context, tx *sql.Tx, a Actor, it CheckoutItem, now time.Time) (string, error) {
	name, err := cleanName(it.name, ErrInvalidArticleName)
	if err != nil {
		return "", err
	}
	in := NewArticle{Name: name, Dimension: "count", Aisle: it.aisle, CategoryID: it.CategoryID}
	id, _, err := insertArticle(ctx, tx, it.scope, a, name, in, NewProduct{}, now)
	var used *ArticleNameUsedError
	if errors.As(err, &used) {
		return used.ArticleID, nil
	}
	return id, err
}

// keepBoughtItems moves the bought items off their lists into the trip (B11).
func keepBoughtItems(ctx context.Context, tx *sql.Tx, tripID string, items []CheckoutItem) error {
	for _, it := range items {
		var productID any
		var packages, bought any
		if len(it.plan.Lines) == 1 {
			productID, packages = it.plan.Lines[0].ProductID, it.plan.Lines[0].Count
		}
		if it.plan.Bought > 0 {
			bought = it.plan.Bought
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shopping_trip_item (id, trip_id, article_id, name, product_id, packages, bought_amount,
			                                paid_cents, ledger_id, category_id, is_spontaneous)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			store.NewID(), tripID, store.NullIfEmpty(it.articleID), it.name, productID, packages, bought,
			it.PaidCents, it.LedgerID, it.CategoryID, it.Spontaneous); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shopping_item WHERE id = ?`, it.ItemID); err != nil {
			return err
		}
	}
	return nil
}

// endTrip finishes the trip: unavailable items of its lists are open again,
// the shopper's other items lose the during-trip mark, and the trip records
// its receipt mode and whether every receipt had a total (B11, B12).
func endTrip(ctx context.Context, tx *sql.Tx, userID, tripID string, c Checkout, now time.Time) error {
	reconciled := true
	for _, r := range c.Receipts {
		reconciled = reconciled && r.TotalCents != nil
	}
	lists := `list_id IN (SELECT list_id FROM shopping_trip_list WHERE trip_id = ?)`
	if _, err := tx.ExecContext(ctx,
		`UPDATE shopping_item SET state = 'open' WHERE state = 'unavailable' AND `+lists, tripID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE shopping_item SET added_during_trip = 0 WHERE added_by = ? AND `+lists, userID, tripID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE shopping_trip SET finished_at = ?, split_receipts = ?, reconciled = ? WHERE id = ?`,
		store.Timestamp(now), c.ReceiptMode == ReceiptSplit, reconciled, tripID)
	return err
}

// shoppingNote is the note of a trip's expense: "Shopping 11.12. (3 items)".
func shoppingNote(bookedOn string, items int) string {
	noun := "items"
	if items == 1 {
		noun = "item"
	}
	return fmt.Sprintf("Shopping %s (%d %s)", dayMonth(bookedOn), items, noun)
}

// dayMonth turns "2026-12-11" into "11.12."; the date is checked by the caller.
func dayMonth(date string) string {
	if len(date) != len("2026-12-11") {
		return date
	}
	return date[8:10] + "." + date[5:7] + "."
}
