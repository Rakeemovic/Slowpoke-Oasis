-- The teahouse: personal rewards that cost coins (rules G8-G11, issue #65).

-- G8: each user has their own rewards in three courses, priced freely.
CREATE TABLE reward (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    name        TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 100),
    course      TEXT NOT NULL CHECK (course IN ('tea', 'meal', 'sweets')),
    price       INTEGER NOT NULL CHECK (price BETWEEN 1 AND 9999),
    created_at  TEXT NOT NULL
);
CREATE INDEX reward_by_user ON reward (user_id);

-- G10: a redemption is a negative coin entry. It keeps the reward's name, so
-- the history still reads well when the reward is deleted, and the app's
-- date, which decides until when it can be undone (G11).
ALTER TABLE coin_entry ADD COLUMN reward_id TEXT REFERENCES reward(id) ON DELETE SET NULL;
ALTER TABLE coin_entry ADD COLUMN reward_name TEXT;
ALTER TABLE coin_entry ADD COLUMN redeemed_on TEXT;

-- G9: every existing user gets the starter rewards, except the placeholder
-- for former household members. New users get them at registration
-- (starterRewards in internal/rewards); this list is a snapshot.
CREATE TEMP TABLE starter_reward (name TEXT NOT NULL, course TEXT NOT NULL, price INTEGER NOT NULL, position INTEGER NOT NULL);
INSERT INTO starter_reward (name, course, price, position) VALUES
    ('A fancy tea or coffee', 'tea', 5, 1),
    ('An episode of a series', 'tea', 8, 2),
    ('A long bath', 'meal', 20, 3),
    ('Order takeaway', 'meal', 25, 4),
    ('A cinema evening', 'sweets', 60, 5),
    ('Something from my wish list', 'sweets', 100, 6);

INSERT INTO reward (id, user_id, name, course, price, created_at)
SELECT lower(hex(randomblob(16))), u.id, r.name, r.course, r.price, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM user u CROSS JOIN starter_reward r
WHERE u.id <> 'former-member'
ORDER BY u.id, r.position;

DROP TABLE starter_reward;
