CREATE TABLE exploration_tiles (
    account_id TEXT NOT NULL,
    tile_x INTEGER NOT NULL,
    tile_y INTEGER NOT NULL,
    PRIMARY KEY (account_id, tile_x, tile_y),
    FOREIGN KEY (account_id) REFERENCES accounts(account_id)
);
CREATE TABLE discovered_biomes (
    account_id TEXT NOT NULL,
    biome_id TEXT NOT NULL,
    PRIMARY KEY (account_id, biome_id),
    FOREIGN KEY (account_id) REFERENCES accounts(account_id)
);
CREATE TABLE saved_coordinates (
    account_id TEXT NOT NULL,
    kind INTEGER NOT NULL CHECK (kind IN (1, 2)),
    coordinate_id TEXT NOT NULL,
    label TEXT NOT NULL,
    x REAL NOT NULL,
    y REAL NOT NULL,
    PRIMARY KEY (account_id, kind, coordinate_id),
    FOREIGN KEY (account_id) REFERENCES accounts(account_id)
);
