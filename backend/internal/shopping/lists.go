// Package shopping contains the business rules of the shopping module:
// shopping lists per scope, their items and shopping trips (rules S, B).
package shopping

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for managing shopping lists.
var (
	ErrListNotFound          = errors.New("shopping list not found")
	ErrInvalidListName       = errors.New("list name must have between 1 and 50 characters")
	ErrInvalidDefault        = errors.New("is_default can only be set to true; make another list the default instead")
	ErrListNameUsed          = errors.New("another active shopping list already has this name")
	ErrListLimit             = errors.New("at most 20 shopping lists can be active at once")
	ErrDefaultMustStayActive = errors.New("the default shopping list cannot be archived; make another list the default first")
)

const (
	// maxActiveLists keeps the list picker short (rule S5).
	maxActiveLists = 20
	// defaultListName names the list every scope starts with (rule S6).
	defaultListName = "Shopping"
)

// Scope is who owns shopping data: a user or a household, never both (rule S1).
type Scope struct {
	UserID      string
	HouseholdID string
}

// where returns the condition that selects the scope's rows and its argument.
// The column name is fixed in code, never taken from input.
func (sc Scope) where() (string, string) {
	if sc.HouseholdID != "" {
		return "household_id = ?", sc.HouseholdID
	}
	return "user_id = ?", sc.UserID
}

// Store persists shopping data.
type Store struct {
	db *sql.DB
}

// New returns a Store backed by db.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// List is a stored shopping list.
type List struct {
	ID        string
	Name      string
	IsDefault bool
	Archived  bool
	// ShopID is the shop the list is shopped at, empty for none (rule C10).
	ShopID string
}

// ListPatch changes a shopping list. Nil fields stay unchanged. Default may
// only be true: the default moves to this list (rule S6).
type ListPatch struct {
	Name     *string
	Archived *bool
	Default  *bool
	// ShopID names an active shop of the scope; empty removes it (C10).
	ShopID *string
}

// Lists returns all lists of a scope: active ones first, the default list on
// top, then by name; archived ones last. A scope without lists gets its
// default list now (rule S6).
func (s *Store) Lists(ctx context.Context, sc Scope, now time.Time) ([]List, error) {
	lists := []List{}
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := ensureDefaultList(ctx, tx, sc, now); err != nil {
			return err
		}
		cond, arg := sc.where()
		rows, err := tx.QueryContext(ctx, `
			SELECT id, name, is_default, archived_at IS NOT NULL, coalesce(shop_id, '') FROM shopping_list
			WHERE `+cond+`
			ORDER BY archived_at IS NOT NULL, is_default DESC, lower(name), id`, arg)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l List
			if err := rows.Scan(&l.ID, &l.Name, &l.IsDefault, &l.Archived, &l.ShopID); err != nil {
				return err
			}
			lists = append(lists, l)
		}
		return rows.Err()
	})
	return lists, err
}

// CreateList adds an active list to a scope (rule S5) and returns its ID.
func (s *Store) CreateList(ctx context.Context, sc Scope, name string, now time.Time) (string, error) {
	name, err := cleanListName(name)
	if err != nil {
		return "", err
	}
	id := store.NewID()
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		// The default list comes first, so a scope never ends up without one.
		if err := ensureDefaultList(ctx, tx, sc, now); err != nil {
			return err
		}
		if err := checkRoomForList(ctx, tx, sc); err != nil {
			return err
		}
		return insertList(ctx, tx, sc, id, name, false, now)
	})
	return id, err
}

// UpdateList renames, archives, restores or makes a list the default
// (rules S5, S6), or sets its shop (C10).
func (s *Store) UpdateList(ctx context.Context, sc Scope, listID string, p ListPatch, now time.Time) error {
	if p.Default != nil && !*p.Default {
		return ErrInvalidDefault
	}
	var name string
	if p.Name != nil {
		var err error
		if name, err = cleanListName(*p.Name); err != nil {
			return err
		}
	}
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		cond, arg := sc.where()
		var isDefault, archived bool
		err := tx.QueryRowContext(ctx, `
			SELECT is_default, archived_at IS NOT NULL FROM shopping_list WHERE id = ? AND `+cond,
			listID, arg).Scan(&isDefault, &archived)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrListNotFound
		}
		if err != nil {
			return err
		}

		archive := archived
		if p.Archived != nil {
			archive = *p.Archived
		}
		becomesDefault := p.Default != nil && !isDefault
		if archive && (isDefault || becomesDefault) {
			return ErrDefaultMustStayActive
		}
		if archived && !archive {
			if err := checkRoomForList(ctx, tx, sc); err != nil {
				return err
			}
		}

		if p.Name != nil {
			if err := execList(ctx, tx, `UPDATE shopping_list SET name = ? WHERE id = ?`, name, listID); err != nil {
				return err
			}
		}
		if p.ShopID != nil {
			if err := checkShop(ctx, tx, sc, *p.ShopID); err != nil {
				return err
			}
			if err := execList(ctx, tx, `UPDATE shopping_list SET shop_id = ? WHERE id = ?`,
				store.NullIfEmpty(*p.ShopID), listID); err != nil {
				return err
			}
		}
		if p.Archived != nil && archive != archived {
			if err := execList(ctx, tx, `
				UPDATE shopping_list SET archived_at = CASE WHEN ? THEN ? END WHERE id = ?`,
				archive, store.Timestamp(now), listID); err != nil {
				return err
			}
		}
		if becomesDefault {
			// The old default steps down first: a scope has one default at a time.
			if _, err := tx.ExecContext(ctx,
				`UPDATE shopping_list SET is_default = 0 WHERE is_default = 1 AND `+cond, arg); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE shopping_list SET is_default = 1 WHERE id = ?`, listID); err != nil {
				return err
			}
		}
		return nil
	})
}

// ensureDefaultList creates the default list of a scope if it has none yet
// (rule S6). Running it again adds nothing.
func ensureDefaultList(ctx context.Context, tx *sql.Tx, sc Scope, now time.Time) error {
	cond, arg := sc.where()
	var exists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM shopping_list WHERE is_default = 1 AND `+cond+`)`, arg,
	).Scan(&exists); err != nil || exists {
		return err
	}
	return insertList(ctx, tx, sc, store.NewID(), defaultListName, true, now)
}

// checkRoomForList refuses a new active list when the scope is full (rule S5).
func checkRoomForList(ctx context.Context, tx *sql.Tx, sc Scope) error {
	cond, arg := sc.where()
	var active int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM shopping_list WHERE archived_at IS NULL AND `+cond, arg,
	).Scan(&active); err != nil {
		return err
	}
	if active >= maxActiveLists {
		return ErrListLimit
	}
	return nil
}

func insertList(ctx context.Context, tx *sql.Tx, sc Scope, id, name string, isDefault bool, now time.Time) error {
	return execList(ctx, tx, `
		INSERT INTO shopping_list (id, user_id, household_id, name, is_default, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, store.NullIfEmpty(sc.UserID), store.NullIfEmpty(sc.HouseholdID), name, isDefault, store.Timestamp(now))
}

// execList runs a statement on a list and reports a name clash as
// ErrListNameUsed (rule S5).
func execList(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	_, err := tx.ExecContext(ctx, query, args...)
	if store.IsUniqueViolation(err) {
		return ErrListNameUsed
	}
	return err
}

// cleanListName trims a list name and checks its length (rule S5).
func cleanListName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 50 {
		return "", ErrInvalidListName
	}
	return name, nil
}
