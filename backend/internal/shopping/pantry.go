package shopping

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for pantry items (rules I1-I4).
var (
	ErrPantryItemNotFound = errors.New("the article is not a pantry item")
	ErrInvalidPantryState = errors.New(`state must be "stocked", "low" or "out"`)
)

// Pantry states (rule I1).
const (
	PantryStocked = "stocked"
	PantryLow     = "low"
	PantryOut     = "out"
)

// PantryItem is an article the scope keeps at home, with its state.
type PantryItem struct {
	ArticleID   string
	ArticleName string
	State       string
	// Quantity stays nil in the MVP (I6).
	Quantity  *int64
	UpdatedBy string
	UpdatedAt string
}

// Pantry lists the pantry items of a scope whose article is active: out
// first, then low, then stocked, each by name.
func (s *Store) Pantry(ctx context.Context, sc Scope) ([]PantryItem, error) {
	cond, arg := sc.where()
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.article_id, a.name, p.state, p.quantity, p.updated_by, p.updated_at
		FROM pantry_item p JOIN article a ON a.id = p.article_id
		WHERE a.archived_at IS NULL AND a.`+cond+`
		ORDER BY CASE p.state WHEN 'out' THEN 0 WHEN 'low' THEN 1 ELSE 2 END, a.name COLLATE NOCASE`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PantryItem{}
	for rows.Next() {
		var p PantryItem
		var quantity sql.NullInt64
		if err := rows.Scan(&p.ArticleID, &p.ArticleName, &p.State, &quantity, &p.UpdatedBy, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if quantity.Valid {
			p.Quantity = &quantity.Int64
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

// AddToPantry makes an active article of the scope a pantry item, stocked
// (I1). An article that is one already keeps its state.
func (s *Store) AddToPantry(ctx context.Context, sc Scope, articleID, userID string, now time.Time) error {
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		a, err := articleRow(ctx, tx, sc, articleID)
		if err != nil {
			return err
		}
		if a.Archived {
			return ErrArticleArchived
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO pantry_item (article_id, updated_by, updated_at) VALUES (?, ?, ?)
			ON CONFLICT (article_id) DO NOTHING`, articleID, userID, store.Timestamp(now))
		return err
	})
}

// SetPantryState changes a pantry item's state; every member of the scope
// may (I2). Out puts the article on the scope's shopping list (I3); stocked
// or low take the pantry's request off the lists again.
func (s *Store) SetPantryState(ctx context.Context, sc Scope, articleID, state, userID string, now time.Time) error {
	if state != PantryStocked && state != PantryLow && state != PantryOut {
		return ErrInvalidPantryState
	}
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requirePantryItem(ctx, tx, sc, articleID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE pantry_item SET state = ?, updated_by = ?, updated_at = ? WHERE article_id = ?`,
			state, userID, store.Timestamp(now), articleID); err != nil {
			return err
		}
		if state == PantryOut {
			return requestFromPantry(ctx, tx, sc, articleID, userID, now)
		}
		return dropPantryRequests(ctx, tx, articleID)
	})
}

// RemoveFromPantry ends an article's pantry item and takes its request off
// the lists.
func (s *Store) RemoveFromPantry(ctx context.Context, sc Scope, articleID string) error {
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requirePantryItem(ctx, tx, sc, articleID); err != nil {
			return err
		}
		if err := dropPantryRequests(ctx, tx, articleID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM pantry_item WHERE article_id = ?`, articleID)
		return err
	})
}

