-- Coin ledger (rules G1-G5, issue #62). Every coin earned or spent is one
-- entry; balance and XP are computed from the entries, never stored.
CREATE TABLE coin_entry (
    id           TEXT PRIMARY KEY,
    -- G1: the owner is a user or a household, never both. Households get
    -- entries with the household board (#71).
    user_id      TEXT REFERENCES user(id) ON DELETE CASCADE,
    household_id TEXT REFERENCES household(id) ON DELETE CASCADE,
    amount       INTEGER NOT NULL CHECK (amount <> 0),
    -- G3: what the coins are for, e.g. task, subtask, warden_bonus. Not a
    -- CHECK list, because later sources (streak, rewards) would need the
    -- table rebuilt; the app only writes the reasons it knows.
    reason       TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 30),
    -- What earned the coins. The entry stays when the task or subtask is
    -- removed for good, so the coins (and XP) are kept (G4).
    task_id      TEXT REFERENCES task(id) ON DELETE SET NULL,
    subtask_id   TEXT REFERENCES subtask(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    CHECK ((user_id IS NULL) <> (household_id IS NULL))
);
CREATE INDEX coin_entry_by_user ON coin_entry (user_id);
CREATE INDEX coin_entry_by_household ON coin_entry (household_id);
-- G4: a task pays its coins and its warden bonus once, a subtask once, even
-- if it is reopened and checked off again.
CREATE UNIQUE INDEX coin_entry_once_per_task ON coin_entry (task_id, reason)
    WHERE task_id IS NOT NULL AND reason IN ('task', 'warden_bonus');
CREATE UNIQUE INDEX coin_entry_once_per_subtask ON coin_entry (subtask_id)
    WHERE subtask_id IS NOT NULL;
