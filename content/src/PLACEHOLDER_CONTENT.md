# Provisional playable content tranche

Everything described here is placeholder content for engineering playtests.
Names, copy, values, weights, unlocks, and presentation references require a
designer review before release. Stable IDs may be retained if useful, but they
do not imply approval of the current identity or balance.

The tranche exists to exercise the accepted MVP loop without adding gameplay
rules:

- `starter` is the balanced fallback and is vulnerable outside the safe belt.
- `prototype_scout` prioritizes travel speed.
- `prototype_hauler` prioritizes cargo and hull.
- `prototype_deep_miner` prioritizes drill strength, mining speed, and radiation
  resistance.
- Ship unlocks use existing achievement conditions and still require credits.
- Five resources provide common income, biome identity, discoveries, and one
  low-probability high-value result.
- Asteroid templates vary HP, resistance, and motion so ship tradeoffs are
  observable.

Provisional invariants:

- No ship is best at every statistic.
- The starter remains free, permanently available as the fallback, and fully
  capable of mining every asteroid, though resistant asteroids are slower.
- Every non-starter ship requires both an achievement and credits.
- The safe belt remains harmless; outward biomes expose the starter to risk.
- Every resource occupies one cargo unit and is only sold for fixed credits.
- Hidden loot probabilities remain under `content/src/server/`.
- Missing art continues to use explicit development placeholders.

Initial simulation-backed tuning:

- Harmful biomes deal 2.5 hull damage per second before resistance. At the
  original 5 damage per second, multiple otherwise-valid strategies either
  returned with no cargo or died too consistently to exercise the loop.
- Mining speeds are deliberately paced so mining remains observable beside
  travel time. The original values resolved most mining interactions in one to
  nine seconds.
- These values are engineering playtest defaults, not designer-approved
  balance. Re-run `cmd/sim` after changing them and review outcomes across all
  ships and policies.
