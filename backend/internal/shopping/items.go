package shopping

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for items on shopping lists.
var (
	ErrItemNotFound        = errors.New("shopping item not found")
	ErrInvalidItemText     = errors.New("item text must have between 1 and 100 characters")
	ErrInvalidQuantityNote = errors.New("quantity note must have at most 30 characters")
	ErrInvalidAisle        = errors.New("unknown aisle")
	ErrInvalidItemState    = errors.New("state must be open, in_cart or unavailable")
	ErrItemLimit           = errors.New("a shopping list holds at most 300 items")
	ErrListArchived        = errors.New("the shopping list is archived; restore it to change its items")
	ErrItemInOtherCart     = errors.New("the item is already in another member's cart")
)

// maxItemsPerList keeps a list manageable (rule S7). Bought items leave their
// list (rule B11), so every item on a list is still to buy.
const maxItemsPerList = 300

// Aisles are the fixed shop aisles in walking order (rule C4).
var Aisles = []string{
	"produce", "bakery", "dairy", "meat_fish", "pantry_goods", "snacks",
	"drinks", "frozen", "drugstore", "household", "pets", "other",
}

// Item states (rule S11).
const (
	StateOpen        = "open"
	StateInCart      = "in_cart"
	StateUnavailable = "unavailable"
)

// Item is a free-text item on a shopping list. Optional fields are empty when
// not set.
type Item struct {
	ID           string
	FreeText     string
	QuantityNote string
	Aisle        string
	State        string
	InCartBy     string
	AddedBy      string
}

// NewItem is a free-text item to add (rule S7).
type NewItem struct {
	FreeText     string
	QuantityNote string
	Aisle        string
}

// ItemPatch changes an item. Nil fields stay unchanged; an empty quantity
// note or aisle removes it.
type ItemPatch struct {
	FreeText     *string
	QuantityNote *string
	Aisle        *string
	State        *string
}

// Items returns the items of a list in the order they were added.
func (s *Store) Items(ctx context.Context, sc Scope, listID string) ([]Item, error) {
	items := []Item{}
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := listArchived(ctx, tx, sc, listID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT id, coalesce(free_text, ''), coalesce(quantity_note, ''), coalesce(aisle, ''),
			       state, coalesce(in_cart_by, ''), added_by
			FROM shopping_item WHERE list_id = ?
			ORDER BY created_at, rowid`, listID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it Item
			if err := rows.Scan(&it.ID, &it.FreeText, &it.QuantityNote, &it.Aisle,
				&it.State, &it.InCartBy, &it.AddedBy); err != nil {
				return err
			}
			items = append(items, it)
		}
		return rows.Err()
	})
	return items, err
}

// CreateItem adds a free-text item to an active list (rule S7) and returns its
// ID. The item starts open.
func (s *Store) CreateItem(ctx context.Context, sc Scope, listID, userID string, in NewItem, now time.Time) (string, error) {
	text, err := cleanItemText(in.FreeText)
	if err != nil {
		return "", err
	}
	note, err := cleanQuantityNote(in.QuantityNote)
	if err != nil {
		return "", err
	}
	if err := checkAisle(in.Aisle); err != nil {
		return "", err
	}
	id := store.NewID()
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, sc, listID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM shopping_item WHERE list_id = ?`, listID).Scan(&count); err != nil {
			return err
		}
		if count >= maxItemsPerList {
			return ErrItemLimit
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO shopping_item (id, list_id, free_text, quantity_note, aisle, added_by, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, listID, text, store.NullIfEmpty(note), store.NullIfEmpty(in.Aisle), userID, store.Timestamp(now))
		return err
	})
	return id, err
}

