package shopping

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for the checkout of a trip (rules B4-B6).
var (
	ErrCartEmpty          = errors.New("there is nothing in your cart to check out")
	ErrNotInCheckout      = errors.New("the item is not in your cart")
	ErrInvalidPaid        = errors.New("paid_cents must be from 1 to 100000000")
	ErrItemNeedsPrice     = errors.New("every item needs paid_cents when the estimate has no price")
	ErrItemNeedsCategory  = errors.New("every item needs a category_id when its product has none")
	ErrInvalidReceiptMode = errors.New(`receipt_mode must be "single" or "split"`)
	ErrInvalidReceipt     = errors.New("the receipts do not fit the receipt mode and the ledgers of the checkout")
	ErrInvalidTotal       = errors.New("total_cents must be from 1 to 100000000")
	ErrCheckoutTooLarge   = errors.New("a checkout may come to at most 100000000 cents")
	ErrLedgerDifferences  = errors.New("the differences per ledger must add up to the receipt's difference")
	ErrDifferenceTarget   = errors.New("the difference can only go to a booking of the receipt's ledger")
	ErrBookingNotPositive = errors.New("the receipt difference would leave a booking at zero or below")
	ErrPriceNotOneProduct = errors.New("a price from now on needs all packages of the item to be of one product")
	ErrCatalogOnlyText    = errors.New("only free-text items can be added to the catalog")
)

// Receipt modes (rule B5).
const (
	ReceiptSingle = "single"
	ReceiptSplit  = "split"
)

// maxCheckoutCents bounds paid amounts, receipt totals and the checkout (1,000,000 €), so
// spreading a difference cannot overflow.
const maxCheckoutCents = 100_000_000

// CheckoutInput is what the shopper corrects before booking. Items not named
// keep their estimate, their article's category and the during-trip mark as
// spontaneous flag.
type CheckoutInput struct {
	ReceiptMode string
	Items       []ItemCorrection
	// Receipts: at most one without a ledger for "single", at most one per
	// ledger for "split".
	Receipts []ReceiptInput
	// LedgerDifferences replaces the proportional split of a single
	// receipt's difference over the ledgers (B6).
	LedgerDifferences []LedgerAmount
}

// ItemCorrection changes what an item costs, where it is booked or whether
// it was spontaneous. Nil and empty fields keep the default.
type ItemCorrection struct {
	ItemID      string
	PaidCents   *int64
	CategoryID  string
	Spontaneous *bool
	// PriceFromNowOn makes paid_cents ÷ packages the product's price (B7).
	PriceFromNowOn bool
	// AddToCatalog turns a free-text item into an article (B11).
	AddToCatalog bool
}

// ReceiptInput is a receipt's total. With "split", CategoryID and
// Spontaneous may name one booking of the ledger that takes the whole
// difference instead of spreading it.
type ReceiptInput struct {
	LedgerID    string
	TotalCents  *int64
	CategoryID  string
	Spontaneous bool
}

// LedgerAmount is an amount for one ledger.
type LedgerAmount struct {
	LedgerID string
	Cents    int64
}

// Checkout is what finishing the trip would book (rules B4-B6). Nothing of
// it is stored.
type Checkout struct {
	ReceiptMode string
	Items       []CheckoutItem
	Receipts    []Receipt
	Bookings    []Booking
	TotalCents  int64
}

// CheckoutItem is an item in the shopper's cart with what was paid for it.
type CheckoutItem struct {
	ItemID        string
	ListID        string
	LedgerID      string
	CategoryID    string
	Spontaneous   bool
	EstimateCents *int64
	PaidCents     int64

	// What finishing the trip keeps of the item (B11).
	name      string
	articleID string
	aisle     string
	scope     Scope // of the item's list
	plan      Plan
	// Side effects of finishing (B7, B9, B11).
	priceFromNowOn       bool
	addToCatalog         bool
	articleLacksCategory bool
}

// Receipt is one receipt; LedgerID is empty for a single receipt. Without a
// total there is no difference. Ledgers splits a single receipt's
// difference over the ledgers.
type Receipt struct {
	LedgerID        string
	TotalCents      *int64
	ItemsCents      int64
	DifferenceCents int64
	Ledgers         []LedgerAmount
}

// Booking is one expense finishing would create: per ledger, category and
// spontaneous flag (B9), the items plus its share of the difference.
type Booking struct {
	LedgerID        string
	CategoryID      string
	Spontaneous     bool
	ItemsCents      int64
	DifferenceCents int64
}