// requirePantryItem answers ErrPantryItemNotFound unless the article is a
// pantry item of the scope, archived or not.
func requirePantryItem(ctx context.Context, tx *sql.Tx, sc Scope, articleID string) error {
	cond, arg := sc.where()
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM pantry_item p JOIN article a ON a.id = p.article_id
		               WHERE p.article_id = ? AND a.`+cond+`)`, articleID, arg).Scan(&exists)
	if err == nil && !exists {
		return ErrPantryItemNotFound
	}
	return err
}

// requestFromPantry adds a pantry source to the article's item on an active
// list of the scope, or puts the article on the default list with only that
// source (I3).
func requestFromPantry(ctx context.Context, tx *sql.Tx, sc Scope, articleID, userID string, now time.Time) error {
	cond, arg := sc.where()
	var itemID string
	err := tx.QueryRowContext(ctx, `
		SELECT i.id FROM shopping_item i JOIN shopping_list l ON l.id = i.list_id
		WHERE i.article_id = ? AND l.archived_at IS NULL AND l.`+cond+`
		ORDER BY l.is_default DESC, l.created_at LIMIT 1`, articleID, arg).Scan(&itemID)
	if errors.Is(err, sql.ErrNoRows) {
		itemID, err = newPantryItem(ctx, tx, sc, articleID, userID, now)
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO shopping_item_source (id, item_id, kind)
		SELECT ?, ?, 'pantry' WHERE NOT EXISTS (
			SELECT 1 FROM shopping_item_source WHERE item_id = ? AND kind = 'pantry')`,
		store.NewID(), itemID, itemID)
	return err
}

// newPantryItem puts the article on the scope's default list without
// amounts, so it stands for one package (S8).
func newPantryItem(ctx context.Context, tx *sql.Tx, sc Scope, articleID, userID string, now time.Time) (string, error) {
	if err := ensureDefaultList(ctx, tx, sc, now); err != nil {
		return "", err
	}
	cond, arg := sc.where()
	var listID string
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM shopping_list WHERE is_default = 1 AND `+cond, arg).Scan(&listID); err != nil {
		return "", err
	}
	if err := checkRoom(ctx, tx, listID); err != nil {
		return "", err
	}
	duringTrip, err := onTrip(ctx, tx, userID, listID)
	if err != nil {
		return "", err
	}
	id := store.NewID()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO shopping_item (id, list_id, article_id, added_by, added_during_trip, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, listID, articleID, userID, duringTrip, store.Timestamp(now))
	return id, err
}

// dropPantryRequests removes the article's pantry sources; an item left
// without any source goes too, unless it is in a cart.
func dropPantryRequests(ctx context.Context, tx *sql.Tx, articleID string) error {
	items := `SELECT id FROM shopping_item WHERE article_id = ?`
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM shopping_item_source WHERE kind = 'pantry' AND item_id IN (`+items+`)`, articleID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM shopping_item WHERE article_id = ? AND state != 'in_cart'
		AND NOT EXISTS (SELECT 1 FROM shopping_item_source s WHERE s.item_id = shopping_item.id)`,
		articleID); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, items, articleID)
	if err != nil {
		return err
	}
	var left []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		left = append(left, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range left {
		if err := syncNeed(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// restockPantry makes every bought article that is a pantry item stocked
// again, whatever brought it on the list (I4). Runs after the bought items
// left their lists, so only other lists' pantry requests remain to drop.
func restockPantry(ctx context.Context, tx *sql.Tx, userID string, items []CheckoutItem, now time.Time) error {
	for _, it := range items {
		if it.articleID == "" {
			continue
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE pantry_item SET state = 'stocked', updated_by = ?, updated_at = ?
			WHERE article_id = ? AND state != 'stocked'`, userID, store.Timestamp(now), it.articleID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		if err := dropPantryRequests(ctx, tx, it.articleID); err != nil {
			return err
		}
	}
	return nil
}

// Stock tells the need calculation what a scope has at home (I6). Callers
// read stock only through it, so real stock levels can replace the states
// later without changing them.
type Stock interface {
	// Covers reports whether the pantry covers the article, so a recipe
	// needs none of it from the shop (I5, #149).
	Covers(ctx context.Context, articleID string) (bool, error)
}

// pantryStates is the MVP's Stock: stocked and low cover an article.
type pantryStates struct {
	tx *sql.Tx
}

func (p pantryStates) Covers(ctx context.Context, articleID string) (bool, error) {
	var covers bool
	err := p.tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM pantry_item WHERE article_id = ? AND state IN ('stocked', 'low'))`,
		articleID).Scan(&covers)
	return covers, err
}
