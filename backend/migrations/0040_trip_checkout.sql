-- Finishing a shopping trip books its purchases (rules B9-B13, issue #144).

-- B13: the expenses a trip booked point at it. Only expenses may, so an
-- expense edited into another type loses the link; editing never fails over
-- it. Deleting the trip (with its shopper's account) keeps the bookings.
ALTER TABLE transactions ADD COLUMN shopping_trip_id TEXT REFERENCES shopping_trip(id) ON DELETE SET NULL;

CREATE INDEX transactions_shopping_trip ON transactions (shopping_trip_id) WHERE shopping_trip_id IS NOT NULL;

CREATE TRIGGER transactions_shopping_trip_expense
BEFORE INSERT ON transactions
WHEN NEW.shopping_trip_id IS NOT NULL AND NEW.type <> 'expense'
BEGIN
    SELECT RAISE(ABORT, 'only expenses belong to a shopping trip');
END;

CREATE TRIGGER transactions_shopping_trip_unlink
AFTER UPDATE OF type ON transactions
WHEN NEW.shopping_trip_id IS NOT NULL AND NEW.type <> 'expense'
BEGIN
    UPDATE transactions SET shopping_trip_id = NULL WHERE id = NEW.id;
END;

-- B11: what a finished trip bought. The name is kept as it was, so the row
-- stays readable when its article goes away; article_id is null for free
-- text. product_id and packages are set when all packages were of one product.
CREATE TABLE shopping_trip_item (
    id              TEXT PRIMARY KEY,
    trip_id         TEXT NOT NULL REFERENCES shopping_trip(id) ON DELETE CASCADE,
    article_id      TEXT REFERENCES article(id) ON DELETE SET NULL,
    name            TEXT NOT NULL,
    product_id      TEXT REFERENCES product(id) ON DELETE SET NULL,
    packages        INTEGER CHECK (packages BETWEEN 1 AND 99),
    bought_amount   INTEGER CHECK (bought_amount > 0),
    paid_cents      INTEGER NOT NULL CHECK (paid_cents > 0),
    ledger_id       TEXT REFERENCES ledger(id) ON DELETE SET NULL,
    category_id     TEXT REFERENCES category(id) ON DELETE SET NULL,
    is_spontaneous  INTEGER NOT NULL CHECK (is_spontaneous IN (0, 1))
);

CREATE INDEX shopping_trip_item_trip ON shopping_trip_item (trip_id);
