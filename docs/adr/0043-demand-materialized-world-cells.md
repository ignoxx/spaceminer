# Demand-materialized deterministic world cells

Only grid cells intersecting a player's server-owned interest envelope plus prefetch margin are materialized as entities in the server Ark ECS. An unneeded cell remains active for a configurable 30-second cooldown and is then unloaded, preventing the effectively infinite world from consuming unbounded memory.

Loading a cell regenerates its baseline from the world seed and cell coordinates, then applies current in-memory recovery overrides. Orbital asteroids derive their current positions from authoritative server time when materialized, so unloaded cells require no background simulation.

The world seed and grid-cell geometry are startup-only configuration because changing either would replace generated identities or repartition the live universe. Balance, loot, ship statistics, and ordinary content remain eligible for validated hot reload.
