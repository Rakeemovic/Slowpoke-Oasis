-- Rate-limit events (rules A6, A11). Kept in the database so that limits
-- survive a restart. key is a SHA-256 hash of the username or client network,
-- so no readable name or IP address is stored.
CREATE TABLE rate_event (
    kind TEXT NOT NULL,
    key  TEXT NOT NULL,
    at   TEXT NOT NULL
);

CREATE INDEX rate_event_key ON rate_event (kind, key, at);
