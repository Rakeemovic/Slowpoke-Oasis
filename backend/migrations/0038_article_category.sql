-- C5: an article may name the expense category it is booked to, in the
-- ledger its scope books into (issue #139). The app checks the ledger; the
-- foreign key only clears the reference when a whole ledger goes away.
-- Deleting a single category moves its articles to the target first (K2).
ALTER TABLE article ADD COLUMN category_id TEXT REFERENCES category(id) ON DELETE SET NULL;

-- K10: existing ledgers get the three new default categories of K4 with their
-- purpose, unless they already have one of that name (archived ones
-- included). Like a fallback (K6), they may go beyond the limit of K7.
CREATE TEMP TABLE new_category (name TEXT NOT NULL, purpose TEXT NOT NULL);
INSERT INTO new_category (name, purpose) VALUES
    ('Drugstore', 'need'),
    ('Pets', 'need'),
    ('Snacks', 'want');

-- IDs use the same format as newID in Go: 32 lower-case hex characters.
INSERT INTO category (id, ledger_id, name, is_income, purpose)
SELECT lower(hex(randomblob(16))), l.id, n.name, 0, n.purpose
FROM ledger l CROSS JOIN new_category n
WHERE NOT EXISTS (
    SELECT 1 FROM category c WHERE c.ledger_id = l.id AND lower(c.name) = lower(n.name));

DROP TABLE new_category;
