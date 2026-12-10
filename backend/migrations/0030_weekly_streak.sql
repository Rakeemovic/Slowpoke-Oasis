-- Weekly streak (rules Q28-Q30, issue #79).

-- Q29: a week the user rests at the oasis; it pauses the streak. week_of is
-- the Monday of the week.
CREATE TABLE rest_week (
    user_id TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    week_of TEXT NOT NULL CHECK (week_of GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    PRIMARY KEY (user_id, week_of)
);

-- Q30: the streak bonus names its week (its Monday) and is paid once per
-- user and week.
ALTER TABLE coin_entry ADD COLUMN week_of TEXT;
CREATE UNIQUE INDEX coin_entry_once_per_week ON coin_entry (user_id, week_of)
    WHERE week_of IS NOT NULL;
