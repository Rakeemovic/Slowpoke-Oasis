-- Items on shopping lists (rules S7, S11, issue #133). Article items, amounts,
-- products and price overrides come with the catalog (#137, #140) and the
-- shopping trip (#134, #144); their columns exist now and stay empty until
-- then. article_id and product_id get their composite foreign keys (rule S3)
-- when the catalog tables exist, which rebuilds this table.
CREATE TABLE shopping_item (
    id                    TEXT PRIMARY KEY,
    list_id               TEXT NOT NULL REFERENCES shopping_list(id) ON DELETE CASCADE,
    article_id            TEXT,
    free_text             TEXT CHECK (length(trim(free_text)) BETWEEN 1 AND 100),
    quantity_note         TEXT CHECK (length(trim(quantity_note)) BETWEEN 1 AND 30),
    -- Fixed aisles in walking order (rule C4).
    aisle                 TEXT CHECK (aisle IN ('produce', 'bakery', 'dairy', 'meat_fish',
                              'pantry_goods', 'snacks', 'drinks', 'frozen', 'drugstore',
                              'household', 'pets', 'other')),
    amount_needed         INTEGER CHECK (amount_needed > 0),
    packages              INTEGER CHECK (packages BETWEEN 1 AND 99),
    product_id            TEXT,
    state                 TEXT NOT NULL DEFAULT 'open'
                              CHECK (state IN ('open', 'in_cart', 'unavailable')),
    in_cart_by            TEXT REFERENCES user(id),
    price_override_cents  INTEGER CHECK (price_override_cents >= 0),
    added_during_trip     INTEGER NOT NULL DEFAULT 0 CHECK (added_during_trip IN (0, 1)),
    added_by              TEXT NOT NULL REFERENCES user(id),
    created_at            TEXT NOT NULL,
    -- S7: an article or a free text, never both; a quantity note only on free text.
    CHECK ((article_id IS NULL) <> (free_text IS NULL)),
    CHECK (quantity_note IS NULL OR free_text IS NOT NULL),
    -- S11: an item in a cart knows whose cart it is.
    CHECK ((state = 'in_cart') = (in_cart_by IS NOT NULL))
);

CREATE INDEX shopping_item_list ON shopping_item (list_id);

-- A member who leaves a household (or deletes the account) hands their items
-- over to the placeholder; items in their cart go back to open.
CREATE TRIGGER shopping_item_member_leaves
AFTER DELETE ON household_member
BEGIN
    UPDATE shopping_item SET state = 'open', in_cart_by = NULL
    WHERE in_cart_by = OLD.user_id
      AND list_id IN (SELECT id FROM shopping_list WHERE household_id = OLD.household_id);
    UPDATE shopping_item SET added_by = 'former-member'
    WHERE added_by = OLD.user_id
      AND list_id IN (SELECT id FROM shopping_list WHERE household_id = OLD.household_id);
END;
