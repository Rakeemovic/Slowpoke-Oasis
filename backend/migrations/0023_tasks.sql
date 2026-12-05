-- Personal tasks ("quests" in game mode) and their categories (rules Q1-Q11).

-- Q8: each user has their own task categories. The attribute (decided in
-- issue #61) says which character attribute the coins of its tasks feed.
CREATE TABLE task_category (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    name        TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 50),
    attribute   TEXT CHECK (attribute IS NULL OR attribute IN
                    ('strength', 'dexterity', 'constitution', 'intelligence', 'wisdom', 'charisma')),
    archived    INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    created_at  TEXT NOT NULL,
    UNIQUE (user_id, id)                                                         -- target for the composite foreign key
);
CREATE UNIQUE INDEX task_category_name_per_user ON task_category (user_id, lower(name));

CREATE TABLE task (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,         -- Q1
    title        TEXT NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 200), -- Q2
    note         TEXT CHECK (note IS NULL OR length(note) <= 2000),           -- Q2
    -- Q3: size in Fibonacci points, XS = 1 … XXL = 13; XS is a quick quest
    points       INTEGER CHECK (points IS NULL OR points IN (1, 2, 3, 5, 8, 13)),
    category_id  TEXT,                                                         -- Q5
    due_on       TEXT CHECK (due_on IS NULL
                             OR due_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),  -- Q4
    is_courage   INTEGER NOT NULL DEFAULT 0 CHECK (is_courage IN (0, 1)),     -- Q10
    done_at      TEXT,                                                         -- Q6: NULL while open
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,                                                         -- Q7: soft delete
    -- Q5: a task can only use a category of its own user
    FOREIGN KEY (user_id, category_id) REFERENCES task_category (user_id, id)
);
CREATE INDEX task_by_user ON task (user_id, deleted_at, done_at);

-- Q9: every existing user gets the default task categories, except the
-- placeholder for former household members, who never logs in. New users get
-- them at registration (defaultCategories in internal/tasks). This list is a
-- snapshot; later changes there only affect users who register afterwards.
CREATE TEMP TABLE default_task_category (name TEXT NOT NULL, attribute TEXT, position INTEGER NOT NULL);
INSERT INTO default_task_category (name, attribute, position) VALUES
    ('Household', 'strength', 1),
    ('Heavy chores', 'strength', 2),
    ('Garden', 'strength', 3),
    ('Sport', 'strength', 4),
    ('Repairs', 'dexterity', 5),
    ('Cooking', 'dexterity', 6),
    ('Crafts', 'dexterity', 7),
    ('Health', 'constitution', 8),
    ('Self-care', 'constitution', 9),
    ('Rest', 'constitution', 10),
    ('Learning', 'intelligence', 11),
    ('Paperwork', 'intelligence', 12),
    ('Finance', 'intelligence', 13),
    ('Planning', 'wisdom', 14),
    ('Reflection', 'wisdom', 15),
    ('Family', 'charisma', 16),
    ('Friends', 'charisma', 17),
    ('Caring', 'charisma', 18),
    ('Shopping', NULL, 19);

-- IDs use the same format as store.NewID in Go: 32 lower-case hex characters.
INSERT INTO task_category (id, user_id, name, attribute, created_at)
SELECT lower(hex(randomblob(16))), u.id, d.name, d.attribute, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM user u CROSS JOIN default_task_category d
WHERE u.id <> 'former-member'
ORDER BY u.id, d.position;

DROP TABLE default_task_category;
