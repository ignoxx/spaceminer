# Game Design Document

## Chapter 3 -- Mining System

**Project:** Untitled Space Mining MMO\
**Document Version:** 0.1 (Living Document)

------------------------------------------------------------------------

# Purpose

Mining is the primary interaction players perform throughout the game.

It is intentionally **simple to execute** but **rich in strategic
decisions**.

The challenge of the game should never come from aiming a laser or
completing a reflex-based minigame. Instead, mining exists to support
the game's core decisions:

-   Which biome should I visit?
-   Which asteroid is worth stopping for?
-   Should I continue mining or head home?
-   Is this expedition worth risking my ship?

Mining is therefore a **reward delivery system** rather than a
mechanical puzzle.

------------------------------------------------------------------------

# Design Goals

The mining system should:

-   Be immediately understandable.
-   Feel relaxing during normal play.
-   Deliver frequent rewards.
-   Create moments of surprise.
-   Reward long-term progression.
-   Support a wide variety of ship identities.

------------------------------------------------------------------------

# Mining Loop

``` text
Find Asteroid
      ↓
Approach Within Range
      ↓
Target Asteroid
      ↓
Activate Mining Laser
      ↓
Asteroid Loses HP
      ↓
Loot Generated
      ↓
Cargo Fills
      ↓
Continue?
      ↓
Destroy Asteroid
or
Move To Another
```

------------------------------------------------------------------------

# Mining Workflow

1.  Fly within mining range.
2.  Select an asteroid.
3.  Activate the mining laser.
4.  The laser remains active while conditions are met.
5.  Loot is generated continuously as the asteroid is mined.
6.  Mining ends when:
    -   the asteroid is depleted,
    -   the player cancels,
    -   cargo is full,
    -   the player leaves range,
    -   insufficient energy prevents mining.

------------------------------------------------------------------------

# Mining Laser

The mining laser is a continuous beam.

It provides constant visual feedback and reinforces the feeling that
resources are being extracted over time.

The laser has three important gameplay statistics:

-   Mining Speed
-   Mining Range
-   Drill Strength

These three statistics define most mining-oriented ship personalities.

------------------------------------------------------------------------

# Mining Speed

Mining speed determines how quickly an asteroid loses HP.

Higher mining speed means:

-   Faster loot generation.
-   Faster asteroid destruction.
-   Higher expedition productivity.

Mining speed should always feel rewarding.

------------------------------------------------------------------------

# Mining Range

Mining range determines the maximum distance at which the laser can
remain connected.

Its purpose is primarily quality of life.

Longer range means:

-   Less repositioning.
-   Easier mining in sparse asteroid fields.
-   Better tolerance for asteroid movement.

Mining range is intentionally a comfort upgrade rather than a raw damage
increase.

------------------------------------------------------------------------

# Drill Strength

Asteroids possess different resistance values.

Drill Strength determines how efficiently the laser can mine resistant
asteroid types.

Players should almost always be able to mine any asteroid, but weak
drills become increasingly inefficient against dense materials.

This creates natural progression without hard-locking content.

------------------------------------------------------------------------

# Energy Consumption

Mining consumes energy continuously.

Energy regenerates slowly over time.

At zero energy:

-   Mining stops.
-   Boosting becomes unavailable.
-   Shields become inactive.
-   The ship drifts slowly until energy regenerates.

Energy is intended to limit productivity rather than instantly punish
the player.

------------------------------------------------------------------------

# Asteroids

Asteroids are the core resource nodes of the game.

Every asteroid possesses:

-   Asteroid Family
-   Size
-   HP
-   Resistance
-   Loot Table

These properties combine to produce a wide variety of mining
experiences.

------------------------------------------------------------------------

# Asteroid Families

Each asteroid belongs to a visual family.

Families communicate general expectations without revealing exact
rewards.

Players gradually learn through experience which asteroid families are
typically more valuable.

Knowledge becomes part of progression.

------------------------------------------------------------------------

# Asteroid Size

Size affects only the quantity of material available.

Larger asteroids:

