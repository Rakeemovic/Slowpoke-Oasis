package shopping

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

var testNow = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

// setup returns a store with user u1 and household h1.
func setup(t *testing.T) (*sql.DB, *Store) {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range []string{
		`INSERT INTO user (id, name, created_at) VALUES ('u1', 'Alice', '2026-01-01T00:00:00Z')`,
		`INSERT INTO household (id, name, created_at) VALUES ('h1', 'Flat', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	return db, New(db)
}

func countLists(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM shopping_list`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// S1: a list belongs to a user or a household, never to both or neither.
func TestListHasExactlyOneScope(t *testing.T) {
	db, _ := setup(t)
	for _, q := range []string{
		`INSERT INTO shopping_list (id, user_id, household_id, name, created_at) VALUES ('x', 'u1', 'h1', 'A', '')`,
		`INSERT INTO shopping_list (id, name, created_at) VALUES ('y', 'A', '')`,
	} {
		if _, err := db.Exec(q); !store.IsConstraintViolation(err) {
			t.Errorf("%s: err %v, want constraint violation", q, err)
		}
	}
}

// S4: deleting the account or the household removes its lists.
func TestListsGoWithTheirScope(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	for _, sc := range []Scope{{UserID: "u1"}, {HouseholdID: "h1"}} {
		if _, err := s.CreateList(ctx, sc, "Market", testNow); err != nil {
			t.Fatal(err)
		}
	}
	if n := countLists(t, db); n != 4 {
		t.Fatalf("lists before: %d, want 4 (default + Market per scope)", n)
	}
	if _, err := db.Exec(`DELETE FROM user WHERE id = 'u1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM household WHERE id = 'h1'`); err != nil {
		t.Fatal(err)
	}
	if n := countLists(t, db); n != 0 {
		t.Errorf("lists after: %d, want 0", n)
	}
}

// S6: the default list appears once, however often the scope is read.
func TestDefaultListIsCreatedOnce(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	for range 2 {
		lists, err := s.Lists(ctx, Scope{UserID: "u1"}, testNow)
		if err != nil {
			t.Fatal(err)
		}
		if len(lists) != 1 || lists[0].Name != "Shopping" || !lists[0].IsDefault {
			t.Fatalf("lists: %+v, want one default list named Shopping", lists)
		}
	}
	if n := countLists(t, db); n != 1 {
		t.Errorf("stored lists: %d, want 1", n)
	}
}
