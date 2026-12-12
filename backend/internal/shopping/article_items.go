package shopping

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for article items, moving items and copying articles.
var (
	ErrInvalidArticle  = errors.New("unknown article")
	ErrInvalidProduct  = errors.New("unknown product of this article")
	ErrInvalidAmount   = errors.New("amount must be between 1 and 10000000 in the article's base unit")
	ErrInvalidPackages = errors.New("packages must be between 1 and 99")
	ErrSameScope       = errors.New("the article is already in this catalog")
	ErrInvalidUnit     = errors.New("unit must be g, kg, ml, l, tbsp, tsp or pc and fit the article's dimension")
	ErrNoPieceGrams    = errors.New("pieces and grams convert only when the article knows its grams per piece")
)

// Limits of an item's amounts (rule S8), the same as a product's package.
const (
	maxAmount   = 10000000
	maxPackages = 99
)

// NewArticleItem puts a catalog article on a list (rule S8). Amount is in
// Unit, or in the article's base unit without one (rule O1); Amount,
// Packages and ProductID are optional (zero or empty).
type NewArticleItem struct {
	ArticleID string
	Amount    int64
	Unit      string
	Packages  int
	ProductID string
}

// AddArticle puts an active article of the scope on an active list and
// returns the item's ID. An article already on the list is not added twice
// (rule S9): an amount is added to its manual source, packages to its
// packages, and without either it gets one package more. merged reports that.
func (s *Store) AddArticle(ctx context.Context, sc Scope, listID, userID string, in NewArticleItem, now time.Time) (id string, merged bool, err error) {
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, sc, listID); err != nil {
			return err
		}
		article, err := checkArticle(ctx, tx, sc, in.ArticleID)
		if err != nil {
			return err
		}
		if in.Amount, err = toBase(in.Amount, in.Unit, article); err != nil {
			return err
		}
		if err := checkItemAmounts(&in.Amount, &in.Packages); err != nil {
			return err
		}
		if err := checkProduct(ctx, tx, in.ArticleID, in.ProductID); err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `SELECT id FROM shopping_item WHERE list_id = ? AND article_id = ?`,
			listID, in.ArticleID).Scan(&id)
		if err == nil {
			merged = true
			return addToItem(ctx, tx, id, in)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := checkRoom(ctx, tx, listID); err != nil {
			return err
		}
		duringTrip, err := onTrip(ctx, tx, userID, listID)
		if err != nil {
			return err
		}
		id = store.NewID()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shopping_item (id, list_id, article_id, packages, product_id, added_by,
			                           added_during_trip, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, listID, in.ArticleID, nullIfZero(in.Packages), store.NullIfEmpty(in.ProductID), userID,
			duringTrip, store.Timestamp(now)); err != nil {
			return err
		}
		if err := addManual(ctx, tx, id, nullIfZero64(in.Amount)); err != nil {
			return err
		}
		return syncNeed(ctx, tx, id)
	})
	return id, merged, err
}

// addToItem adds a repeated article to its existing item (rule S9). Without
// manual packages and amounts the item stands for one package (S8), so
// adding without an amount makes it two.
func addToItem(ctx context.Context, tx *sql.Tx, itemID string, in NewArticleItem) error {
	if in.Packages > 0 || in.Amount == 0 {
		more := max(in.Packages, 1)
		// shortcut: more than 99 packages are capped silently, upgrade if users hit it.
		if _, err := tx.ExecContext(ctx, `
			UPDATE shopping_item
			SET packages = min(?, coalesce(packages, CASE WHEN amount_needed IS NULL THEN 1 ELSE 0 END) + ?)
			WHERE id = ?`, maxPackages, more, itemID); err != nil {
			return err
		}
	}
	if in.ProductID != "" {
		if _, err := tx.ExecContext(ctx,
			`UPDATE shopping_item SET product_id = ? WHERE id = ?`, in.ProductID, itemID); err != nil {
			return err
		}
	}
	if err := addManual(ctx, tx, itemID, nullIfZero64(in.Amount)); err != nil {
		return err
	}
	return syncNeed(ctx, tx, itemID)
}

