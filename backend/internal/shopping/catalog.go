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

// Errors for the catalog of articles and products.
var (
	ErrArticleNotFound      = errors.New("article not found")
	ErrProductNotFound      = errors.New("product not found")
	ErrInvalidArticleName   = errors.New("article name must have between 1 and 50 characters")
	ErrInvalidDimension     = errors.New("dimension must be mass, volume or count")
	ErrInvalidPieceGrams    = errors.New("grams per piece must be between 1 and 100000")
	ErrInvalidProductName   = errors.New("product name must have at most 50 characters")
	ErrInvalidPackageAmount = errors.New("package amount must be between 1 and 10000000")
	ErrInvalidPrice         = errors.New("price must be between 0 and 100000000 cents")
	ErrInvalidShop          = errors.New("unknown shop")
	ErrOnlyRestore          = errors.New("archived can only be set to false; remove with DELETE instead")
	ErrArticleLimit         = errors.New("a catalog holds at most 1000 articles, archived ones included")
	ErrProductLimit         = errors.New("an article has at most 20 active products")
	ErrDimensionInUse       = errors.New("the dimension cannot change once products or amounts use it")
	ErrArticleArchived      = errors.New("the article is archived; restore it first")
	ErrProductArchived      = errors.New("the product is archived; restore it first")
	ErrShopArchived         = errors.New("the shop is archived; restore it first")
	ErrInvalidCategory      = errors.New("category must be an expense category of the ledger this scope books into")
	ErrCategoryArchived     = errors.New("the category is archived; choose another one")
	ErrNotCreator           = errors.New("in a household only the creator or the owner can remove or restore this")
)

// ArticleNameUsedError answers a new article whose name the scope already has
// (rule C1). It carries the existing article, so the app can use it instead.
type ArticleNameUsedError struct {
	ArticleID string
}

func (e *ArticleNameUsedError) Error() string {
	return "an article with this name already exists"
}

const (
	// maxArticles keeps a catalog bounded; archived articles count too.
	maxArticles = 1000
	// maxActiveProducts keeps the product choice of an article short (rule C7).
	maxActiveProducts = 20
)

// Dimensions are the base units of articles: g, ml or pieces (rule C2).
var Dimensions = []string{"mass", "volume", "count"}

// Actor is the member acting in a scope. IsOwner is true for the household's
// owner and for a user in their own scope.
type Actor struct {
	UserID  string
	IsOwner bool
}

// mayRemove reports whether the actor may archive, delete or restore what
// createdBy made: in a household only its creator and the owner may.
func (a Actor) mayRemove(createdBy string) bool {
	return a.IsOwner || createdBy == a.UserID
}

// Article is a generic thing to buy, like "tomato paste", with its products.
// Optional fields are empty or zero when not set.
type Article struct {
	ID         string
	Name       string
	Dimension  string
	PieceGrams int
	Aisle      string
	CategoryID string
	Archived   bool
	CreatedBy  string
	Products   []Product
}

// Product is a concrete package of an article. PriceCents is nil when the
// price is unknown; Name is empty when the product goes by the article's name.
type Product struct {
	ID            string
	Name          string
	PackageAmount int64
	PriceCents    *int64
	ShopID        string
	IsDefault     bool
	Archived      bool
	CreatedBy     string
}

// NewArticle is an article to add, optionally with its first product.
type NewArticle struct {
	Name       string
	Dimension  string
	PieceGrams int
	Aisle      string
	CategoryID string
	Product    *NewProduct
}

// NewProduct is a product to add to an article.
type NewProduct struct {
	Name          string
	PackageAmount int64
	PriceCents    *int64
	ShopID        string
}

// ArticlePatch changes an article. Nil fields stay unchanged; PieceGrams 0,
// an empty aisle and an empty category remove them; Archived may only be
// false (restore).
type ArticlePatch struct {
	Name       *string
	Dimension  *string
	PieceGrams *int
	Aisle      *string
	CategoryID *string
	Archived   *bool
}

