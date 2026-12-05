package ledger

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSearchAmount(t *testing.T) {
	tests := []struct {
		query string
		cents int64
		ok    bool
	}{
		{"12", 1200, true},
		{"12,50", 1250, true},
		{"12.5", 1250, true},
		{"12,5 €", 1250, true},
		{"5€", 500, true},
		{"0,99", 99, true},
		{"12,505", 0, false},
		{"1.234,56", 0, false},
		{"-12", 0, false},
		{"12 eggs", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		cents, ok := searchAmount(tt.query)
		if cents != tt.cents || ok != tt.ok {
			t.Errorf("searchAmount(%q) = %d, %v; want %d, %v", tt.query, cents, ok, tt.cents, tt.ok)
		}
	}
}

// searchNotes runs a search for u1 and returns the notes of the results.
func searchNotes(t *testing.T, s *Store, query string) []string {
	t.Helper()
	results, err := s.SearchTransactions(context.Background(), SearchFilter{UserID: "u1", Query: query})
	if err != nil {
		t.Fatalf("search %q: %v", query, err)
	}
	notes := []string{}
	for _, r := range results {
		notes = append(notes, r.Note)
	}
	return notes
}

// book stores a transaction for the search tests and returns its ID.
func book(t *testing.T, s *Store, in NewTransaction) string {
	t.Helper()
	id, err := s.CreateTransaction(context.Background(), in, time.Now())
	if err != nil {
		t.Fatalf("book %+v: %v", in, err)
	}
	return id
}

// The search finds bookings by note, category, pot, author and amount,
// in every ledger the user may access, and nothing else (rule X23).
func TestSearchTransactions(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()

	// Bob has a personal ledger u1 cannot see, and a household u1 belongs to.
	mustExec(t, db, `INSERT INTO user (id, name, username, created_at) VALUES ('bob', 'Bob', 'bobby', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO ledger (id, name, user_id, created_at) VALUES ('l-bob', 'Bob private', 'bob', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO pot (id, ledger_id, name, kind, is_default) VALUES ('p-bob', 'l-bob', 'Main', 'monthly', 1)`)
	mustExec(t, db, `INSERT INTO category (id, ledger_id, name) VALUES ('c-bob', 'l-bob', 'Groceries')`)
	mustExec(t, db, `INSERT INTO household (id, name, created_at) VALUES ('h1', 'Flat', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO household_member (household_id, user_id, role) VALUES ('h1', 'bob', 'owner'), ('h1', 'u1', 'member')`)
	mustExec(t, db, `INSERT INTO ledger (id, name, household_id, created_at) VALUES ('l-flat', 'Flat', 'h1', '2026-01-01T00:00:00Z')`)
	mustExec(t, db, `INSERT INTO pot (id, ledger_id, name, kind, is_default) VALUES ('p-flat', 'l-flat', 'Main', 'monthly', 1)`)
	mustExec(t, db, `INSERT INTO category (id, ledger_id, name) VALUES ('c-flat', 'l-flat', 'Cleaning')`)

	in := baseExpense()
	in.Note, in.BookedOn = "eggs", "2026-11-01"
	book(t, s, in)
	in.Note, in.BookedOn, in.AmountCents = "milk 12", "2026-11-03", 1200
	book(t, s, in)
	in.Note, in.BookedOn, in.AmountCents, in.PotID = "beach towel", "2026-11-02", 990, "p-holiday"
	book(t, s, in)
	in = baseExpense()
	in.Note = "deleted"
	deleted := book(t, s, in)
	if err := s.DeleteTransaction(ctx, "l1", deleted, "u1", time.Now()); err != nil {
		t.Fatal(err)
	}
	book(t, s, NewTransaction{LedgerID: "l-bob", UserID: "bob", Type: TypeExpense, CategoryID: "c-bob",
		AmountCents: 1250, BookedOn: "2026-11-05", Note: "secret"})
	book(t, s, NewTransaction{LedgerID: "l-flat", UserID: "bob", Type: TypeExpense, CategoryID: "c-flat",
		AmountCents: 700, BookedOn: "2026-11-04", Note: "soap"})
	move := book(t, s, NewTransaction{LedgerID: "l1", UserID: "u1", Type: TypeTransfer, PotID: "p-default",
		CounterpartPotID: "p-holiday", AmountCents: 300, BookedOn: "2026-11-06", Note: "move"})
	mustExec(t, db, `INSERT INTO transactions (id, ledger_id, user_id, type, pot_id, counterpart_pot_id,
		amount_cents, booked_on, note, created_at, updated_at, round_up_of)
		VALUES ('ru', 'l1', 'u1', 'transfer', 'p-default', 'p-holiday', 1250, '2026-11-07', 'round-up',
		        '2026-11-07T00:00:00Z', '2026-11-07T00:00:00Z', '`+move+`')`)

	tests := []struct {
		query string
		want  []string
	}{
		{"EGG", []string{"eggs"}},                            // note, any case
		{"ocer", []string{"milk 12", "beach towel", "eggs"}}, // category, substring, newest first
		{"holi", []string{"move", "beach towel"}},            // pot and the other pot of a move
		{"bobb", []string{"soap"}},                           // author, only where u1 may look
		{"clean", []string{"soap"}},                          // household category
		{"12", []string{"milk 12"}},                          // 12.00 € or "12" in the text, not 12.50 €
		{"12,50", []string{"eggs"}},                          // Bob's 12.50 € is in his own ledger
		{"9,9", []string{"beach towel"}},                     // amount with one decimal
		{"3", []string{"move"}},                              // one digit is an amount
		{"secret", []string{}},                               // other people's ledgers stay hidden
		{"deleted", []string{}},                              // deleted bookings are left out
		{"round", []string{}},                                // round-ups are left out
		{"_e", []string{}},                                   // "_" is matched literally
		{"Personal", []string{}},                             // the ledger's own name is not searched
		{"  eggs  ", []string{"eggs"}},                       // spaces around the query are ignored
	}
	for _, tt := range tests {
		if got := searchNotes(t, s, tt.query); !slices.Equal(got, tt.want) {
			t.Errorf("search %q = %v, want %v", tt.query, got, tt.want)
		}
	}

	results, err := s.SearchTransactions(ctx, SearchFilter{UserID: "u1", Query: "soap"})
	if err != nil || len(results) != 1 || results[0].LedgerID != "l-flat" || results[0].LedgerName != "Flat" {
		t.Errorf("soap = %+v, %v; want one result in ledger Flat", results, err)
	}
	results, err = s.SearchTransactions(ctx, SearchFilter{UserID: "u1", Query: "ocer", Limit: 1, Offset: 1})
	if err != nil || len(results) != 1 || results[0].Note != "beach towel" {
		t.Errorf("second page = %+v, %v; want beach towel", results, err)
	}
}

func TestSearchRejectsShortAndLongQueries(t *testing.T) {
	_, s := setup(t)
	for _, q := range []string{"", " ", "a", " e "} {
		if _, err := s.SearchTransactions(context.Background(), SearchFilter{UserID: "u1", Query: q}); !errors.Is(err, ErrSearchTooShort) {
			t.Errorf("search %q: err = %v, want ErrSearchTooShort", q, err)
		}
	}
	if _, err := s.SearchTransactions(context.Background(), SearchFilter{UserID: "u1", Query: strings.Repeat("ä", 101)}); !errors.Is(err, ErrSearchTooLong) {
		t.Errorf("101 characters: err = %v, want ErrSearchTooLong", err)
	}
	if _, err := s.SearchTransactions(context.Background(), SearchFilter{UserID: "u1", Query: strings.Repeat("ä", 100)}); err != nil {
		t.Errorf("100 characters: err = %v, want nil", err)
	}
}
