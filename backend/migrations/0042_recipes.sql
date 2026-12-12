-- Recipes with ingredients and steps (rules M1-M3, M8, issue #148). A recipe
-- belongs to one scope like the catalog (S1), and its ingredients are
-- articles of that scope only (S3, composite foreign keys as in 0036).
CREATE TABLE recipe (
    id            TEXT PRIMARY KEY,
    user_id       TEXT REFERENCES user(id) ON DELETE CASCADE,
    household_id  TEXT REFERENCES household(id) ON DELETE CASCADE,
    -- M1: names need not be unique.
    name          TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 100),
    servings      INTEGER NOT NULL CHECK (servings BETWEEN 1 AND 99),
    note          TEXT CHECK (length(note) BETWEEN 1 AND 2000),
    created_by    TEXT NOT NULL REFERENCES user(id),
    archived_at   TEXT,
    created_at    TEXT NOT NULL,
    CHECK ((user_id IS NULL) <> (household_id IS NULL)),
    UNIQUE (id, user_id),
    UNIQUE (id, household_id)
);

CREATE INDEX recipe_user ON recipe (user_id);
CREATE INDEX recipe_household ON recipe (household_id);

-- M2: each article once per recipe. The amount is in the article's base unit,
-- 0 meaning "to taste"; unit is only how the app shows it. No ON DELETE for
-- the article: an article a recipe uses is archived, never deleted (C11).
CREATE TABLE recipe_ingredient (
    recipe_id     TEXT NOT NULL,
    article_id    TEXT NOT NULL,
    user_id       TEXT,
    household_id  TEXT,
    position      INTEGER NOT NULL,
    amount        INTEGER NOT NULL CHECK (amount BETWEEN 0 AND 10000000),
    unit          TEXT CHECK (unit IN ('g', 'kg', 'ml', 'l', 'tbsp', 'tsp', 'pc')),
    PRIMARY KEY (recipe_id, article_id),
    CHECK ((user_id IS NULL) <> (household_id IS NULL)),
    FOREIGN KEY (recipe_id, user_id) REFERENCES recipe (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (recipe_id, household_id) REFERENCES recipe (id, household_id) ON DELETE CASCADE,
    FOREIGN KEY (article_id, user_id) REFERENCES article (id, user_id),
    FOREIGN KEY (article_id, household_id) REFERENCES article (id, household_id)
);

CREATE INDEX recipe_ingredient_article ON recipe_ingredient (article_id);

-- M3: steps in order.
CREATE TABLE recipe_step (
    recipe_id  TEXT NOT NULL REFERENCES recipe(id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    text       TEXT NOT NULL CHECK (length(trim(text)) BETWEEN 1 AND 1000),
    PRIMARY KEY (recipe_id, position)
);

-- M8, S10: a recipe source on a list points to its recipe and stays with its
-- amount, as "deleted recipe", when the recipe goes. Adding the foreign key
-- means rebuilding the table; nothing refers to it, so dropping it cascades
-- nowhere.
CREATE TABLE shopping_item_source_new (
    id         TEXT PRIMARY KEY,
    item_id    TEXT NOT NULL REFERENCES shopping_item(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('manual', 'recipe', 'pantry')),
    amount     INTEGER CHECK (amount BETWEEN 1 AND 10000000),
    recipe_id  TEXT REFERENCES recipe(id) ON DELETE SET NULL,
    servings   INTEGER CHECK (servings BETWEEN 1 AND 99),
    CHECK (kind = 'recipe' OR (recipe_id IS NULL AND servings IS NULL))
);

-- No recipe existed before, so no source names one.
INSERT INTO shopping_item_source_new (id, item_id, kind, amount, recipe_id, servings)
SELECT id, item_id, kind, amount, NULL, servings FROM shopping_item_source;

DROP TABLE shopping_item_source;
ALTER TABLE shopping_item_source_new RENAME TO shopping_item_source;

CREATE INDEX shopping_item_source_item ON shopping_item_source (item_id);
CREATE INDEX shopping_item_source_recipe ON shopping_item_source (recipe_id);
CREATE UNIQUE INDEX shopping_item_source_one_manual ON shopping_item_source (item_id)
WHERE kind = 'manual';

-- A member who leaves a household hands their recipes there to the
-- placeholder, like the catalog (0036).
CREATE TRIGGER recipe_member_leaves
AFTER DELETE ON household_member
BEGIN
    UPDATE recipe SET created_by = 'former-member'
    WHERE created_by = OLD.user_id AND household_id = OLD.household_id;
END;
