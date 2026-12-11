package ledger

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// B13: only expenses point at a shopping trip; one edited into income loses
// the link instead of failing.
func TestShoppingTripLink(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	now := time.Now()
	mustExec(t, db, `INSERT INTO shopping_trip (id, user_id, started_at) VALUES ('trip', 'u1', '2026-12-11T10:00:00Z')`)

	in := NewTransaction{LedgerID: "l1", UserID: "u1", Type: TypeExpense, CategoryID: "c-food", AmountCents: 500,
		BookedOn: "2026-12-11", ShoppingTripID: "trip"}
	var id string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = CreateTransactionTx(ctx, tx, in, now)
		return err
	})
	if err != nil {
		t.Fatalf("book in the caller's transaction: %v", err)
	}
	income := in
	income.Type, income.CategoryID = TypeIncome, "c-salary"
	if _, err := s.CreateTransaction(ctx, income, now); err == nil {
		t.Error("income with a shopping trip was stored")
	}

	typ, category := TypeIncome, "c-salary"
	if err := s.UpdateTransaction(ctx, "l1", id, TransactionPatch{Type: &typ, CategoryID: &category}, now); err != nil {
		t.Fatalf("edit into income: %v", err)
	}
	var trip sql.NullString
	if err := db.QueryRow(`SELECT shopping_trip_id FROM transactions WHERE id = ?`, id).Scan(&trip); err != nil || trip.Valid {
		t.Errorf("after the edit: trip %v, err %v; want no link", trip, err)
	}
}
