package shopping

import (
	"errors"
	"slices"
	"testing"
)

func TestSpread(t *testing.T) {
	cases := map[string]struct {
		amount  int64
		weights []int64
		want    []int64
	}{
		"exact":                    {100, []int64{100, 300}, []int64{25, 75}},
		"largest remainder":        {10, []int64{1, 1, 1}, []int64{4, 3, 3}},
		"tie to the larger weight": {1, []int64{100, 300}, []int64{0, 1}},
		"remainders decide first":  {2, []int64{2, 3, 5}, []int64{0, 1, 1}},
		"negative mirrors":         {-10, []int64{1, 1, 1}, []int64{-4, -3, -3}},
		"zero":                     {0, []int64{5, 5}, []int64{0, 0}},
	}
	for name, c := range cases {
		got := spread(c.amount, c.weights)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: spread(%d, %v) = %v, want %v", name, c.amount, c.weights, got, c.want)
		}
	}
}

// checkoutFixture: household ledger "h" with two categories (one item
// spontaneous), personal ledger "p" with one.
func checkoutFixture() []CheckoutItem {
	return []CheckoutItem{
		{ItemID: "milk", LedgerID: "h", CategoryID: "food", PaidCents: 300},
		{ItemID: "bread", LedgerID: "h", CategoryID: "food", PaidCents: 300},
		{ItemID: "chips", LedgerID: "h", CategoryID: "food", Spontaneous: true, PaidCents: 200},
		{ItemID: "soap", LedgerID: "h", CategoryID: "drug", PaidCents: 200},
		{ItemID: "pen", LedgerID: "p", CategoryID: "office", PaidCents: 1000},
	}
}

func amounts(c Checkout) []int64 {
	var out []int64
	for _, b := range c.Bookings {
		out = append(out, b.AmountCents())
	}
	return out
}

func TestSettleGroupsWithoutTotal(t *testing.T) {
	c, err := settle(checkoutFixture(), CheckoutInput{ReceiptMode: ReceiptSingle})
	if err != nil {
		t.Fatal(err)
	}
	// Bookings per ledger, category and spontaneous flag, in item order.
	if got := amounts(c); !slices.Equal(got, []int64{600, 200, 200, 1000}) || c.Bookings[1].CategoryID != "food" ||
		!c.Bookings[1].Spontaneous || c.TotalCents != 2000 {
		t.Errorf("bookings %+v, total %d", c.Bookings, c.TotalCents)
	}
	if len(c.Receipts) != 1 || c.Receipts[0].TotalCents != nil || c.Receipts[0].DifferenceCents != 0 {
		t.Errorf("receipts %+v, want one without total", c.Receipts)
	}
}

func TestSettleSingleSpreadsOverLedgersThenBookings(t *testing.T) {
	c, err := settle(checkoutFixture(), CheckoutInput{ReceiptMode: ReceiptSingle, Receipts: []ReceiptInput{{TotalCents: cents(2100)}}})
	if err != nil {
		t.Fatal(err)
	}
	// +100: household 1000 of 2000 → 50, personal 50; in the household 600/200/200 → 30/10/10.
	r := c.Receipts[0]
	if r.DifferenceCents != 100 || !slices.Equal(r.Ledgers, []LedgerAmount{{"h", 50}, {"p", 50}}) {
		t.Errorf("receipt %+v", r)
	}
	if got := amounts(c); !slices.Equal(got, []int64{630, 210, 210, 1050}) {
		t.Errorf("amounts %v", got)
	}

	// Amounts per ledger instead, which must add up to the difference.
	in := CheckoutInput{ReceiptMode: ReceiptSingle, Receipts: []ReceiptInput{{TotalCents: cents(2100)}},
		LedgerDifferences: []LedgerAmount{{"p", 100}}}
	if c, err = settle(checkoutFixture(), in); err != nil {
		t.Fatal(err)
	}
	if got := amounts(c); !slices.Equal(got, []int64{600, 200, 200, 1100}) {
		t.Errorf("with ledger amounts: %v", got)
	}
	in.LedgerDifferences = []LedgerAmount{{"p", 90}}
	if _, err := settle(checkoutFixture(), in); !errors.Is(err, ErrLedgerDifferences) {
		t.Errorf("amounts not adding up: %v", err)
	}
}

func TestSettleSplit(t *testing.T) {
	in := CheckoutInput{ReceiptMode: ReceiptSplit, Receipts: []ReceiptInput{
		{LedgerID: "h", TotalCents: cents(900), CategoryID: "drug"},
		{LedgerID: "p", TotalCents: cents(950)},
	}}
	c, err := settle(checkoutFixture(), in)
	if err != nil {
		t.Fatal(err)
	}
	// Household −100 all to Drugstore, personal −50.
	if got := amounts(c); !slices.Equal(got, []int64{600, 200, 100, 950}) {
		t.Errorf("amounts %v", got)
	}
	if len(c.Receipts) != 2 || c.Receipts[0].DifferenceCents != -100 || c.Receipts[1].DifferenceCents != -50 {
		t.Errorf("receipts %+v", c.Receipts)
	}

	// A receipt without total leaves its ledger alone; others get one each.
	c, err = settle(checkoutFixture(), CheckoutInput{ReceiptMode: ReceiptSplit,
		Receipts: []ReceiptInput{{LedgerID: "p", TotalCents: cents(1001)}}})
	if err != nil || len(c.Receipts) != 2 || c.Receipts[0].TotalCents != nil {
		t.Fatalf("partial receipts: %+v, %v", c.Receipts, err)
	}
	if got := amounts(c); !slices.Equal(got, []int64{600, 200, 200, 1001}) {
		t.Errorf("partial amounts %v", got)
	}
}

func TestSettleRejects(t *testing.T) {
	cases := map[string]struct {
		in   CheckoutInput
		want error
	}{
		"mode":                {CheckoutInput{ReceiptMode: "many"}, ErrInvalidReceiptMode},
		"two single receipts": {CheckoutInput{ReceiptMode: ReceiptSingle, Receipts: []ReceiptInput{{}, {}}}, ErrInvalidReceipt},
		"ledger on single":    {CheckoutInput{ReceiptMode: ReceiptSingle, Receipts: []ReceiptInput{{LedgerID: "h"}}}, ErrInvalidReceipt},
		"unknown ledger":      {CheckoutInput{ReceiptMode: ReceiptSplit, Receipts: []ReceiptInput{{LedgerID: "x"}}}, ErrInvalidReceipt},
		"zero total":          {CheckoutInput{ReceiptMode: ReceiptSingle, Receipts: []ReceiptInput{{TotalCents: cents(0)}}}, ErrInvalidTotal},
		"ledger amounts without total": {CheckoutInput{ReceiptMode: ReceiptSingle,
			LedgerDifferences: []LedgerAmount{{"h", 0}}}, ErrInvalidReceipt},
		"target not in ledger": {CheckoutInput{ReceiptMode: ReceiptSplit,
			Receipts: []ReceiptInput{{LedgerID: "p", TotalCents: cents(900), CategoryID: "food"}}}, ErrDifferenceTarget},
		// −200 to Drugstore leaves 0 there.
		"booking at zero": {CheckoutInput{ReceiptMode: ReceiptSplit,
			Receipts: []ReceiptInput{{LedgerID: "h", TotalCents: cents(800), CategoryID: "drug"}}}, ErrBookingNotPositive},
	}
	for name, c := range cases {
		if _, err := settle(checkoutFixture(), c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}
