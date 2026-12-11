-- Shopping lists, the base of the shopping module (rules S1-S6, issue #132).

-- S1: a list belongs to exactly one scope, a user or a household. Deleting
-- the account or the household removes its lists (S4).
CREATE TABLE shopping_list (
    id            TEXT PRIMARY KEY,
    user_id       TEXT REFERENCES user(id) ON DELETE CASCADE,
    household_id  TEXT REFERENCES household(id) ON DELETE CASCADE,
    name          TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 50),
    is_default    INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    archived_at   TEXT,
    created_at    TEXT NOT NULL,
    CHECK ((user_id IS NULL) <> (household_id IS NULL)),
    -- S6: the default list is never archived.
    CHECK (NOT (is_default = 1 AND archived_at IS NOT NULL))
);

-- S5: names are unique among the active lists of a scope, ignoring case.
CREATE UNIQUE INDEX shopping_list_user_name ON shopping_list (user_id, lower(name))
    WHERE user_id IS NOT NULL AND archived_at IS NULL;
CREATE UNIQUE INDEX shopping_list_household_name ON shopping_list (household_id, lower(name))
    WHERE household_id IS NOT NULL AND archived_at IS NULL;

-- S6: at most one default list per scope.
CREATE UNIQUE INDEX shopping_list_user_default ON shopping_list (user_id)
    WHERE user_id IS NOT NULL AND is_default = 1;
CREATE UNIQUE INDEX shopping_list_household_default ON shopping_list (household_id)
    WHERE household_id IS NOT NULL AND is_default = 1;
