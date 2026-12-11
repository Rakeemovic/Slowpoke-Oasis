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
	ErrNotShoppingList     = errors.New("items go into the cart only while shopping their list; start a shopping trip with it first")
	ErrNotFreeText         = errors.New("only free-text items have a text and a quantity note")
	ErrNotArticleItem      = errors.New("only article items have an amount, packages and a product")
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

// Item is an item on a shopping list: a free text or a catalog article (rule
// S7). Optional fields are empty or zero when not set.
type Item struct {
	ID        string
	FreeText  string
	ArticleID string
	// ArticleName, ArticleDimension and ArticleAisle describe the article,
	// empty for free text. The item's own Aisle wins over the article's.
	ArticleName      string
	ArticleDimension string
	ArticleAisle     string
	// AmountNeeded is the sum of the sources' amounts in the article's base
	// unit, nil without any (rule S10).
	AmountNeeded *int64
	// Packages and ProductID are the manual choice (rule S8).
	Packages     int
	ProductID    string
	Sources      []Source
	QuantityNote string
	Aisle        string
	State        string
	InCartBy     string
	AddedBy      string
	// AddedDuringTrip marks items their author added while shopping the list
	// (rule B2).
	AddedDuringTrip bool
}

// NewItem is a free-text item to add (rule S7).
type NewItem struct {
	FreeText     string
	QuantityNote string
	Aisle        string
}

// Source is a reason for an article item (rule S10).
type Source struct {
	Kind     string
	Amount   *int64
	RecipeID string
	Servings int
}

// ItemPatch changes an item. Nil fields stay unchanged; an empty quantity
// note, aisle or product and an amount or packages of 0 remove them. Text and
// quantity note are for free-text items, amount, packages and product for
// article items.
type ItemPatch struct {
	FreeText     *string
	QuantityNote *string
	Aisle        *string
	State        *string
	Amount       *int64
	Unit         string // of Amount; empty = the article's base unit (rule O1)
	Packages     *int
	ProductID    *string
}

// Items returns the items of a list in the order they were added.
func (s *Store) Items(ctx context.Context, sc Scope, listID string) ([]Item, error) {
	items := []Item{}
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := listArchived(ctx, tx, sc, listID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT i.id, coalesce(i.free_text, ''), coalesce(i.article_id, ''), coalesce(a.name, ''),
			       coalesce(a.dimension, ''), coalesce(a.aisle, ''), i.amount_needed,
			       coalesce(i.packages, 0), coalesce(i.product_id, ''), coalesce(i.quantity_note, ''), coalesce(i.aisle, ''),
			       i.state, coalesce(i.in_cart_by, ''), i.added_by, i.added_during_trip
			FROM shopping_item i LEFT JOIN article a ON a.id = i.article_id
			WHERE i.list_id = ?
			ORDER BY i.created_at, i.rowid`, listID)
		if err != nil {
			return err
		}
		index := map[string]int{}
		for rows.Next() {
			var it Item
			if err := rows.Scan(&it.ID, &it.FreeText, &it.ArticleID, &it.ArticleName, &it.ArticleDimension, &it.ArticleAisle, &it.AmountNeeded, &it.Packages,
				&it.ProductID, &it.QuantityNote, &it.Aisle,
				&it.State, &it.InCartBy, &it.AddedBy, &it.AddedDuringTrip); err != nil {
				rows.Close()
				return err
			}
			index[it.ID] = len(items)
			items = append(items, it)
		}
		if err := rows.Close(); err != nil {
			return err
		}

		rows, err = tx.QueryContext(ctx, `
			SELECT s.item_id, s.kind, s.amount, coalesce(s.recipe_id, ''), coalesce(s.servings, 0)
			FROM shopping_item_source s JOIN shopping_item i ON i.id = s.item_id
			WHERE i.list_id = ? ORDER BY s.rowid`, listID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var itemID string
			var src Source
			if err := rows.Scan(&itemID, &src.Kind, &src.Amount, &src.RecipeID, &src.Servings); err != nil {
				return err
			}
			it := &items[index[itemID]]
			it.Sources = append(it.Sources, src)
		}
		return rows.Err()
	})
	return items, err
}

// CreateItem adds a free-text item to an active list (rule S7) and returns its
// ID. The item starts open; added during the user's trip with this list, it
// is marked (rule B2).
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
		if err := checkRoom(ctx, tx, listID); err != nil {
			return err
		}
		duringTrip, err := onTrip(ctx, tx, userID, listID)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO shopping_item (id, list_id, free_text, quantity_note, aisle, added_by,
			                           added_during_trip, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, listID, text, store.NullIfEmpty(note), store.NullIfEmpty(in.Aisle), userID,
			duringTrip, store.Timestamp(now))
		return err
	})
	return id, err
}

// UpdateItem changes the text, quantity note, aisle or state of an item on an
// active list. Any member may set an item back to open or unavailable; an
// item in another member's cart stays there until then. Only a member
// shopping the list in an open trip puts items into the cart (rule S11).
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
	if err := checkItemAmounts(nil, p.Packages); err != nil {
		return err
	}
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, sc, listID); err != nil {
			return err
		}
		var inCartBy, articleID string
		err := tx.QueryRowContext(ctx,
			`SELECT coalesce(in_cart_by, ''), coalesce(article_id, '') FROM shopping_item WHERE id = ? AND list_id = ?`,
			itemID, listID).Scan(&inCartBy, &articleID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrItemNotFound
		}
		if err != nil {
			return err
		}
		isArticle := articleID != ""
		if isArticle && (p.FreeText != nil || p.QuantityNote != nil) {
			return ErrNotFreeText
		}
		if !isArticle && (p.Amount != nil || p.Packages != nil || p.ProductID != nil) {
			return ErrNotArticleItem
		}
		if err := patchArticleItem(ctx, tx, sc, itemID, articleID, p); err != nil {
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
			var cartOwner any
			if *p.State == StateInCart {
				if inCartBy != "" && inCartBy != userID {
					return ErrItemInOtherCart
				}
				shopping, err := onTrip(ctx, tx, userID, listID)
				if err != nil {
					return err
				}
				if !shopping {
					return ErrNotShoppingList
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