// patchArticleItem applies the article fields of p (rule S8) to an article
// item; free-text items have none.
func patchArticleItem(ctx context.Context, tx *sql.Tx, sc Scope, itemID, articleID string, p ItemPatch) error {
	if articleID == "" {
		return nil
	}
	if p.Amount != nil {
		article, err := articleRow(ctx, tx, sc, articleID)
		if err != nil {
			return err
		}
		amount, err := toBase(*p.Amount, p.Unit, article)
		if err != nil {
			return err
		}
		if err := checkItemAmounts(&amount, nil); err != nil {
			return err
		}
		p.Amount = &amount
	}
	if p.ProductID != nil {
		if err := checkProduct(ctx, tx, articleID, *p.ProductID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shopping_item SET product_id = ? WHERE id = ?`,
			store.NullIfEmpty(*p.ProductID), itemID); err != nil {
			return err
		}
	}
	if p.Packages != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE shopping_item SET packages = ? WHERE id = ?`,
			nullIfZero(*p.Packages), itemID); err != nil {
			return err
		}
	}
	if p.Amount == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO shopping_item_source (id, item_id, kind, amount) VALUES (?, ?, 'manual', ?)
		ON CONFLICT (item_id) WHERE kind = 'manual' DO UPDATE SET amount = excluded.amount`,
		store.NewID(), itemID, nullIfZero64(*p.Amount)); err != nil {
		return err
	}
	return syncNeed(ctx, tx, itemID)
}

// addManual adds amount (nil = none) to the item's manual source, creating it
// if needed (rule S10).
func addManual(ctx context.Context, tx *sql.Tx, itemID string, amount any) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO shopping_item_source (id, item_id, kind, amount) VALUES (?, ?, 'manual', ?)
		ON CONFLICT (item_id) WHERE kind = 'manual' DO UPDATE SET amount = CASE
			WHEN excluded.amount IS NULL THEN amount
			ELSE min(?, coalesce(amount, 0) + excluded.amount) END`,
		store.NewID(), itemID, amount, maxAmount)
	return err
}

// syncNeed sets an item's amount_needed to the sum of its sources' amounts.
func syncNeed(ctx context.Context, tx *sql.Tx, itemID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE shopping_item SET amount_needed =
			(SELECT min(?, sum(amount)) FROM shopping_item_source WHERE item_id = ?)
		WHERE id = ?`, maxAmount, itemID, itemID)
	return err
}

// MoveItem moves an item to an active list, in the same or another scope
// (rule S12), and returns the item's ID there. An article item takes its
// amounts and sources along; in another scope its article is found by name or
// copied there (see CopyArticle), the product choice is dropped, and amounts
// are dropped if the article there measures in another unit. If the target
// list holds the article already, the item merges into that one. A moved item
// starts open, out of any cart and without the during-trip mark.
func (s *Store) MoveItem(ctx context.Context, from Scope, listID, itemID string, to Scope, targetListID string, a Actor, now time.Time) (string, error) {
	resultID := itemID
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireActiveList(ctx, tx, from, listID); err != nil {
			return err
		}
		if err := requireActiveList(ctx, tx, to, targetListID); err != nil {
			return err
		}
		var articleID, productID string
		var packages sql.NullInt64
		err := tx.QueryRowContext(ctx, `
			SELECT coalesce(article_id, ''), coalesce(product_id, ''), packages
			FROM shopping_item WHERE id = ? AND list_id = ?`, itemID, listID).Scan(&articleID, &productID, &packages)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrItemNotFound
		}
		if err != nil || listID == targetListID {
			return err
		}

		if articleID != "" && from != to {
			source, err := articleRow(ctx, tx, from, articleID)
			if err != nil {
				return err
			}
			if articleID, _, err = articleIn(ctx, tx, source, to, a, now); err != nil {
				return err
			}
			target, err := articleRow(ctx, tx, to, articleID)
			if err != nil {
				return err
			}
			if target.Dimension != source.Dimension {
				if _, err := tx.ExecContext(ctx,
					`UPDATE shopping_item_source SET amount = NULL WHERE item_id = ?`, itemID); err != nil {
					return err
				}
			}
			productID = ""
			// Recipes stay in their scope, so their requests become the item's own (S12).
			if err := recipeSourcesToManual(ctx, tx, itemID); err != nil {
				return err
			}
		}

		var existing string
		if articleID != "" {
			err := tx.QueryRowContext(ctx, `SELECT id FROM shopping_item WHERE list_id = ? AND article_id = ?`,
				targetListID, articleID).Scan(&existing)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		if existing != "" {
			resultID = existing
			return mergeInto(ctx, tx, itemID, existing, packages)
		}

		if err := checkRoom(ctx, tx, targetListID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE shopping_item SET list_id = ?, article_id = ?, product_id = ?,
			       state = 'open', in_cart_by = NULL, added_during_trip = 0
			WHERE id = ?`,
			targetListID, store.NullIfEmpty(articleID), store.NullIfEmpty(productID), itemID); err != nil {
			return err
		}
		return syncNeed(ctx, tx, itemID)
	})
	return resultID, err
}

