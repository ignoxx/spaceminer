ALTER TABLE accounts ADD COLUMN selected_ship_id TEXT NOT NULL DEFAULT 'starter';
ALTER TABLE accounts ADD COLUMN expeditions INTEGER NOT NULL DEFAULT 0 CHECK(expeditions >= 0);
ALTER TABLE accounts ADD COLUMN expedition_duration_ms INTEGER NOT NULL DEFAULT 0 CHECK(expedition_duration_ms >= 0);
ALTER TABLE accounts ADD COLUMN expedition_distance REAL NOT NULL DEFAULT 0 CHECK(expedition_distance >= 0);
ALTER TABLE accounts ADD COLUMN furthest_point REAL NOT NULL DEFAULT 0 CHECK(furthest_point >= 0);
ALTER TABLE accounts ADD COLUMN cargo_units INTEGER NOT NULL DEFAULT 0 CHECK(cargo_units >= 0);
ALTER TABLE accounts ADD COLUMN expedition_credits INTEGER NOT NULL DEFAULT 0 CHECK(expedition_credits >= 0);
CREATE TABLE account_ships(account_id TEXT NOT NULL, ship_id TEXT NOT NULL, usable INTEGER NOT NULL DEFAULT 1, distance REAL NOT NULL DEFAULT 0, duration_ms INTEGER NOT NULL DEFAULT 0, expeditions INTEGER NOT NULL DEFAULT 0, cargo_units INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(account_id,ship_id), FOREIGN KEY(account_id) REFERENCES accounts(account_id));
CREATE TABLE account_discoveries(account_id TEXT NOT NULL, resource_id TEXT NOT NULL, PRIMARY KEY(account_id,resource_id), FOREIGN KEY(account_id) REFERENCES accounts(account_id));