// AmountCents is what the booking books.
func (b Booking) AmountCents() int64 { return b.ItemsCents + b.DifferenceCents }

// PreviewCheckout computes the bookings for the user's open trip without
// storing anything.
func (s *Store) PreviewCheckout(ctx context.Context, userID string, in CheckoutInput) (Checkout, error) {
	var out Checkout
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		items, err := checkoutItems(ctx, tx, userID, in.Items)
		if err != nil {
			return err
		}
		out, err = settle(items, in)
		return err
	})
	return out, err
}

// Cart lists the in-cart items of the user's open trip with their defaults,
// before any correction and without requiring a price or category (B4), so
// the app can compute the checkout while the shopper corrects it.
func (s *Store) Cart(ctx context.Context, userID string) ([]CheckoutItem, error) {
	var items []CheckoutItem
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		items, err = cartItems(ctx, tx, userID)
		return err
	})
	return items, err
}

// Name is the item's free text or its article's name.
func (it CheckoutItem) Name() string { return it.name }

// ArticleID is empty for a free-text item.
func (it CheckoutItem) ArticleID() string { return it.articleID }

// OneProduct says whether all packages bought are of one product, the
// condition for a price from now on (B7).
func (it CheckoutItem) OneProduct() bool { return len(it.plan.Lines) == 1 }