// recipeSourcesToManual folds an item's recipe sources into its manual
// source, adding up their amounts (rule S12).
func recipeSourcesToManual(ctx context.Context, tx *sql.Tx, itemID string) error {
	var count int
	var amount sql.NullInt64
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*), sum(amount) FROM shopping_item_source WHERE item_id = ? AND kind = 'recipe'`, itemID).
		Scan(&count, &amount); err != nil || count == 0 {
		return err
	}
	if amount.Valid {
		amount.Int64 = min(amount.Int64, maxAmount)
	}
	if err := addManual(ctx, tx, itemID, amount); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM shopping_item_source WHERE item_id = ? AND kind = 'recipe'`, itemID)
	return err
}

// mergeInto moves the sources and manual packages of an item into another
// item of the same article and deletes it (rules S9, S12).
func mergeInto(ctx context.Context, tx *sql.Tx, itemID, targetID string, packages sql.NullInt64) error {
	var manual sql.NullInt64
	err := tx.QueryRowContext(ctx,
		`SELECT amount FROM shopping_item_source WHERE item_id = ? AND kind = 'manual'`, itemID).Scan(&manual)
	switch {
	case err == nil:
		if err := addManual(ctx, tx, targetID, manual); err != nil {
			return err
		}
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	for _, q := range []struct {
		query string
		args  []any
	}{
		{`DELETE FROM shopping_item_source WHERE item_id = ? AND kind = 'manual'`, []any{itemID}},
		{`UPDATE shopping_item_source SET item_id = ? WHERE item_id = ?`, []any{targetID, itemID}},
		{`UPDATE shopping_item SET packages = CASE WHEN packages IS NULL AND ? IS NULL THEN NULL
			ELSE min(?, coalesce(packages, 0) + coalesce(?, 0)) END WHERE id = ?`,
			[]any{packages, maxPackages, packages, targetID}},
		{`DELETE FROM shopping_item WHERE id = ?`, []any{itemID}},
	} {
		if _, err := tx.ExecContext(ctx, q.query, q.args...); err != nil {
			return err
		}
	}
	return syncNeed(ctx, tx, targetID)
}

// CopyArticle copies an article of one scope into the catalog of another and
// returns its ID there. An article of the same name there is used instead,
// restored if archived; otherwise the copy gets the active products, without
// their shops, and no budget category (rule S3). created reports a new one.
func (s *Store) CopyArticle(ctx context.Context, from Scope, articleID string, to Scope, a Actor, now time.Time) (id string, created bool, err error) {
	if from == to {
		return "", false, ErrSameScope
	}
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		source, err := articleRow(ctx, tx, from, articleID)
		if err != nil {
			return err
		}
		id, created, err = articleIn(ctx, tx, source, to, a, now)
		return err
	})
	return id, created, err
}

