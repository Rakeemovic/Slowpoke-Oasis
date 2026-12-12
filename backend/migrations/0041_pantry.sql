-- Pantry items: staples a scope keeps at home (rules I1-I6, issue #146).
-- The article decides the scope, so a pantry item never crosses scopes (S3).
-- quantity stays empty in the MVP; real stock levels can fill it later (I6).
CREATE TABLE pantry_item (
    article_id TEXT PRIMARY KEY REFERENCES article(id) ON DELETE CASCADE,
    state      TEXT NOT NULL DEFAULT 'stocked' CHECK (state IN ('stocked', 'low', 'out')),
    quantity   INTEGER CHECK (quantity BETWEEN 0 AND 10000000),
    updated_by TEXT NOT NULL REFERENCES user(id),
    updated_at TEXT NOT NULL
);

-- A member leaving a household hands their last pantry change to the
-- placeholder, like articles and products (0036).
CREATE TRIGGER pantry_item_former_member
AFTER DELETE ON household_member
BEGIN
    UPDATE pantry_item SET updated_by = 'former-member'
    WHERE updated_by = OLD.user_id
      AND article_id IN (SELECT id FROM article WHERE household_id = OLD.household_id);
END;
