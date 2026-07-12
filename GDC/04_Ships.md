# Game Design Document

## Chapter 4 -- Ships

**Project:** Untitled Space Mining MMO\
**Document Version:** 0.1 (Living Document)

------------------------------------------------------------------------

# Purpose

Ships are the player's primary form of progression.

They are intentionally designed to be **collectibles with
personalities**, not disposable equipment that is constantly replaced.

A ship should tell a story about its owner.

When another player sees a ship, they should immediately recognize its
role, strengths and prestige.

------------------------------------------------------------------------

# Ship Philosophy

Most progression games eventually converge toward a single "best" item.

This game intentionally avoids that.

The objective is not to create one optimal ship.

The objective is to create many ships that different players genuinely
enjoy flying.

Players should say:

> "The Spider is my favourite."

rather than

> "Ship #28 has the best statistics."

------------------------------------------------------------------------

# Design Goals

Ships should:

-   Feel unique.
-   Encourage different expedition strategies.
-   Reward collection.
-   Create player identity.
-   Support long-term progression.
-   Remain relevant throughout the game's lifetime.

------------------------------------------------------------------------

# The Hangar

Every purchased ship is permanently added to the player's hangar.

Purchasing a new ship never replaces an older one.

For the MVP:

-   Only one copy of each ship may be owned.
-   Ships are selected before each expedition.
-   The hangar becomes a permanent collection.

The hangar is itself a progression system.

------------------------------------------------------------------------

# Ship Progression

Ships are unlocked through two requirements:

1.  Achievement requirements.
2.  Credit cost.

Achievements prove experience.

Credits represent investment.

Unlocking a ship should feel earned rather than purchased.

------------------------------------------------------------------------

# Horizontal Progression

Ships are intentionally designed around tradeoffs.

There should never be a perfect ship.

Instead, every ship excels in certain situations while sacrificing
performance elsewhere.

Examples:

-   Fast exploration.
-   Long expeditions.
-   Large cargo hauling.
-   Efficient mining.
-   Comfortable mining.
-   High-risk deep-space travel.

This keeps earlier ships relevant.

------------------------------------------------------------------------

# Ship Personality

Every ship should have a recognizable identity.

A player's favourite ship should be chosen because it feels good to use,
not because it has the highest numbers.

Examples of personalities include:

-   The Bee -- rapid mining.
-   The Turtle -- survivability.
-   The Whale -- cargo specialist.
-   The Spider -- long mining range.
-   The Falcon -- exploration.

These names are placeholders describing design philosophy rather than
final content.

------------------------------------------------------------------------

# Ship Statistics

Every ship is defined by a small number of meaningful statistics.

## Speed

Determines travel speed.

Supports exploration and repositioning.

------------------------------------------------------------------------

## Cargo Capacity

Measured in Cargo Units (CU).

Determines how much can be transported during an expedition.

------------------------------------------------------------------------

## Battery Capacity

Determines how much energy the ship can store.

Larger batteries support longer periods of continuous activity.

------------------------------------------------------------------------

## Energy Regeneration

Determines how quickly the battery recovers.

Improves expedition efficiency and downtime recovery.

------------------------------------------------------------------------

## Mining Speed

Determines extraction speed.

Higher mining speed increases expedition productivity.

------------------------------------------------------------------------

## Mining Range

Determines maximum laser distance.

Primarily a comfort statistic that reduces repositioning.

------------------------------------------------------------------------

## Drill Strength

Determines mining efficiency against resistant asteroids.

Supports specialized mining ships.

------------------------------------------------------------------------

## Radiation Resistance

Determines how far the ship can safely travel before taking radiation
damage.

This statistic largely defines expedition depth.

------------------------------------------------------------------------

# Ship Identity

Statistics alone should never define a ship.

Every ship should also communicate personality through:

-   Shape.
-   Silhouette.
-   Engine effects.
-   Mining laser appearance.
-   Animation.
-   Sound.
-   Description.

Players should recognize ships instantly.

------------------------------------------------------------------------

# Insurance

Death is intended to matter.

However, players may choose to reduce risk through insurance.

