-- Household quests (#71, rules H1-H4). A household quest is a task row with
-- household_id set; user_id stays its creator. The table is extended with ADD
-- COLUMN instead of rebuilt, because dropping task would delete all subtasks
-- through their cascade.
ALTER TABLE task ADD COLUMN household_id TEXT REFERENCES household(id) ON DELETE CASCADE;
-- H2: the member who holds the quest; NULL while it is in the household backlog.
ALTER TABLE task ADD COLUMN assignee_id TEXT REFERENCES user(id) ON DELETE SET NULL;
-- H5: set when the holder reports the quest done; done_at follows on confirmation.
ALTER TABLE task ADD COLUMN reported_at TEXT;
ALTER TABLE task ADD COLUMN confirmed_by TEXT REFERENCES user(id) ON DELETE SET NULL;
-- The user whose personal views (backlog, Today) show the task: its owner for
-- a personal task, its holder for a household quest (H3).
ALTER TABLE task ADD COLUMN holder_id TEXT
    GENERATED ALWAYS AS (CASE WHEN household_id IS NULL THEN user_id ELSE assignee_id END) VIRTUAL;

CREATE INDEX task_by_holder ON task (holder_id, deleted_at, done_at);
CREATE INDEX task_by_household ON task (household_id, deleted_at, done_at);

-- H6: every member may confirm the quests of others until the owner revokes it.
ALTER TABLE household_member ADD COLUMN can_confirm INTEGER NOT NULL DEFAULT 1 CHECK (can_confirm IN (0, 1));

-- H1: household quests have no category and are never routine occurrences;
-- the holder must be a member of the household.
CREATE TRIGGER household_quest_insert
BEFORE INSERT ON task
WHEN NEW.household_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'household quests have no category or routine')
    WHERE NEW.category_id IS NOT NULL OR NEW.routine_id IS NOT NULL;
    SELECT RAISE(ABORT, 'the holder is not a member of the household')
    WHERE NEW.assignee_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM household_member WHERE household_id = NEW.household_id AND user_id = NEW.assignee_id);
END;

CREATE TRIGGER household_quest_update
BEFORE UPDATE OF household_id, category_id, routine_id, assignee_id ON task
WHEN NEW.household_id IS NOT NULL OR OLD.household_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'a quest stays personal or household')
    WHERE NEW.household_id IS NOT OLD.household_id;
    SELECT RAISE(ABORT, 'household quests have no category or routine')
    WHERE NEW.category_id IS NOT NULL OR NEW.routine_id IS NOT NULL;
    SELECT RAISE(ABORT, 'the holder is not a member of the household')
    WHERE NEW.assignee_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM household_member WHERE household_id = NEW.household_id AND user_id = NEW.assignee_id);
END;

-- A member who leaves (or deletes the account) hands the quests they created
-- over to the placeholder; open quests they held go back to the backlog.
CREATE TRIGGER household_quest_member_leaves
AFTER DELETE ON household_member
BEGIN
    UPDATE task SET user_id = 'former-member'
    WHERE household_id = OLD.household_id AND user_id = OLD.user_id;
    UPDATE task SET assignee_id = NULL, reported_at = NULL, focus_date = NULL
    WHERE household_id = OLD.household_id AND assignee_id = OLD.user_id AND done_at IS NULL;
END;
