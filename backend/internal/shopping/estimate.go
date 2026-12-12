package shopping

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Estimate is what a list will probably cost (rules O4-O7). Nothing of it is
// stored. LedgerID is the ledger the list's scope books into, "" if the user
// has none.
type Estimate struct {
	LedgerID string
	Items    []ItemEstimate
	// Categories sums the priced items per budget category of their article.
	Categories []CategoryEstimate
	// UncategorizedCents sums the priced items whose article has no category.
	UncategorizedCents int64
	// UnpricedItems are the items without a known cost, free text included.
	UnpricedItems []string
	TotalCents    int64
}

// ItemEstimate is the plan for one item; free-text items have an empty one.
type ItemEstimate struct {
	ItemID     string
	ArticleID  string
	CategoryID string
	Plan
}

// CategoryEstimate is the estimated cost of the items of one category.
type CategoryEstimate struct {
	CategoryID string
	Cents      int64
}

// catalogProduct is a product as the estimate needs it.
type catalogProduct struct {
	PackageOption
	shopID   string
	archived bool
}

// Estimate plans the open and in-cart items of a list; unavailable ones are
// left out. Archived lists can be estimated too.
func (s *Store) Estimate(ctx context.Context, sc Scope, listID string) (Estimate, error) {
	var est Estimate
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		cond, arg := sc.where()
		var shopID string
		err := tx.QueryRowContext(ctx,
			`SELECT coalesce(shop_id, '') FROM shopping_list WHERE id = ? AND `+cond, listID, arg).Scan(&shopID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrListNotFound
		}
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `SELECT id FROM ledger WHERE `+cond+` AND (household_id IS NOT NULL OR is_primary = 1)`,
			arg).Scan(&est.LedgerID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		products, err := productsOfList(ctx, tx, listID)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT i.id, coalesce(i.article_id, ''), coalesce(i.amount_needed, 0), coalesce(i.packages, 0),
			       coalesce(i.product_id, ''), coalesce(a.category_id, '')
			FROM shopping_item i LEFT JOIN article a ON a.id = i.article_id
			WHERE i.list_id = ? AND i.state IN ('open', 'in_cart')
			ORDER BY i.created_at, i.rowid`, listID)
		if err != nil {
			return err
		}
		defer rows.Close()
		sums := map[string]int{}
		for rows.Next() {
			var it ItemEstimate
			var productID string
			var need int64
			var packages int
			if err := rows.Scan(&it.ItemID, &it.ArticleID, &need, &packages, &productID, &it.CategoryID); err != nil {
				return err
			}
			if it.ArticleID != "" {
				it.Plan = planItem(need, packages, productID, products[it.ArticleID], shopID)
			}
			est.Items = append(est.Items, it)
			switch {
			case it.CostCents == nil:
				est.UnpricedItems = append(est.UnpricedItems, it.ItemID)
				continue
			case it.CategoryID == "":
				est.UncategorizedCents += *it.CostCents
			default:
				i, ok := sums[it.CategoryID]
				if !ok {
					i = len(est.Categories)
					sums[it.CategoryID] = i
					est.Categories = append(est.Categories, CategoryEstimate{CategoryID: it.CategoryID})
				}
				est.Categories[i].Cents += *it.CostCents
			}
			est.TotalCents += *it.CostCents
		}
		return rows.Err()
	})
	return est, err
}

// productsOfList loads the products of the list's articles per article, the
// default first, then in the order they were added.
func productsOfList(ctx context.Context, tx *sql.Tx, listID string) (map[string][]catalogProduct, error) {
	return productsOf(ctx, tx, `SELECT article_id FROM shopping_item WHERE list_id = ?`, listID)
}

// productsOf loads the products of the articles the query selects, like
// productsOfList.
func productsOf(ctx context.Context, tx *sql.Tx, articles string, arg any) (map[string][]catalogProduct, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT article_id, id, package_amount, price_cents, coalesce(shop_id, ''), archived_at IS NOT NULL
		FROM product WHERE article_id IN (`+articles+`)
		ORDER BY is_default DESC, created_at, rowid`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]catalogProduct{}
	for rows.Next() {
		var articleID string
		var p catalogProduct
		if err := rows.Scan(&articleID, &p.ProductID, &p.PackageAmount, &p.PriceCents, &p.shopID, &p.archived); err != nil {
			return nil, err
		}
		out[articleID] = append(out[articleID], p)
	}
	return out, rows.Err()
}

// planItem plans one article item. The manual choice wins (rule S8): a chosen
// product, even an archived one, with the chosen packages or as many as the
// need takes; chosen packages without a product are of the first eligible
// product. Without a choice and without a need it is one package of the first
// eligible product (the default, if eligible); otherwise the optimization
// (O5) picks among the eligible products: active ones from the list's shop or
// without a shop (O4).
func planItem(need int64, packages int, productID string, products []catalogProduct, shopID string) Plan {
	var eligible []PackageOption
	for _, p := range products {
		if !p.archived && (shopID == "" || p.shopID == "" || p.shopID == shopID) {
			eligible = append(eligible, p.PackageOption)
		}
	}
	if productID != "" {
		for _, p := range products {
			if p.ProductID == productID {
				return planWith(need, packages, p.PackageOption)
			}
		}
	}
	if len(eligible) == 0 {
		return Plan{Rest: -need}
	}
	if packages > 0 || need == 0 {
		return planWith(need, packages, eligible[0])
	}
	return optimize(need, eligible)
}

// planWith buys packages of one product, or without a number as many as cover
// the need, at least one and at most 99.
func planWith(need int64, packages int, o PackageOption) Plan {
	if packages == 0 {
		packages = int(min(max((need+o.PackageAmount-1)/o.PackageAmount, 1), maxPackages))
	}
	return planOf(need, []PlanLine{{o, packages}})
}