// articleIn finds the article named like source in the scope to, restoring it
// if archived, or creates a copy of source with its active products there.
func articleIn(ctx context.Context, tx *sql.Tx, source Article, to Scope, a Actor, now time.Time) (string, bool, error) {
	if id := existingArticle(ctx, tx, to, source.Name); id != "" {
		_, err := tx.ExecContext(ctx, `UPDATE article SET archived_at = NULL WHERE id = ?`, id)
		return id, false, err
	}
	cond, arg := to.where()
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM article WHERE `+cond, arg).Scan(&count); err != nil {
		return "", false, err
	}
	if count >= maxArticles {
		return "", false, ErrArticleLimit
	}
	id := store.NewID()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO article (id, user_id, household_id, name, dimension, piece_grams, aisle, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, store.NullIfEmpty(to.UserID), store.NullIfEmpty(to.HouseholdID), source.Name, source.Dimension,
		nullIfZero(source.PieceGrams), store.NullIfEmpty(source.Aisle), a.UserID, store.Timestamp(now)); err != nil {
		return "", false, err
	}

	// Read all products first: the database has one connection.
	rows, err := tx.QueryContext(ctx, `
		SELECT coalesce(name, ''), package_amount, price_cents FROM product
		WHERE article_id = ? AND archived_at IS NULL ORDER BY is_default DESC, created_at, rowid`, source.ID)
	if err != nil {
		return "", false, err
	}
	var products []NewProduct
	for rows.Next() {
		var p NewProduct
		if err := rows.Scan(&p.Name, &p.PackageAmount, &p.PriceCents); err != nil {
			rows.Close()
			return "", false, err
		}
		products = append(products, p)
	}
	if err := rows.Close(); err != nil {
		return "", false, err
	}
	for _, p := range products {
		if err := insertProduct(ctx, tx, to, a, id, store.NewID(), p, now); err != nil {
			return "", false, err
		}
	}
	return id, true, nil
}

// checkArticle returns an active article of the scope (rule S3).
func checkArticle(ctx context.Context, tx *sql.Tx, sc Scope, articleID string) (Article, error) {
	a, err := articleRow(ctx, tx, sc, articleID)
	if errors.Is(err, ErrArticleNotFound) {
		return a, ErrInvalidArticle
	}
	if err == nil && a.Archived {
		return a, ErrArticleArchived
	}
	return a, err
}

// unitFactors converts the input units into the base unit of their
// dimension: grams, milliliters or pieces (rule O1).
var unitFactors = map[string]struct {
	dimension string
	factor    int64
}{
	"g": {"mass", 1}, "kg": {"mass", 1000},
	"ml": {"volume", 1}, "l": {"volume", 1000}, "tbsp": {"volume", 15}, "tsp": {"volume", 5},
	"pc": {"count", 1},
}

// toBase converts amount in unit into the article's base unit (rules O1,
// O2). An empty unit means the base unit. Only pieces and grams convert into
// each other, through the article's grams per piece, rounding up.
func toBase(amount int64, unit string, a Article) (int64, error) {
	if unit == "" || amount == 0 {
		return amount, nil
	}
	u, ok := unitFactors[unit]
	if !ok {
		return 0, ErrInvalidUnit
	}
	if amount < 0 || amount > maxAmount {
		return 0, ErrInvalidAmount
	}
	n := amount * u.factor
	switch {
	case u.dimension == a.Dimension:
		return n, nil
	case u.dimension == "count" && a.Dimension == "mass" || u.dimension == "mass" && a.Dimension == "count":
		if a.PieceGrams == 0 {
			return 0, ErrNoPieceGrams
		}
		if a.Dimension == "mass" {
			return n * int64(a.PieceGrams), nil
		}
		return (n + int64(a.PieceGrams) - 1) / int64(a.PieceGrams), nil
	}
	return 0, ErrInvalidUnit
}

// checkProduct accepts no product or an active product of the article.
func checkProduct(ctx context.Context, tx *sql.Tx, articleID, productID string) error {
	if productID == "" {
		return nil
	}
	var archived bool
	err := tx.QueryRowContext(ctx,
		`SELECT archived_at IS NOT NULL FROM product WHERE id = ? AND article_id = ?`,
		productID, articleID).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidProduct
	}
	if err == nil && archived {
		return ErrProductArchived
	}
	return err
}

// checkItemAmounts checks optional amounts of an article item (rule S8); 0
// means none.
func checkItemAmounts(amount *int64, packages *int) error {
	if amount != nil && (*amount < 0 || *amount > maxAmount) {
		return ErrInvalidAmount
	}
	if packages != nil && (*packages < 0 || *packages > maxPackages) {
		return ErrInvalidPackages
	}
	return nil
}

// checkRoom refuses a new item on a full list (rule S7).
func checkRoom(ctx context.Context, tx *sql.Tx, listID string) error {
	var count int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM shopping_item WHERE list_id = ?`, listID).Scan(&count); err != nil {
		return err
	}
	if count >= maxItemsPerList {
		return ErrItemLimit
	}
	return nil
}

// nullIfZero64 stores 0 as NULL.
func nullIfZero64(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}
