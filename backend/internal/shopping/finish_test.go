package shopping

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// B11, B12: a finished trip keeps what it bought and whether every receipt
// had a total; its expense points at it (B13).
func TestFinishTripKeepsBoughtItems(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	for _, q := range []string{
		`INSERT INTO ledger (id, name, user_id, is_primary, created_at) VALUES ('l1', 'Personal', 'u1', 1, '2026-01-01')`,
		`INSERT INTO pot (id, ledger_id, name, kind, is_default) VALUES ('main', 'l1', 'Main', 'monthly', 1)`,
		`INSERT INTO category (id, ledger_id, name) VALUES ('food', 'l1', 'Groceries')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	me := Scope{UserID: "u1"}
	lists, err := s.Lists(ctx, me, now)
	if err != nil {
		t.Fatal(err)
	}
	listID := lists[0].ID
	itemID, err := s.CreateItem(ctx, me, listID, "u1", NewItem{FreeText: "Bread"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartTrip(ctx, "u1", []string{listID}, now); err != nil {
		t.Fatal(err)
	}
	inCart := StateInCart
	if err := s.UpdateItem(ctx, me, listID, itemID, "u1", ItemPatch{State: &inCart}); err != nil {
		t.Fatal(err)
	}
	paid := int64(249)
	f, err := s.FinishTrip(ctx, "u1", FinishInput{BookedOn: "2026-12-11", CheckoutInput: CheckoutInput{
		ReceiptMode: ReceiptSingle, Items: []ItemCorrection{{ItemID: itemID, PaidCents: &paid, CategoryID: "food"}},
	}}, now)
	if err != nil {
		t.Fatal(err)
	}

	var name, ledgerID, category string
	var cents int64
	var article sql.NullString
	if err := db.QueryRow(`SELECT name, article_id, paid_cents, ledger_id, category_id FROM shopping_trip_item
		WHERE trip_id = ?`, f.TripID).Scan(&name, &article, &cents, &ledgerID, &category); err != nil {
		t.Fatal(err)
	}
	if name != "Bread" || article.Valid || cents != 249 || ledgerID != "l1" || category != "food" {
		t.Errorf("trip item: %s %v %d %s %s", name, article, cents, ledgerID, category)
	}
	var reconciled, split bool
	var finished sql.NullString
	if err := db.QueryRow(`SELECT reconciled, split_receipts, finished_at FROM shopping_trip WHERE id = ?`,
		f.TripID).Scan(&reconciled, &split, &finished); err != nil {
		t.Fatal(err)
	}
	if reconciled || split || !finished.Valid {
		t.Errorf("trip: reconciled %v, split %v, finished %v; want an unreconciled single receipt", reconciled, split, finished)
	}
	var trip string
	if err := db.QueryRow(`SELECT shopping_trip_id FROM transactions WHERE id = ?`, f.TransactionIDs[0]).Scan(&trip); err != nil ||
		trip != f.TripID {
		t.Errorf("expense trip %q, err %v", trip, err)
	}
}
