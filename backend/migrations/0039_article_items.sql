-- Catalog articles on shopping lists (rules S3, S8-S10, issue #140).

-- S9: a list holds an article at most once; adding it again adds to that item.
-- Free text is never merged.
CREATE UNIQUE INDEX shopping_item_one_per_article ON shopping_item (list_id, article_id)
WHERE article_id IS NOT NULL;

-- S10: why an article item is needed. Each source may bring an amount in the
-- article's base unit; the item's amount_needed is their sum. Recipes (#148)
-- and pantry items (#146) add their kinds later; recipe_id gets its foreign
-- key with the recipe table, and a null recipe_id on a recipe source then
-- stands for a deleted recipe.
CREATE TABLE shopping_item_source (
    id         TEXT PRIMARY KEY,
    item_id    TEXT NOT NULL REFERENCES shopping_item(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('manual', 'recipe', 'pantry')),
    amount     INTEGER CHECK (amount BETWEEN 1 AND 10000000),
    recipe_id  TEXT,
    servings   INTEGER CHECK (servings BETWEEN 1 AND 99),
    CHECK (kind = 'recipe' OR (recipe_id IS NULL AND servings IS NULL))
);

CREATE INDEX shopping_item_source_item ON shopping_item_source (item_id);
CREATE UNIQUE INDEX shopping_item_source_one_manual ON shopping_item_source (item_id)
WHERE kind = 'manual';

-- S3: an item's article belongs to the scope of its list, and its product to
-- that article. Triggers instead of composite foreign keys, as rebuilding
-- shopping_item would need scope columns that only repeat the list's.
CREATE TRIGGER shopping_item_article_scope_insert
BEFORE INSERT ON shopping_item
WHEN NEW.article_id IS NOT NULL AND (
    NOT EXISTS (
        SELECT 1 FROM article a JOIN shopping_list l ON l.id = NEW.list_id
        WHERE a.id = NEW.article_id AND a.user_id IS l.user_id AND a.household_id IS l.household_id)
    OR (NEW.product_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM product WHERE id = NEW.product_id AND article_id = NEW.article_id)))
BEGIN
    SELECT RAISE(ABORT, 'the article or product belongs to another scope');
END;

CREATE TRIGGER shopping_item_article_scope_update
BEFORE UPDATE OF list_id, article_id, product_id ON shopping_item
WHEN NEW.article_id IS NOT NULL AND (
    NOT EXISTS (
        SELECT 1 FROM article a JOIN shopping_list l ON l.id = NEW.list_id
        WHERE a.id = NEW.article_id AND a.user_id IS l.user_id AND a.household_id IS l.household_id)
    OR (NEW.product_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM product WHERE id = NEW.product_id AND article_id = NEW.article_id)))
BEGIN
    SELECT RAISE(ABORT, 'the article or product belongs to another scope');
END;
