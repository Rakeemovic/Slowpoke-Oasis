-- Routines (rules Q23-Q27, issue #78): personal quests that come back on
-- fixed weekdays. Each occurrence is a normal task row, so checking off,
-- coins and attributes work as for any quest.
CREATE TABLE routine (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    title            TEXT NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 200),
    points           INTEGER CHECK (points IS NULL OR points IN (1, 2, 3, 5, 8, 13)),
    category_id      TEXT,
    is_courage       INTEGER NOT NULL DEFAULT 0 CHECK (is_courage IN (0, 1)),
    -- Q23: bit 0 is Monday, bit 6 Sunday; at least one day.
    weekdays         INTEGER NOT NULL CHECK (weekdays BETWEEN 1 AND 127),
    -- Q23: only every other week, counted from the week of starts_on.
    every_other_week INTEGER NOT NULL DEFAULT 0 CHECK (every_other_week IN (0, 1)),
    -- Q24: the app's date when the routine was created; no occurrences before it.
    starts_on        TEXT NOT NULL CHECK (starts_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    archived_at      TEXT,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    FOREIGN KEY (user_id, category_id) REFERENCES task_category (user_id, id)
);
CREATE INDEX routine_by_user ON routine (user_id, archived_at);

-- An occurrence names its routine and its day (Q24).
ALTER TABLE task ADD COLUMN routine_id TEXT REFERENCES routine(id);
ALTER TABLE task ADD COLUMN routine_on TEXT;
-- Q24: one occurrence per routine and day, so generating again adds nothing.
-- Deleted occurrences count too, so a deleted one does not come back.
CREATE UNIQUE INDEX task_once_per_routine_day ON task (routine_id, routine_on)
    WHERE routine_id IS NOT NULL;
