CREATE TABLE chat_mutes (
    account_id TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    muted_by TEXT NOT NULL,
    expires_at_millis INTEGER NOT NULL
);
