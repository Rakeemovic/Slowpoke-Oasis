-- The shopping catalog: shops, articles and their products (rules C1-C11,
-- issue #137). Each belongs to one scope, a user or a household (S1), and only
-- references its own scope (S3): composite foreign keys pair an ID with the
-- scope column that is set; the other one is null, so its key is not checked.

CREATE TABLE shop (
    id            TEXT PRIMARY KEY,
    user_id       TEXT REFERENCES user(id) ON DELETE CASCADE,
    household_id  TEXT REFERENCES household(id) ON DELETE CASCADE,
    name          TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 50),
    created_by    TEXT NOT NULL REFERENCES user(id),
    archived_at   TEXT,
    created_at    TEXT NOT NULL,
    CHECK ((user_id IS NULL) <> (household_id IS NULL)),
    UNIQUE (id, user_id),
    UNIQUE (id, household_id)
);

-- C10: shop names are unique per scope, ignoring case, archived ones included.
CREATE UNIQUE INDEX shop_user_name ON shop (user_id, lower(name)) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX shop_household_name ON shop (household_id, lower(name)) WHERE household_id IS NOT NULL;

CREATE TABLE article (
    id            TEXT PRIMARY KEY,
    user_id       TEXT REFERENCES user(id) ON DELETE CASCADE,
    household_id  TEXT REFERENCES household(id) ON DELETE CASCADE,
    name          TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 50),
    -- C2: the base unit is g, ml or pieces.
    dimension     TEXT NOT NULL CHECK (dimension IN ('mass', 'volume', 'count')),
    -- C3: grams per piece, to convert between pieces and grams.
    piece_grams   INTEGER CHECK (piece_grams BETWEEN 1 AND 100000),
    -- C4: the fixed aisles in walking order.
    aisle         TEXT CHECK (aisle IN ('produce', 'bakery', 'dairy', 'meat_fish',
                      'pantry_goods', 'snacks', 'drinks', 'frozen', 'drugstore',
                      'household', 'pets', 'other')),
    created_by    TEXT NOT NULL REFERENCES user(id),
    archived_at   TEXT,
    created_at    TEXT NOT NULL,
    CHECK ((user_id IS NULL) <> (household_id IS NULL)),
    UNIQUE (id, user_id),
    UNIQUE (id, household_id)
);

-- C1: article names are unique per scope, ignoring case, archived ones included.
CREATE UNIQUE INDEX article_user_name ON article (user_id, lower(name)) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX article_household_name ON article (household_id, lower(name)) WHERE household_id IS NOT NULL;

CREATE TABLE product (
    id              TEXT PRIMARY KEY,
    article_id      TEXT NOT NULL,
    user_id         TEXT,
    household_id    TEXT,
    -- C6: empty means the article's name.
    name            TEXT CHECK (length(trim(name)) BETWEEN 1 AND 50),
    -- C7: the package size in the article's base unit; the price is unknown when null.
    package_amount  INTEGER NOT NULL CHECK (package_amount BETWEEN 1 AND 10000000),
    price_cents     INTEGER CHECK (price_cents BETWEEN 0 AND 100000000),
    shop_id         TEXT,
    is_default      INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    created_by      TEXT NOT NULL REFERENCES user(id),
    archived_at     TEXT,
    created_at      TEXT NOT NULL,
    CHECK ((user_id IS NULL) <> (household_id IS NULL)),
    -- C8: the default product is active.
    CHECK (NOT (is_default = 1 AND archived_at IS NOT NULL)),
    -- S3: the article and the shop belong to the product's scope.
    FOREIGN KEY (article_id, user_id) REFERENCES article (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (article_id, household_id) REFERENCES article (id, household_id) ON DELETE CASCADE,
    FOREIGN KEY (shop_id, user_id) REFERENCES shop (id, user_id),
    FOREIGN KEY (shop_id, household_id) REFERENCES shop (id, household_id)
);

CREATE INDEX product_article ON product (article_id);
CREATE INDEX product_shop ON product (shop_id);
-- C8: at most one default product per article.
CREATE UNIQUE INDEX product_default ON product (article_id) WHERE is_default = 1;

-- C10: a list may name the shop it is shopped at. Rebuilding shopping_list
-- for a composite foreign key would delete its items (dropping a table
-- cascades while foreign keys are on), so triggers keep the shop in the
-- list's scope instead (S3).
ALTER TABLE shopping_list ADD COLUMN shop_id TEXT REFERENCES shop(id);

CREATE TRIGGER shopping_list_shop_scope_insert
BEFORE INSERT ON shopping_list
WHEN NEW.shop_id IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM shop WHERE id = NEW.shop_id
      AND user_id IS NEW.user_id AND household_id IS NEW.household_id)
BEGIN
    SELECT RAISE(ABORT, 'the shop belongs to another scope');
END;

CREATE TRIGGER shopping_list_shop_scope_update
BEFORE UPDATE OF shop_id ON shopping_list
WHEN NEW.shop_id IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM shop WHERE id = NEW.shop_id
      AND user_id IS NEW.user_id AND household_id IS NEW.household_id)
BEGIN
    SELECT RAISE(ABORT, 'the shop belongs to another scope');
END;

-- A member who leaves a household (or deletes the account) hands what they
-- created in its catalog over to the placeholder.
CREATE TRIGGER shopping_catalog_member_leaves
AFTER DELETE ON household_member
BEGIN
    UPDATE shop SET created_by = 'former-member'
    WHERE created_by = OLD.user_id AND household_id = OLD.household_id;
    UPDATE article SET created_by = 'former-member'
    WHERE created_by = OLD.user_id AND household_id = OLD.household_id;
    UPDATE product SET created_by = 'former-member'
    WHERE created_by = OLD.user_id AND household_id = OLD.household_id;
END;
