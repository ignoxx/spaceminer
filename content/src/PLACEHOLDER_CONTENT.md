# Authored MVP content tranche

This directory records the authored MVP content snapshot. The IDs and rules
are versioned with the public/server split and are safe to tune through the
content review process without changing the accepted gameplay model.

The roster exercises the accepted MVP loop without adding gameplay rules:

- Prospector (`starter`) is the balanced fallback and is vulnerable outside
  the safe belt.
- Kestrel Scout (`prototype_scout`) prioritizes travel speed.
- Foundry Hauler (`prototype_hauler`) prioritizes cargo and hull.
- Ember Bore (`prototype_deep_miner`) prioritizes drill strength, mining speed,
  and radiation resistance. The legacy IDs remain stable for persistence.
- Ship unlocks use existing achievement conditions and still require credits.
- Twenty resources provide common income, biome identity, discoveries, and
  progressively rarer deep-space results.
- Ten ships reuse four source silhouettes while differentiating role, stats,
  unlock path, palette variants, and insurance risk.
- Fifteen asteroid families reuse the mineable artwork pool while varying
  material identity, biome placement, palette, and hidden loot.
- Twenty achievements provide multi-session exploration, collection, haul,
  fleet, earnings, and recovery milestones.
- Asteroid templates vary HP, resistance, and motion so ship tradeoffs are
  observable.

Authored invariants:

- No ship is best at every statistic.
- The starter remains free, permanently available as the fallback, and fully
  capable of mining every asteroid, though resistant asteroids are slower.
- Every non-starter ship requires both an achievement and credits.
- The safe belt remains harmless; outward biomes expose the starter to risk.
- Every resource occupies one cargo unit and is only sold for fixed credits.
- Hidden loot probabilities remain under `content/src/server/`.
- Missing art continues to use explicit development placeholders.

Simulation-backed tuning:

- Harmful biomes deal 2.5 hull damage per second before resistance. At the
  original 5 damage per second, multiple otherwise-valid strategies either
  returned with no cargo or died too consistently to exercise the loop.
- Mining speeds are deliberately paced so mining remains observable beside
  travel time. The original values resolved most mining interactions in one to
  nine seconds.
- Re-run `cmd/sim` after changing them and review outcomes across the complete
  ship roster and policy matrix.

Human playtest corrections (2026-07-22):

- The simulator's former safe-belt route forced a 3,500 GU opening leg. Real
  players selected nearby deposits and completed early runs in 17–58 seconds,
  unlocking the fleet in minutes. Safe-belt simulation now starts with the
  nearest visible deposit instead.
- The safe belt now yields only common ferrite. Specialist discoveries require
  leaving it, so collection and the final ship cannot be completed by circling
  the station.
- Deposits remain depleted for 20–45 minutes and fields contain fewer deposits,
  making local depletion a reason to explore instead of a short reset timer.
- Ship holds and prices create distinct routes: the scout buys reach, haulers
  reduce station interruption, and deep miners convert resistant outer-ring
  deposits quickly. The first specialist is targeted for expedition three;
  later unlocks and purchases remain multi-session goals.
