# Exploration tiles independent from network cells

Permanent fog-of-war progress uses its own configurable exploration-tile grid rather than reusing interest-management cells. Each first reveal is stored idempotently in SQLite by account and tile coordinates, allowing networking cell size to be tuned without changing personal-map progress or reveal granularity.

The MVP begins with straightforward unique tile rows and may adopt chunked bitsets only if measured map size justifies that added complexity.
