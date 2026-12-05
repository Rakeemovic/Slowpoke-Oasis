-- The Today view (rules Q12-Q14): a task is on Today when focus_date is the
-- app's current date. Open tasks of earlier days are back in the backlog
-- without any change, so nothing is ever "overdue".
ALTER TABLE task ADD COLUMN focus_date TEXT
    CHECK (focus_date IS NULL OR focus_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]');

CREATE INDEX task_by_focus_date ON task (user_id, focus_date);