// ProductPatch changes a product. Nil fields stay unchanged; an empty name
// or shop removes it. SetPrice changes the price to PriceCents, where nil
// means unknown. Default may only be true, Archived only false (restore).
type ProductPatch struct {
	Name          *string
	PackageAmount *int64
	SetPrice      bool
	PriceCents    *int64
	ShopID        *string
	Default       *bool
	Archived      *bool
}

// Articles returns the catalog of a scope with all products: active articles
// first, by name; in each article the active products first, the default on
// top, then in the order they were added.
func (s *Store) Articles(ctx context.Context, sc Scope) ([]Article, error) {
	articles := []Article{}
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		cond, arg := sc.where()
		rows, err := tx.QueryContext(ctx, `
			SELECT id, name, dimension, coalesce(piece_grams, 0), coalesce(aisle, ''),
			       coalesce(category_id, ''), archived_at IS NOT NULL, created_by
			FROM article WHERE `+cond+`
			ORDER BY archived_at IS NOT NULL, lower(name), id`, arg)
		if err != nil {
			return err
		}
		index := map[string]int{}
		for rows.Next() {
			a := Article{Products: []Product{}}
			if err := rows.Scan(&a.ID, &a.Name, &a.Dimension, &a.PieceGrams, &a.Aisle, &a.CategoryID,
				&a.Archived, &a.CreatedBy); err != nil {
				rows.Close()
				return err
			}
			index[a.ID] = len(articles)
			articles = append(articles, a)
		}
		if err := rows.Close(); err != nil {
			return err
		}

		rows, err = tx.QueryContext(ctx, `
			SELECT article_id, id, coalesce(name, ''), package_amount, price_cents, coalesce(shop_id, ''),
			       is_default, archived_at IS NOT NULL, created_by
			FROM product WHERE `+cond+`
			ORDER BY archived_at IS NOT NULL, is_default DESC, created_at, rowid`, arg)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var articleID string
			var p Product
			if err := rows.Scan(&articleID, &p.ID, &p.Name, &p.PackageAmount, &p.PriceCents, &p.ShopID,
				&p.IsDefault, &p.Archived, &p.CreatedBy); err != nil {
				return err
			}
			a := &articles[index[articleID]]
			a.Products = append(a.Products, p)
		}
		return rows.Err()
	})
	return articles, err
}

// CreateArticle adds an article to a scope (rules C1-C5) and, if given, its
// first product, which becomes the default (C8). It returns both IDs; the
// product ID is empty without a product.
func (s *Store) CreateArticle(ctx context.Context, sc Scope, a Actor, in NewArticle, now time.Time) (string, string, error) {
	name, err := cleanName(in.Name, ErrInvalidArticleName)
	if err != nil {
		return "", "", err
	}
	if err := checkArticleFields(in.Dimension, in.PieceGrams, in.Aisle); err != nil {
		return "", "", err
	}
	var product NewProduct
	if in.Product != nil {
		if product, err = cleanNewProduct(*in.Product); err != nil {
			return "", "", err
		}
	}
	var articleID, productID string
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		articleID, productID, err = insertArticle(ctx, tx, sc, a, name, in, product, now)
		return err
	})
	if err != nil {
		return "", "", err
	}
	return articleID, productID, nil
}

// insertArticle stores a checked article, and its first product if in has
// one, inside the caller's transaction.
func insertArticle(ctx context.Context, tx *sql.Tx, sc Scope, a Actor, name string, in NewArticle, product NewProduct,
	now time.Time) (string, string, error) {
	cond, arg := sc.where()
	var existing string
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM article WHERE lower(name) = lower(?) AND `+cond, name, arg).Scan(&existing)
	if err == nil {
		return "", "", &ArticleNameUsedError{ArticleID: existing}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM article WHERE `+cond, arg).Scan(&count); err != nil {
		return "", "", err
	}
	if count >= maxArticles {
		return "", "", ErrArticleLimit
	}
	if err := checkCategory(ctx, tx, sc, in.CategoryID); err != nil {
		return "", "", err
	}
	articleID := store.NewID()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO article (id, user_id, household_id, name, dimension, piece_grams, aisle, category_id,
		                     created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		articleID, store.NullIfEmpty(sc.UserID), store.NullIfEmpty(sc.HouseholdID), name, in.Dimension,
		nullIfZero(in.PieceGrams), store.NullIfEmpty(in.Aisle), store.NullIfEmpty(in.CategoryID),
		a.UserID, store.Timestamp(now)); err != nil {
		return "", "", err
	}
	if in.Product == nil {
		return articleID, "", nil
	}
	productID := store.NewID()
	return articleID, productID, insertProduct(ctx, tx, sc, a, articleID, productID, product, now)
}

