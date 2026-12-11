-- Weekly rest at the campfire (rules Q31-Q33, issue #80).

-- Q32: one row per user and rest day once the weekly rest is completed; the
-- primary key makes sure it pays its coins only once. path holds the 1-3
-- intentions for the week as a JSON array of strings (Q33).
CREATE TABLE weekly_rest (
    user_id      TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    rest_on      TEXT NOT NULL CHECK (rest_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    path         TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(path)),
    completed_at TEXT NOT NULL,
    PRIMARY KEY (user_id, rest_on)
);