Insurance introduces another strategic decision before an expedition.

Insurance is attached to an individual owned ship. It preserves that
same ship when it is destroyed, including its colour and personal ship
statistics. It does not preserve cargo and never pays credits.

An eligible ship can be insured at any time through its entry in the
station dockyard. Insurance has no waiting period or time limit. Its
credit price is an authored percentage of that ship's purchase price.

When insurance protects a destroyed ship:

-   Its cargo is lost.
-   The same ship is recovered to the station dockyard.
-   The recovered ship has low hull and low energy. The exact recovery
    values are authored balance values.
-   Ordinary insurance is consumed and must be purchased again before
    it can protect the ship from another loss.

Ship insurance categories include:

-   **Unlimited insurance:** the ship is automatically insured again at
    no credit cost after every recovery and cannot be permanently lost.
-   **One-time insurance included:** the ship is insured when purchased.
    Its first destruction recovers it, then removes its insured status;
    if the ship is eligible for ordinary insurance, the player may
    purchase insurance again at the station dockyard. Most ships include
    this first protection when purchased.
-   **Never insurable:** the ship cannot be insured and is permanently
    lost whenever it is destroyed.

The station dockyard shows whether each owned ship is currently insured.

------------------------------------------------------------------------

# Ship Loss

When an uninsured ship is destroyed:

-   The ship is permanently lost.
-   Cargo is lost.
-   Account progression remains.

After destruction, a death animation plays and a death window shows ship
statistics and whether the ship was recoverable. For an uninsured ship,
the respawn action opens ship selection so the player can choose one of
their ships docked at the station. If no docked ship is available, the
player can respawn with the free starter ship. A player can therefore
never become unable to continue playing because all of their ships were
lost.

For an insured ship, the death window states that insurance recovered the
ship. The recovered ship is then available for selection from the station
dockyard with the recovery state described above.

Collections, achievements, exploration and statistics remain permanent.

Failure should hurt without erasing the player's overall journey.

------------------------------------------------------------------------

# Choosing A Ship

Selecting a ship is one of the most important strategic decisions before
every expedition.

Players should naturally consider:

-   Destination.
-   Radiation.
-   Cargo needs.
-   Mining style.
-   Risk tolerance.
-   Insurance status.

The correct ship depends on the player's objective.

------------------------------------------------------------------------

# Ship Collection

Collecting ships is a major long-term goal.

Reasons to collect ships include:

-   Different playstyles.
-   Prestige.
-   Completion.
-   Personal attachment.
-   Future content.

The collection itself should become a source of pride.

------------------------------------------------------------------------

# Ship Statistics

Each ship records its own history.

Examples:

-   Distance travelled.
-   Expeditions completed.
-   Resources mined.
-   Credits earned.
-   Discoveries found.
-   Deaths.
-   Longest expedition.

These statistics help players become emotionally attached to individual
ships.

------------------------------------------------------------------------

# Ship Design Rules

Every new ship added to the game should satisfy all of the following:

-   Have a clear gameplay purpose.
-   Have meaningful strengths.
-   Have meaningful weaknesses.
-   Encourage a unique playstyle.
-   Never completely obsolete another ship.
-   Be recognizable from its silhouette.
-   Feel rewarding to collect.

Failure to satisfy these rules is grounds for redesign.

------------------------------------------------------------------------

# Design Risks

Potential risks:

-   Power creep.
-   One dominant ship.
-   Stat inflation.
-   Collection becoming meaningless.

Mitigation:

-   Horizontal progression.
-   Strong tradeoffs.
-   Distinct personalities.
-   Achievement-based unlocks.
-   Continuous introduction of specialized roles.

------------------------------------------------------------------------

# Future Expansion Hooks

The ship system supports future additions without redesign.

Examples:

-   Cosmetic customization.
-   Paint jobs.
-   Engine trails.
-   Decorative trophies.
-   Ship variants.
-   Ship lore.
-   Additional statistics.
-   New archetypes.
-   Prestige ships.
-   Limited event ships.

Future additions should reinforce identity rather than increase raw
power.
