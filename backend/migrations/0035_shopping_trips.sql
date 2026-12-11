-- Shopping trips: one visit to a shop by one person, covering one or more
-- lists (rules B1-B3, issue #134). paid_from, split_receipts and reconciled
-- are set when the trip is finished (#144).
CREATE TABLE shopping_trip (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    started_at      TEXT NOT NULL,
    finished_at     TEXT,
    paid_from       TEXT CHECK (paid_from IN ('household_pot', 'personal')),
    split_receipts  INTEGER CHECK (split_receipts IN (0, 1)),
    reconciled      INTEGER CHECK (reconciled IN (0, 1))
);

-- B1: at most one open trip per user.
CREATE UNIQUE INDEX shopping_trip_open ON shopping_trip (user_id) WHERE finished_at IS NULL;

CREATE TABLE shopping_trip_list (
    trip_id  TEXT NOT NULL REFERENCES shopping_trip(id) ON DELETE CASCADE,
    list_id  TEXT NOT NULL REFERENCES shopping_list(id) ON DELETE CASCADE,
    PRIMARY KEY (trip_id, list_id)
);

CREATE INDEX shopping_trip_list_list ON shopping_trip_list (list_id);

-- A member who leaves a household no longer shops its lists in an open trip.
CREATE TRIGGER shopping_trip_member_leaves
AFTER DELETE ON household_member
BEGIN
    DELETE FROM shopping_trip_list
    WHERE list_id IN (SELECT id FROM shopping_list WHERE household_id = OLD.household_id)
      AND trip_id IN (SELECT id FROM shopping_trip WHERE user_id = OLD.user_id AND finished_at IS NULL);
END;

-- S11: from now on an item is only in a cart during its shopper's trip. Items
-- put there before trips existed go back to open.
UPDATE shopping_item SET state = 'open', in_cart_by = NULL WHERE state = 'in_cart';
