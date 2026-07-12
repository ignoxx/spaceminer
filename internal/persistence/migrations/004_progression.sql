ALTER TABLE accounts ADD COLUMN selected_title TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN deaths INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
CREATE TABLE account_achievements (account_id TEXT NOT NULL, achievement_id TEXT NOT NULL, PRIMARY KEY(account_id,achievement_id), FOREIGN KEY(account_id) REFERENCES accounts(account_id));
CREATE TABLE account_titles (account_id TEXT NOT NULL, title TEXT NOT NULL, PRIMARY KEY(account_id,title), FOREIGN KEY(account_id) REFERENCES accounts(account_id));
CREATE TABLE purchase_operations (operation_id TEXT PRIMARY KEY, account_id TEXT NOT NULL, ship_id TEXT NOT NULL, cost INTEGER NOT NULL, credits_result INTEGER NOT NULL, FOREIGN KEY(account_id) REFERENCES accounts(account_id));
