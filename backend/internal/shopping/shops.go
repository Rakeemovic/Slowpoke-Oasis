package shopping

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for shops.
var (
	ErrShopNotFound    = errors.New("shop not found")
	ErrInvalidShopName = errors.New("shop name must have between 1 and 50 characters")
	ErrShopNameUsed    = errors.New("a shop with this name already exists")
	ErrShopLimit       = errors.New("a scope has at most 50 shops, archived ones included")
)

// maxShops keeps the shop choice short; archived shops count too.
const maxShops = 50

// Shop is a shop of a scope that products and lists may name (rule C10).
type Shop struct {
	ID        string
	Name      string
	Archived  bool
	CreatedBy string
}

// ShopPatch changes a shop. Nil fields stay unchanged; Archived may only be
// false (restore).
type ShopPatch struct {
	Name     *string
	Archived *bool
}

// Shops returns the shops of a scope, active ones first, by name.
func (s *Store) Shops(ctx context.Context, sc Scope) ([]Shop, error) {
	cond, arg := sc.where()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, archived_at IS NOT NULL, created_by FROM shop WHERE `+cond+`
		ORDER BY archived_at IS NOT NULL, lower(name), id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shops := []Shop{}
	for rows.Next() {
		var sh Shop
		if err := rows.Scan(&sh.ID, &sh.Name, &sh.Archived, &sh.CreatedBy); err != nil {
			return nil, err
		}
		shops = append(shops, sh)
	}
	return shops, rows.Err()
}

// CreateShop adds a shop to a scope (rule C10) and returns its ID.
func (s *Store) CreateShop(ctx context.Context, sc Scope, a Actor, name string, now time.Time) (string, error) {
	name, err := cleanName(name, ErrInvalidShopName)
	if err != nil {
		return "", err
	}
	id := store.NewID()
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		cond, arg := sc.where()
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM shop WHERE `+cond, arg).Scan(&count); err != nil {
			return err
		}
		if count >= maxShops {
			return ErrShopLimit
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO shop (id, user_id, household_id, name, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			id, store.NullIfEmpty(sc.UserID), store.NullIfEmpty(sc.HouseholdID), name, a.UserID, store.Timestamp(now))
		if store.IsUniqueViolation(err) {
			return ErrShopNameUsed
		}
		return err
	})
	return id, err
}

// UpdateShop renames or restores a shop.
func (s *Store) UpdateShop(ctx context.Context, sc Scope, a Actor, shopID string, p ShopPatch) error {
	var name string
	if p.Name != nil {
		var err error
		if name, err = cleanName(*p.Name, ErrInvalidShopName); err != nil {
			return err
		}
	}
	if p.Archived != nil && *p.Archived {
		return ErrOnlyRestore
	}
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := shopRow(ctx, tx, sc, shopID)
		if err != nil {
			return err
		}
		if p.Archived != nil && current.Archived && !a.mayRemove(current.CreatedBy) {
			return ErrNotCreator
		}
		if p.Name != nil {
			_, err := tx.ExecContext(ctx, `UPDATE shop SET name = ? WHERE id = ?`, name, shopID)
			if store.IsUniqueViolation(err) {
				return ErrShopNameUsed
			}
			if err != nil {
				return err
			}
		}
		if p.Archived != nil {
			_, err = tx.ExecContext(ctx, `UPDATE shop SET archived_at = NULL WHERE id = ?`, shopID)
		}
		return err
	})
}

// RemoveShop deletes a shop, or archives it while products or lists name it
// (rule C11). It reports whether it archived.
func (s *Store) RemoveShop(ctx context.Context, sc Scope, a Actor, shopID string, now time.Time) (bool, error) {
	var archived bool
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := shopRow(ctx, tx, sc, shopID)
		if err != nil {
			return err
		}
		if !a.mayRemove(current.CreatedBy) {
			return ErrNotCreator
		}
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM product WHERE shop_id = ?)
			    OR EXISTS (SELECT 1 FROM shopping_list WHERE shop_id = ?)`, shopID, shopID).Scan(&archived); err != nil {
			return err
		}
		if archived {
			_, err = tx.ExecContext(ctx,
				`UPDATE shop SET archived_at = coalesce(archived_at, ?) WHERE id = ?`, store.Timestamp(now), shopID)
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM shop WHERE id = ?`, shopID)
		return err
	})
	return archived, err
}

// shopRow reads a shop of the scope.
func shopRow(ctx context.Context, tx *sql.Tx, sc Scope, shopID string) (Shop, error) {
	cond, arg := sc.where()
	var sh Shop
	err := tx.QueryRowContext(ctx,
		`SELECT id, name, archived_at IS NOT NULL, created_by FROM shop WHERE id = ? AND `+cond, shopID, arg).
		Scan(&sh.ID, &sh.Name, &sh.Archived, &sh.CreatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return sh, ErrShopNotFound
	}
	return sh, err
}