-   Contain more HP.
-   Produce more loot.
-   Require more time to mine.

Size does **not** indicate rarity.

A tiny asteroid may contain extraordinary discoveries.

------------------------------------------------------------------------

# Asteroid HP

HP represents the amount of material remaining.

While mining:

-   HP decreases continuously.
-   Loot is generated continuously.
-   When HP reaches zero the asteroid disintegrates.

This allows players to interrupt mining at any point without losing
previously extracted resources.

------------------------------------------------------------------------

# Asteroid Resistance

Resistance represents mining difficulty.

Higher resistance slows effective mining.

Resistance creates additional value for stronger drills and specialized
mining ships.

------------------------------------------------------------------------

# Loot Generation

The loot system is designed around frequent positive reinforcement.

Each unit of HP mined generates loot according to the asteroid's hidden
loot table.

Players therefore receive rewards throughout the mining process rather
than only at completion.

This creates a satisfying cadence of discoveries.

------------------------------------------------------------------------

# Hidden Loot Tables

Players never see exact probabilities.

Instead they learn by:

-   Mining.
-   Experimentation.
-   Talking with other players.
-   Sharing discoveries.

Community knowledge should naturally emerge.

------------------------------------------------------------------------

# Discoveries

Resources are intentionally fictional rather than based on real-world
minerals.

This allows:

-   Unlimited creativity.
-   Memorable names.
-   Unique visual identities.
-   Flexible future expansion.

Resources currently serve two purposes:

-   Selling for credits.
-   Collection and achievement progression.

Future updates may introduce crafting or additional uses without
changing the mining system.

------------------------------------------------------------------------

# Cargo

Ships possess a cargo capacity measured in Cargo Units (CU).

For the MVP:

-   Every mined resource occupies 1 CU.
-   Cargo fills as resources are extracted.
-   Mining automatically stops when cargo reaches capacity.

This keeps inventory management simple while leaving room for future
collectible types with different cargo sizes.

------------------------------------------------------------------------

# Mining Productivity

Players improve expedition efficiency through multiple independent
progression paths:

-   Better mining speed.
-   Longer mining range.
-   Stronger drills.
-   Larger cargo.
-   Better energy management.
-   Better radiation resistance.

This creates horizontal progression rather than a single linear upgrade
path.

------------------------------------------------------------------------

# Ship Personalities

Mining statistics are intended to reinforce unique ship identities.

Examples:

-   High-speed miner.
-   Long-range miner.
-   Heavy-duty drill ship.
-   Deep-space expedition miner.
-   Large cargo hauler.

The objective is to make players choose ships based on preference rather
than pure efficiency.

------------------------------------------------------------------------

# Randomness

Mining should constantly create moments of excitement.

Common resources provide reliable income.

Rare discoveries provide memorable stories.

Players should frequently think:

> "One more asteroid."

The exact contents of every asteroid remain uncertain until mined.

------------------------------------------------------------------------

# Design Rules

-   Mining should remain mechanically simple.
-   Decisions are more important than execution.
-   Progression should feel meaningful without becoming mandatory.
-   Every mining statistic should create a different style of play.
-   Randomness should create excitement without making progression feel
    arbitrary.

------------------------------------------------------------------------

# Design Risks

Potential risks:

-   Mining becoming repetitive.
-   Too many similar asteroid families.
-   Ship statistics converging into one optimal build.

Mitigation:

-   Diverse ship personalities.
-   Large variety of asteroid families.
-   Hidden loot tables.
-   Strong exploration loop.
-   Constant risk-versus-reward decisions.

------------------------------------------------------------------------

# Future Expansion Hooks

The mining system intentionally leaves room for future additions such
as:

-   Mining drones.
-   Temporary mining consumables.
-   Exotic collectible objects.
-   Blueprint discoveries.
-   Large cargo objects.
-   Environmental mining hazards.
-   Cooperative mining mechanics.
-   New mining technologies.

All future additions should preserve the philosophy that mining supports
exploration, collection and social interaction rather than becoming a
standalone skill challenge.
