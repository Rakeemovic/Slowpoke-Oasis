package ledger

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits of a search query (rule X23).
const (
	minSearchRunes = 2
	maxSearchRunes = 100
)

// Errors for searching transactions.
var (
	ErrSearchTooShort = errors.New("the search needs at least 2 characters or an amount")
	ErrSearchTooLong  = errors.New("the search may have at most 100 characters")
)

// SearchFilter selects the transactions of every ledger a user may access
// whose text or amount matches Query (rule X23).
type SearchFilter struct {
	UserID string
	Query  string
	// Limit and Offset page through the result. A limit of 0 returns everything.
	Limit  int
	Offset int
}

// SearchResult is a transaction found by a search, with the name of its
// ledger, because the results mix the user's ledgers.
type SearchResult struct {
	Transaction
	LedgerName string
}

// amountPattern matches a query that reads as an amount in euros: whole
// euros, or euros with one or two decimals after "," or ".", optionally
// followed by "€". Thousands separators are not supported, because "1.234"
// could also mean 1.23 €.
var amountPattern = regexp.MustCompile(`^(\d{1,9})(?:[.,](\d{1,2}))?\s*€?$`)

// searchAmount returns the amount in cents a query stands for, or false if
// it does not read as an amount. "12" is 12.00 €, "12,5" is 12.50 €.
func searchAmount(query string) (int64, bool) {
	m := amountPattern.FindStringSubmatch(query)
	if m == nil {
		return 0, false
	}
	euros, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, false
	}
	cents := int64(0)
	if m[2] != "" {
		frac := m[2]
		if len(frac) == 1 {
			frac += "0"
		}
		cents, _ = strconv.ParseInt(frac, 10, 64)
	}
	return euros*100 + cents, true
}

// likePattern turns text into a LIKE pattern that finds it anywhere. "%",
// "_" and the escape character itself are matched literally.
func likePattern(text string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(text) + "%"
}

// searchCondition is the WHERE part that matches the text of a transaction
// (rule X23). It takes the LIKE pattern five times, then the viewer twice and
// the pattern once more for the counterpart ledger, whose name only counts
// when the viewer may see it (X17). p is the pot of the transaction, cp the
// other pot of a move between pots.
// SQLite's LIKE ignores case for ASCII letters only.
const searchCondition = `(
	t.note LIKE ? ESCAPE '\'
	OR c.name LIKE ? ESCAPE '\'
	OR p.name LIKE ? ESCAPE '\'
	OR cp.name LIKE ? ESCAPE '\'
	OR author.username LIKE ? ESCAPE '\'
	OR EXISTS (
		SELECT 1 FROM transactions o
		JOIN ledger ol ON ol.id = o.ledger_id
		LEFT JOIN household_member om ON om.household_id = ol.household_id AND om.user_id = ?
		WHERE o.id = t.linked_transaction_id
		  AND (ol.user_id IS ? OR om.user_id IS NOT NULL)
		  AND ol.name LIKE ? ESCAPE '\'
	)
)`

// SearchTransactions returns the non-deleted transactions of every ledger the
// user may access whose note, category, pots, author or counterpart ledger
// contains the query, or whose amount equals it when it reads as an amount
// (rule X23). Round-ups are left out. Newest booking date first.
func (s *Store) SearchTransactions(ctx context.Context, f SearchFilter) ([]SearchResult, error) {
	query := strings.TrimSpace(f.Query)
	runes := utf8.RuneCountInString(query)
	if runes > maxSearchRunes {
		return nil, ErrSearchTooLong
	}
	amount, isAmount := searchAmount(query)
	if runes < minSearchRunes && !isAmount {
		return nil, ErrSearchTooShort
	}

	like := likePattern(query)
	match := searchCondition
	args := []any{f.UserID, f.UserID, like, like, like, like, like, f.UserID, f.UserID, like}
	if isAmount {
		match = `(` + match + ` OR ABS(t.amount_cents) = ?)`
		args = append(args, amount)
	}

	// The access check matches CanAccessLedger: the user's personal ledgers
	// and the ledgers of their households.
	sqlQuery := `SELECT ` + transactionColumns + `, l.name
		FROM ` + transactionTables + `
		JOIN ledger l ON l.id = t.ledger_id
		LEFT JOIN household_member m ON m.household_id = l.household_id AND m.user_id = ?
		LEFT JOIN category c ON c.id = t.category_id
		JOIN pot p ON p.id = t.pot_id
		LEFT JOIN pot cp ON cp.id = t.counterpart_pot_id
		WHERE (l.user_id = ? OR m.user_id IS NOT NULL)
		  AND t.deleted_at IS NULL
		  AND t.round_up_of IS NULL
		  AND ` + match + `
		ORDER BY t.booked_on DESC, t.created_at DESC, t.id`
	pc, pargs := pageClause(f.Limit, f.Offset)
	sqlQuery += pc
	args = append(args, pargs...)

	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SearchResult
	for rows.Next() {
		var r SearchResult
		if err := rows.Scan(append(r.scanTargets(), &r.LedgerName)...); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
