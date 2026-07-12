CREATE TABLE accounts (
    account_id TEXT PRIMARY KEY,
    credits INTEGER NOT NULL DEFAULT 0 CHECK (credits >= 0),
    lifetime_score INTEGER NOT NULL DEFAULT 0 CHECK (lifetime_score >= 0)
);

CREATE TABLE sale_operations (
    operation_id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL,
    credits_earned INTEGER NOT NULL CHECK (credits_earned >= 0),
    credits_result INTEGER NOT NULL CHECK (credits_result >= 0),
    lifetime_score_result INTEGER NOT NULL CHECK (lifetime_score_result >= 0),
    FOREIGN KEY (account_id) REFERENCES accounts(account_id)
);