// UpdateItem changes the text, quantity note, aisle or state of an item on an
// active list. Any member may set an item back to open or unavailable; an
// item in another member's cart stays there until then (rule S11).
func (s *Store) UpdateItem(ctx context.Context, sc Scope, listID, itemID, userID string, p ItemPatch) error {
	var text, note string
	var err error
	if p.FreeText != nil {
		if text, err = cleanItemText(*p.FreeText); err != nil {
			return err
		}
	}
	if p.QuantityNote != nil {
		if note, err = cleanQuantityNote(*p.QuantityNote); err != nil {
			return err
		}
	}
	if p.Aisle != nil {
		if err := checkAisle(*p.Aisle); err != nil {
			return err
		}
	}
	if p.State != nil && !slices.Contains([]string{StateOpen, StateInCart, StateUnavailable}, *p.State) {
		return ErrInvalidItemState
	}
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, sc, listID); err != nil {
			return err
		}
		var inCartBy string
		err := tx.QueryRowContext(ctx,
			`SELECT coalesce(in_cart_by, '') FROM shopping_item WHERE id = ? AND list_id = ?`,
			itemID, listID).Scan(&inCartBy)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrItemNotFound
		}
		if err != nil {
			return err
		}

		exec := func(query string, args ...any) error {
			_, err := tx.ExecContext(ctx, query, args...)
			return err
		}
		if p.FreeText != nil {
			if err := exec(`UPDATE shopping_item SET free_text = ? WHERE id = ?`, text, itemID); err != nil {
				return err
			}
		}
		if p.QuantityNote != nil {
			if err := exec(`UPDATE shopping_item SET quantity_note = ? WHERE id = ?`,
				store.NullIfEmpty(note), itemID); err != nil {
				return err
			}
		}
		if p.Aisle != nil {
			if err := exec(`UPDATE shopping_item SET aisle = ? WHERE id = ?`,
				store.NullIfEmpty(*p.Aisle), itemID); err != nil {
				return err
			}
		}
		if p.State != nil {
			// shortcut: in_cart is allowed without a shopping trip until the trip
			// exists (#134), which then requires the user's open trip.
			var cartOwner any
			if *p.State == StateInCart {
				if inCartBy != "" && inCartBy != userID {
					return ErrItemInOtherCart
				}
				cartOwner = userID
			}
			return exec(`UPDATE shopping_item SET state = ?, in_cart_by = ? WHERE id = ?`,
				*p.State, cartOwner, itemID)
		}
		return nil
	})
}

// DeleteItem removes an item from an active list for good.
func (s *Store) DeleteItem(ctx context.Context, sc Scope, listID, itemID string) error {
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, sc, listID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`DELETE FROM shopping_item WHERE id = ? AND list_id = ?`, itemID, listID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err == nil && n == 0 {
			return ErrItemNotFound
		}
		return err
	})
}

// listArchived reports whether a list of the scope is archived, or
// ErrListNotFound for a list of another scope (rule S1).
func listArchived(ctx context.Context, tx *sql.Tx, sc Scope, listID string) (bool, error) {
	cond, arg := sc.where()
	var archived bool
	err := tx.QueryRowContext(ctx,
		`SELECT archived_at IS NOT NULL FROM shopping_list WHERE id = ? AND `+cond,
		listID, arg).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrListNotFound
	}
	return archived, err
}

// requireActiveList refuses changes to the items of an archived list: it is
// read-only until restored (rule S5).
func requireActiveList(ctx context.Context, tx *sql.Tx, sc Scope, listID string) error {
	archived, err := listArchived(ctx, tx, sc, listID)
	if err == nil && archived {
		return ErrListArchived
	}
	return err
}

// cleanItemText trims the free text of an item and checks its length (rule S7).
func cleanItemText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if n := utf8.RuneCountInString(text); n < 1 || n > 100 {
		return "", ErrInvalidItemText
	}
	return text, nil
}

// cleanQuantityNote trims an optional quantity note (rule S7); empty means none.
func cleanQuantityNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 30 {
		return "", ErrInvalidQuantityNote
	}
	return note, nil
}

// checkAisle accepts an empty aisle (none) or one of the fixed aisles.
func checkAisle(aisle string) error {
	if aisle != "" && !slices.Contains(Aisles, aisle) {
		return ErrInvalidAisle
	}
	return nil
}
