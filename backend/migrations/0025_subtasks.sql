-- Subtasks of personal tasks (rules Q16-Q20, issue #55).

-- Q16: the user marks a big task as a warden, independent of its size. Only
-- the subtasks of a warden carry a size of their own (coins later).
ALTER TABLE task ADD COLUMN is_warden INTEGER NOT NULL DEFAULT 0 CHECK (is_warden IN (0, 1));

CREATE TABLE subtask (
    id          TEXT PRIMARY KEY,
    -- Q17: a subtask belongs to one task and goes with it when the task is
    -- removed for good (cleanup job or account deletion).
    task_id     TEXT NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    title       TEXT NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 200),
    -- Q18: XS = 1, S = 2, M = 3; NULL counts as XS on a warden
    points      INTEGER CHECK (points IS NULL OR points IN (1, 2, 3)),
    position    INTEGER NOT NULL,                                             -- Q19: order within the task
    done_at     TEXT,                                                          -- Q20: NULL while open
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX subtask_by_task ON subtask (task_id, position);