// checkoutItems loads the in-cart items of the user's open trip with their
// estimate and applies the corrections (B4).
func checkoutItems(ctx context.Context, tx *sql.Tx, userID string, corrections []ItemCorrection) ([]CheckoutItem, error) {
	items, err := cartItems(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	byID := map[string]int{}
	for i, it := range items {
		byID[it.ItemID] = i
	}

	for _, c := range corrections {
		i, ok := byID[c.ItemID]
		if !ok {
			return nil, ErrNotInCheckout
		}
		if c.PaidCents != nil {
			if *c.PaidCents < 1 || *c.PaidCents > maxCheckoutCents {
				return nil, ErrInvalidPaid
			}
			items[i].PaidCents = *c.PaidCents
		}
		if c.CategoryID != "" {
			if err := checkLedgerCategory(ctx, tx, items[i].LedgerID, c.CategoryID); err != nil {
				return nil, err
			}
			items[i].CategoryID = c.CategoryID
		}
		if c.Spontaneous != nil {
			items[i].Spontaneous = *c.Spontaneous
		}
		if c.PriceFromNowOn && !items[i].OneProduct() {
			return nil, ErrPriceNotOneProduct
		}
		if c.AddToCatalog && items[i].articleID != "" {
			return nil, ErrCatalogOnlyText
		}
		items[i].priceFromNowOn, items[i].addToCatalog = c.PriceFromNowOn, c.AddToCatalog
	}
	for _, it := range items {
		if it.PaidCents < 1 {
			return nil, ErrItemNeedsPrice
		}
		if it.PaidCents > maxCheckoutCents {
			return nil, ErrInvalidPaid
		}
		if it.CategoryID == "" {
			return nil, ErrItemNeedsCategory
		}
	}
	return items, nil
}

// cartItems loads the in-cart items of the user's open trip with their
// estimate, their article's active category and the during-trip mark.
func cartItems(ctx context.Context, tx *sql.Tx, userID string) ([]CheckoutItem, error) {
	tripID, err := openTripID(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	// An archived category is not bookable (K8), so the item needs a new one.
	rows, err := tx.QueryContext(ctx, `
		SELECT i.id, i.list_id, coalesce(i.article_id, ''), coalesce(i.amount_needed, 0), coalesce(i.packages, 0),
		       coalesce(i.product_id, ''), coalesce(l.shop_id, ''), coalesce(c.id, ''), i.added_during_trip,
		       coalesce(led.id, ''), coalesce(i.free_text, a.name), coalesce(i.aisle, a.aisle, ''),
		       coalesce(l.household_id, ''), coalesce(l.user_id, '')
		FROM shopping_trip_list tl
		JOIN shopping_list l ON l.id = tl.list_id
		JOIN shopping_item i ON i.list_id = l.id
		LEFT JOIN article a ON a.id = i.article_id
		LEFT JOIN category c ON c.id = a.category_id AND NOT c.archived
		LEFT JOIN ledger led ON led.household_id = l.household_id
		    OR (l.user_id IS NOT NULL AND led.user_id = l.user_id AND led.is_primary = 1)
		WHERE tl.trip_id = ? AND i.state = 'in_cart' AND i.in_cart_by = ?
		ORDER BY l.household_id IS NULL, l.created_at, l.rowid, i.created_at, i.rowid`, tripID, userID)
	if err != nil {
		return nil, err
	}
	type loaded struct {
		CheckoutItem
		articleID, productID, shopID string
		need                         int64
		packages                     int
	}
	var all []loaded
	for rows.Next() {
		var it loaded
		if err := rows.Scan(&it.ItemID, &it.ListID, &it.articleID, &it.need, &it.packages, &it.productID, &it.shopID,
			&it.CategoryID, &it.Spontaneous, &it.LedgerID, &it.name, &it.aisle, &it.scope.HouseholdID,
			&it.scope.UserID); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, ErrCartEmpty
	}

	products := map[string]map[string][]catalogProduct{}
	items := make([]CheckoutItem, len(all))
	for i, it := range all {
		if it.articleID != "" {
			if products[it.ListID] == nil {
				if products[it.ListID], err = productsOfList(ctx, tx, it.ListID); err != nil {
					return nil, err
				}
			}
			it.plan = planItem(it.need, it.packages, it.productID, products[it.ListID][it.articleID], it.shopID)
			it.EstimateCents = it.plan.CostCents
			it.CheckoutItem.articleID = it.articleID
			it.articleLacksCategory = it.CategoryID == ""
		}
		if it.EstimateCents != nil {
			it.PaidCents = *it.EstimateCents
		}
		items[i] = it.CheckoutItem
	}
	return items, nil
}

// checkLedgerCategory accepts an active expense category of the ledger.
func checkLedgerCategory(ctx context.Context, tx *sql.Tx, ledgerID, categoryID string) error {
	var archived bool
	err := tx.QueryRowContext(ctx,
		`SELECT archived FROM category WHERE id = ? AND ledger_id = ? AND NOT is_income`,
		categoryID, ledgerID).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCategory
	}
	if err == nil && archived {
		return ErrCategoryArchived
	}
	return err
}

// settle groups the items into bookings and spreads each receipt's
// difference over them (B5, B6).
func settle(items []CheckoutItem, in CheckoutInput) (Checkout, error) {
	out := Checkout{ReceiptMode: in.ReceiptMode, Items: items}
	if in.ReceiptMode != ReceiptSingle && in.ReceiptMode != ReceiptSplit {
		return out, ErrInvalidReceiptMode
	}

	// Bookings and ledgers in the order of the items.
	bookingAt := map[Booking]int{}
	var ledgers []string
	ledgerSums := map[string]int64{}
	for _, it := range items {
		key := Booking{LedgerID: it.LedgerID, CategoryID: it.CategoryID, Spontaneous: it.Spontaneous}
		i, ok := bookingAt[key]
		if !ok {
			i = len(out.Bookings)
			bookingAt[key] = i
			out.Bookings = append(out.Bookings, key)
		}
		out.Bookings[i].ItemsCents += it.PaidCents
		if _, ok := ledgerSums[it.LedgerID]; !ok {
			ledgers = append(ledgers, it.LedgerID)
		}
		ledgerSums[it.LedgerID] += it.PaidCents
		out.TotalCents += it.PaidCents
	}
	if out.TotalCents > maxCheckoutCents {
		return out, ErrCheckoutTooLarge
	}

	// spreadInLedger spreads an amount over the ledger's bookings by their size.
	spreadInLedger := func(ledgerID string, amount int64) {
		var at, weights []int64
		for i, b := range out.Bookings {
			if b.LedgerID == ledgerID {
				at = append(at, int64(i))
				weights = append(weights, b.ItemsCents)
			}
		}
		for k, share := range spread(amount, weights) {
			out.Bookings[at[k]].DifferenceCents += share
		}
	}

	var err error
	if in.ReceiptMode == ReceiptSingle {
		err = settleSingle(&out, in, ledgers, ledgerSums, spreadInLedger)
	} else {
		err = settleSplit(&out, in, ledgers, ledgerSums, bookingAt, spreadInLedger)
	}
	if err != nil {
		return out, err
	}
	for _, b := range out.Bookings {
		if b.AmountCents() <= 0 {
			return out, ErrBookingNotPositive
		}
	}
	return out, nil
}

// settleSingle handles one receipt for all ledgers: its difference goes to
// the ledgers in proportion to their sums, or as the input says.
func settleSingle(out *Checkout, in CheckoutInput, ledgers []string, sums map[string]int64,
	spreadInLedger func(string, int64)) error {
	if len(in.Receipts) > 1 {
		return ErrInvalidReceipt
	}
	receipt := Receipt{ItemsCents: out.TotalCents}
	if len(in.Receipts) == 1 {
		r := in.Receipts[0]
		if r.LedgerID != "" || r.CategoryID != "" {
			return ErrInvalidReceipt
		}
		if err := checkTotal(r.TotalCents); err != nil {
			return err
		}
		receipt.TotalCents = r.TotalCents
	}
	if receipt.TotalCents == nil {
		out.Receipts = []Receipt{receipt}
		if len(in.LedgerDifferences) > 0 {
			return ErrInvalidReceipt
		}
		return nil
	}
	receipt.DifferenceCents = *receipt.TotalCents - receipt.ItemsCents

	shares := map[string]int64{}
	if len(in.LedgerDifferences) > 0 {
		var sum int64
		for _, d := range in.LedgerDifferences {
			if _, ok := sums[d.LedgerID]; !ok {
				return ErrInvalidReceipt
			}
			if _, dup := shares[d.LedgerID]; dup {
				return ErrInvalidReceipt
			}
			shares[d.LedgerID] = d.Cents
			sum += d.Cents
		}
		if sum != receipt.DifferenceCents {
			return ErrLedgerDifferences
		}
	} else {
		weights := make([]int64, len(ledgers))
		for i, l := range ledgers {
			weights[i] = sums[l]
		}
		for i, share := range spread(receipt.DifferenceCents, weights) {
			shares[ledgers[i]] = share
		}
	}
	for _, l := range ledgers {
		receipt.Ledgers = append(receipt.Ledgers, LedgerAmount{LedgerID: l, Cents: shares[l]})
		spreadInLedger(l, shares[l])
	}
	out.Receipts = []Receipt{receipt}
	return nil
}

// settleSplit handles one receipt per ledger; a receipt may send its whole
// difference to one booking of its ledger.
func settleSplit(out *Checkout, in CheckoutInput, ledgers []string, sums map[string]int64, bookingAt map[Booking]int,
	spreadInLedger func(string, int64)) error {
	if len(in.LedgerDifferences) > 0 {
		return ErrInvalidReceipt
	}
	given := map[string]ReceiptInput{}
	for _, r := range in.Receipts {
		if _, ok := sums[r.LedgerID]; !ok {
			return ErrInvalidReceipt
		}
		if _, dup := given[r.LedgerID]; dup {
			return ErrInvalidReceipt
		}
		if err := checkTotal(r.TotalCents); err != nil {
			return err
		}
		given[r.LedgerID] = r
	}
	for _, l := range ledgers {
		r := given[l]
		receipt := Receipt{LedgerID: l, ItemsCents: sums[l], TotalCents: r.TotalCents}
		if r.TotalCents != nil {
			receipt.DifferenceCents = *r.TotalCents - receipt.ItemsCents
			if r.CategoryID != "" {
				i, ok := bookingAt[Booking{LedgerID: l, CategoryID: r.CategoryID, Spontaneous: r.Spontaneous}]
				if !ok {
					return ErrDifferenceTarget
				}
				out.Bookings[i].DifferenceCents += receipt.DifferenceCents
			} else {
				spreadInLedger(l, receipt.DifferenceCents)
			}
		}
		out.Receipts = append(out.Receipts, receipt)
	}
	return nil
}

func checkTotal(total *int64) error {
	if total != nil && (*total < 1 || *total > maxCheckoutCents) {
		return ErrInvalidTotal
	}
	return nil
}

// spread divides amount over the weights in proportion, to the cent, by the
// largest remainder; ties go to the larger weight, then to the earlier one.
// Weights are positive and small enough that amount × weight fits an int64.
func spread(amount int64, weights []int64) []int64 {
	out := make([]int64, len(weights))
	var total int64
	for _, w := range weights {
		total += w
	}
	if amount == 0 || total == 0 {
		return out
	}
	sign, abs := int64(1), amount
	if amount < 0 {
		sign, abs = -1, -amount
	}
	order := make([]int, len(weights))
	remainders := make([]int64, len(weights))
	left := abs
	for i, w := range weights {
		out[i] = abs * w / total
		remainders[i] = abs * w % total
		left -= out[i]
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(remainders[b], remainders[a]), cmp.Compare(weights[b], weights[a]))
	})
	for _, i := range order[:left] {
		out[i]++
	}
	for i := range out {
		out[i] *= sign
	}
	return out
}
