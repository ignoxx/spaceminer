ALTER TABLE accounts ADD COLUMN largest_cargo_haul INTEGER NOT NULL DEFAULT 0 CHECK(largest_cargo_haul >= 0);
ALTER TABLE account_ships ADD COLUMN largest_cargo_haul INTEGER NOT NULL DEFAULT 0 CHECK(largest_cargo_haul >= 0);
