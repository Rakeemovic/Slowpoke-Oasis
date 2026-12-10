-- Character attributes (rule G7, issue #66). Each coin entry keeps the
-- attribute and the courage mark its task had when the coins were credited,
-- so changing the category later or purging the task never moves or removes
-- attribute points.
ALTER TABLE coin_entry ADD COLUMN attribute TEXT CHECK (attribute IS NULL OR attribute IN
    ('strength', 'dexterity', 'constitution', 'intelligence', 'wisdom', 'charisma'));
ALTER TABLE coin_entry ADD COLUMN is_courage INTEGER NOT NULL DEFAULT 0 CHECK (is_courage IN (0, 1));

-- Entries credited before this migration take them from their task as it is now.
UPDATE coin_entry SET
    attribute = (SELECT c.attribute FROM task t JOIN task_category c ON c.id = t.category_id
                 WHERE t.id = coin_entry.task_id),
    is_courage = COALESCE((SELECT t.is_courage FROM task t WHERE t.id = coin_entry.task_id), 0)
WHERE task_id IS NOT NULL;
