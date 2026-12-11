-- Every price a product ever had, as the basis for price trends (rule C9,
-- issue #138). A null price records that it became unknown.
CREATE TABLE product_price (
    product_id   TEXT NOT NULL REFERENCES product(id) ON DELETE CASCADE,
    price_cents  INTEGER CHECK (price_cents BETWEEN 0 AND 100000000),
    changed_at   TEXT NOT NULL,
    changed_by   TEXT NOT NULL REFERENCES user(id)
);

CREATE INDEX product_price_product ON product_price (product_id, changed_at);

-- C9: history rows never change; they go only with their product. Only the
-- author may still pass to the placeholder (below).
CREATE TRIGGER product_price_no_update
BEFORE UPDATE OF product_id, price_cents, changed_at ON product_price
BEGIN
    SELECT RAISE(ABORT, 'price history cannot be changed');
END;

-- Products that already have a price start their history with it.
INSERT INTO product_price (product_id, price_cents, changed_at, changed_by)
SELECT id, price_cents, created_at, created_by FROM product WHERE price_cents IS NOT NULL;

-- A member who leaves a household hands their price changes to the placeholder.
CREATE TRIGGER product_price_member_leaves
AFTER DELETE ON household_member
BEGIN
    UPDATE product_price SET changed_by = 'former-member'
    WHERE changed_by = OLD.user_id
      AND product_id IN (SELECT id FROM product WHERE household_id = OLD.household_id);
END;
