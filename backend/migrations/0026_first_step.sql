-- First step of a task (rules Q21, Q22, issue #56): a small step under two
-- minutes that Today shows instead of the whole quest until it is checked off.
ALTER TABLE task ADD COLUMN first_step TEXT
    CHECK (first_step IS NULL OR length(trim(first_step)) BETWEEN 1 AND 200);
-- Only a task with a first step can have it checked off.
ALTER TABLE task ADD COLUMN first_step_done_at TEXT
    CHECK (first_step_done_at IS NULL OR first_step IS NOT NULL);