// UpdateArticle renames an article, changes its dimension (only while nothing
// uses it, C2), grams per piece, aisle or category (C5), or restores it.
func (s *Store) UpdateArticle(ctx context.Context, sc Scope, a Actor, articleID string, p ArticlePatch) error {
	var name string
	if p.Name != nil {
		var err error
		if name, err = cleanName(*p.Name, ErrInvalidArticleName); err != nil {
			return err
		}
	}
	if p.Archived != nil && *p.Archived {
		return ErrOnlyRestore
	}
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := articleRow(ctx, tx, sc, articleID)
		if err != nil {
			return err
		}
		if p.Archived != nil && current.Archived && !a.mayRemove(current.CreatedBy) {
			return ErrNotCreator
		}
		dimension, pieceGrams, aisle := current.Dimension, current.PieceGrams, current.Aisle
		if p.Dimension != nil {
			dimension = *p.Dimension
		}
		if p.PieceGrams != nil {
			pieceGrams = *p.PieceGrams
		}
		if p.Aisle != nil {
			aisle = *p.Aisle
		}
		if err := checkArticleFields(dimension, pieceGrams, aisle); err != nil {
			return err
		}
		categoryID := current.CategoryID
		if p.CategoryID != nil && *p.CategoryID != categoryID {
			// Like a booking, the article keeps a category archived later (K8).
			categoryID = *p.CategoryID
			if err := checkCategory(ctx, tx, sc, categoryID); err != nil {
				return err
			}
		}
		if dimension != current.Dimension {
			var used bool
			if err := tx.QueryRowContext(ctx, `
				SELECT EXISTS (SELECT 1 FROM product WHERE article_id = ?)
				    OR EXISTS (SELECT 1 FROM shopping_item WHERE article_id = ? AND amount_needed IS NOT NULL)
				    OR EXISTS (SELECT 1 FROM recipe_ingredient WHERE article_id = ? AND amount > 0)`,
				articleID, articleID, articleID).Scan(&used); err != nil {
				return err
			}
			if used {
				return ErrDimensionInUse
			}
		}
		if p.Name != nil {
			_, err := tx.ExecContext(ctx, `UPDATE article SET name = ? WHERE id = ?`, name, articleID)
			if store.IsUniqueViolation(err) {
				return &ArticleNameUsedError{ArticleID: existingArticle(ctx, tx, sc, name)}
			}
			if err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE article SET dimension = ?, piece_grams = ?, aisle = ?, category_id = ?,
			       archived_at = CASE WHEN ? THEN NULL ELSE archived_at END
			WHERE id = ?`,
			dimension, nullIfZero(pieceGrams), store.NullIfEmpty(aisle), store.NullIfEmpty(categoryID),
			p.Archived != nil, articleID)
		return err
	})
}

// RemoveArticle deletes an article with its products, or archives it while
// list items refer to it (rule C11). It reports whether it archived.
func (s *Store) RemoveArticle(ctx context.Context, sc Scope, a Actor, articleID string, now time.Time) (bool, error) {
	var archived bool
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := articleRow(ctx, tx, sc, articleID)
		if err != nil {
			return err
		}
		if !a.mayRemove(current.CreatedBy) {
			return ErrNotCreator
		}
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM shopping_item WHERE article_id = ?)
			     OR EXISTS (SELECT 1 FROM recipe_ingredient WHERE article_id = ?)`, articleID, articleID).Scan(&archived); err != nil {
			return err
		}
		if archived {
			_, err = tx.ExecContext(ctx,
				`UPDATE article SET archived_at = coalesce(archived_at, ?) WHERE id = ?`, store.Timestamp(now), articleID)
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM article WHERE id = ?`, articleID)
		return err
	})
	return archived, err
}

// CreateProduct adds a product to an active article (rules C6, C7) and
// returns its ID. The first active product becomes the default (C8).
func (s *Store) CreateProduct(ctx context.Context, sc Scope, a Actor, articleID string, in NewProduct, now time.Time) (string, error) {
	product, err := cleanNewProduct(in)
	if err != nil {
		return "", err
	}
	id := store.NewID()
	err = store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := articleRow(ctx, tx, sc, articleID)
		if err != nil {
			return err
		}
		if current.Archived {
			return ErrArticleArchived
		}
		return insertProduct(ctx, tx, sc, a, articleID, id, product, now)
	})
	return id, err
}

// UpdateProduct changes a product, makes it the default (C8) or restores it.
func (s *Store) UpdateProduct(ctx context.Context, sc Scope, a Actor, articleID, productID string, p ProductPatch, now time.Time) error {
	var name string
	if p.Name != nil {
		var err error
		if name, err = cleanProductName(*p.Name); err != nil {
			return err
		}
	}
	if p.PackageAmount != nil && !validPackageAmount(*p.PackageAmount) {
		return ErrInvalidPackageAmount
	}
	if p.SetPrice && !validPrice(p.PriceCents) {
		return ErrInvalidPrice
	}
	if p.Default != nil && !*p.Default {
		return ErrInvalidDefault
	}
	if p.Archived != nil && *p.Archived {
		return ErrOnlyRestore
	}
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := productRow(ctx, tx, sc, articleID, productID)
		if err != nil {
			return err
		}
		exec := func(query string, args ...any) error {
			_, err := tx.ExecContext(ctx, query, args...)
			return err
		}
		if p.Name != nil {
			if err := exec(`UPDATE product SET name = ? WHERE id = ?`, store.NullIfEmpty(name), productID); err != nil {
				return err
			}
		}
		if p.PackageAmount != nil {
			if err := exec(`UPDATE product SET package_amount = ? WHERE id = ?`, *p.PackageAmount, productID); err != nil {
				return err
			}
		}
		if p.SetPrice {
			if err := setPrice(ctx, tx, a, productID, p.PriceCents, now); err != nil {
				return err
			}
		}
		if p.ShopID != nil {
			if err := checkShop(ctx, tx, sc, *p.ShopID); err != nil {
				return err
			}
			if err := exec(`UPDATE product SET shop_id = ? WHERE id = ?`, store.NullIfEmpty(*p.ShopID), productID); err != nil {
				return err
			}
		}
		if p.Archived != nil && current.Archived {
			if !a.mayRemove(current.CreatedBy) {
				return ErrNotCreator
			}
			if err := checkRoomForProduct(ctx, tx, articleID); err != nil {
				return err
			}
			if err := exec(`UPDATE product SET archived_at = NULL WHERE id = ?`, productID); err != nil {
				return err
			}
			// A restored product is the default when the article has none (C8).
			if err := exec(`
				UPDATE product SET is_default = 1 WHERE id = ? AND NOT EXISTS
					(SELECT 1 FROM product WHERE article_id = ? AND is_default = 1)`, productID, articleID); err != nil {
				return err
			}
			current.Archived = false
		}
		if p.Default != nil && !current.IsDefault {
			if current.Archived {
				return ErrProductArchived
			}
			if err := exec(`UPDATE product SET is_default = 0 WHERE article_id = ? AND is_default = 1`, articleID); err != nil {
				return err
			}
			return exec(`UPDATE product SET is_default = 1 WHERE id = ?`, productID)
		}
		return nil
	})
}

// RemoveProduct deletes a product, or archives it while list items refer to
// it (rule C11). If it was the default, the oldest active product takes over
// (C8). It reports whether it archived.
func (s *Store) RemoveProduct(ctx context.Context, sc Scope, a Actor, articleID, productID string, now time.Time) (bool, error) {
	var archived bool
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := productRow(ctx, tx, sc, articleID, productID)
		if err != nil {
			return err
		}
		if !a.mayRemove(current.CreatedBy) {
			return ErrNotCreator
		}
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM shopping_item WHERE product_id = ?)`, productID).Scan(&archived); err != nil {
			return err
		}
		if archived {
			_, err = tx.ExecContext(ctx, `
				UPDATE product SET is_default = 0, archived_at = coalesce(archived_at, ?) WHERE id = ?`,
				store.Timestamp(now), productID)
		} else {
			_, err = tx.ExecContext(ctx, `DELETE FROM product WHERE id = ?`, productID)
		}
		if err != nil || !current.IsDefault {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE product SET is_default = 1 WHERE id = (
				SELECT id FROM product WHERE article_id = ? AND archived_at IS NULL
				ORDER BY created_at, rowid LIMIT 1)`, articleID)
		return err
	})
	return archived, err
}

// insertProduct adds a cleaned product to an article; it is the default when
// the article has no active default yet (C8).
func insertProduct(ctx context.Context, tx *sql.Tx, sc Scope, a Actor, articleID, id string, p NewProduct, now time.Time) error {
	if err := checkShop(ctx, tx, sc, p.ShopID); err != nil {
		return err
	}
	if err := checkRoomForProduct(ctx, tx, articleID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO product (id, article_id, user_id, household_id, name, package_amount, price_cents, shop_id,
		                     is_default, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?,
		        NOT EXISTS (SELECT 1 FROM product WHERE article_id = ? AND is_default = 1), ?, ?)`,
		id, articleID, store.NullIfEmpty(sc.UserID), store.NullIfEmpty(sc.HouseholdID), store.NullIfEmpty(p.Name),
		p.PackageAmount, p.PriceCents, store.NullIfEmpty(p.ShopID), articleID, a.UserID, store.Timestamp(now))
	if err != nil || p.PriceCents == nil {
		return err
	}
	return recordPrice(ctx, tx, a, id, p.PriceCents, now)
}

// setPrice changes a product's price and records the change (rule C9); the
// same price again is no change.
func setPrice(ctx context.Context, tx *sql.Tx, a Actor, productID string, cents *int64, now time.Time) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE product SET price_cents = ? WHERE id = ? AND price_cents IS NOT ?`, cents, productID, cents)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	return recordPrice(ctx, tx, a, productID, cents, now)
}

// recordPrice adds a row to a product's price history; nil records that the
// price became unknown.
func recordPrice(ctx context.Context, tx *sql.Tx, a Actor, productID string, cents *int64, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO product_price (product_id, price_cents, changed_at, changed_by) VALUES (?, ?, ?, ?)`,
		productID, cents, store.Timestamp(now), a.UserID)
	return err
}

// checkRoomForProduct refuses a 21st active product (rule C7).
func checkRoomForProduct(ctx context.Context, tx *sql.Tx, articleID string) error {
	var active int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM product WHERE article_id = ? AND archived_at IS NULL`, articleID).Scan(&active); err != nil {
		return err
	}
	if active >= maxActiveProducts {
		return ErrProductLimit
	}
	return nil
}

// checkShop accepts no shop or an active shop of the scope (rules C10, C11, S3).
func checkShop(ctx context.Context, tx *sql.Tx, sc Scope, shopID string) error {
	if shopID == "" {
		return nil
	}
	cond, arg := sc.where()
	var archived bool
	err := tx.QueryRowContext(ctx,
		`SELECT archived_at IS NOT NULL FROM shop WHERE id = ? AND `+cond, shopID, arg).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidShop
	}
	if err == nil && archived {
		return ErrShopArchived
	}
	return err
}

// checkCategory accepts no category or an active expense category of the
// ledger the scope books into: a household's ledger (L5) or a user's primary
// personal ledger (L6) (rule C5).
func checkCategory(ctx context.Context, tx *sql.Tx, sc Scope, categoryID string) error {
	if categoryID == "" {
		return nil
	}
	cond, arg := sc.where()
	var archived bool
	err := tx.QueryRowContext(ctx, `
		SELECT c.archived FROM category c
		WHERE c.id = ? AND NOT c.is_income AND c.ledger_id = (
		    SELECT id FROM ledger WHERE `+cond+` AND (household_id IS NOT NULL OR is_primary = 1))`,
		categoryID, arg).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCategory
	}
	if err == nil && archived {
		return ErrCategoryArchived
	}
	return err
}

// articleRow reads an article of the scope without its products.
func articleRow(ctx context.Context, tx *sql.Tx, sc Scope, articleID string) (Article, error) {
	cond, arg := sc.where()
	var a Article
	err := tx.QueryRowContext(ctx, `
		SELECT id, name, dimension, coalesce(piece_grams, 0), coalesce(aisle, ''), coalesce(category_id, ''),
		       archived_at IS NOT NULL, created_by
		FROM article WHERE id = ? AND `+cond, articleID, arg).
		Scan(&a.ID, &a.Name, &a.Dimension, &a.PieceGrams, &a.Aisle, &a.CategoryID, &a.Archived, &a.CreatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrArticleNotFound
	}
	return a, err
}

// productRow reads a product of an article of the scope.
func productRow(ctx context.Context, tx *sql.Tx, sc Scope, articleID, productID string) (Product, error) {
	cond, arg := sc.where()
	var p Product
	err := tx.QueryRowContext(ctx, `
		SELECT id, is_default, archived_at IS NOT NULL, created_by
		FROM product WHERE id = ? AND article_id = ? AND `+cond, productID, articleID, arg).
		Scan(&p.ID, &p.IsDefault, &p.Archived, &p.CreatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrProductNotFound
	}
	return p, err
}

// existingArticle finds the article of the scope with a name, for C1's answer.
func existingArticle(ctx context.Context, tx *sql.Tx, sc Scope, name string) string {
	cond, arg := sc.where()
	var id string
	_ = tx.QueryRowContext(ctx, `SELECT id FROM article WHERE lower(name) = lower(?) AND `+cond, name, arg).Scan(&id)
	return id
}

func checkArticleFields(dimension string, pieceGrams int, aisle string) error {
	if !slices.Contains(Dimensions, dimension) {
		return ErrInvalidDimension
	}
	if pieceGrams != 0 && (pieceGrams < 1 || pieceGrams > 100000) {
		return ErrInvalidPieceGrams
	}
	return checkAisle(aisle)
}

func cleanNewProduct(p NewProduct) (NewProduct, error) {
	name, err := cleanProductName(p.Name)
	if err != nil {
		return p, err
	}
	if !validPackageAmount(p.PackageAmount) {
		return p, ErrInvalidPackageAmount
	}
	if !validPrice(p.PriceCents) {
		return p, ErrInvalidPrice
	}
	p.Name = name
	return p, nil
}

// cleanName trims a required name of 1 to 50 characters.
func cleanName(name string, invalid error) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 50 {
		return "", invalid
	}
	return name, nil
}

// cleanProductName trims an optional product name (rule C6); empty means the
// article's name.
func cleanProductName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 50 {
		return "", ErrInvalidProductName
	}
	return name, nil
}

func validPackageAmount(amount int64) bool {
	return amount >= 1 && amount <= 10_000_000
}

// validPrice accepts an unknown price (nil) or 0 to 100,000,000 cents (C7).
func validPrice(cents *int64) bool {
	return cents == nil || (*cents >= 0 && *cents <= 100_000_000)
}

func nullIfZero(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

// PriceChange is one entry of a product's price history; PriceCents is nil
// when the price became unknown.
type PriceChange struct {
	PriceCents *int64
	ChangedAt  string
	ChangedBy  string
}

// Prices returns the price history of a product of the scope, oldest first
// (rule C9).
func (s *Store) Prices(ctx context.Context, sc Scope, articleID, productID string) ([]PriceChange, error) {
	prices := []PriceChange{}
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := productRow(ctx, tx, sc, articleID, productID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT price_cents, changed_at, changed_by FROM product_price
			WHERE product_id = ? ORDER BY changed_at, rowid`, productID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p PriceChange
			if err := rows.Scan(&p.PriceCents, &p.ChangedAt, &p.ChangedBy); err != nil {
				return err
			}
			prices = append(prices, p)
		}
		return rows.Err()
	})
	return prices, err
}
