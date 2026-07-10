# Game Design Document

## Chapter 2 -- World & Exploration

**Project:** Untitled Space Mining MMO\
**Document Version:** 0.1 (Living Document)

------------------------------------------------------------------------

# Purpose

The world exists to encourage exploration while naturally bringing
players together.

It is not intended to be an infinite empty sandbox. The world should
continuously ask players whether travelling farther is worth the
additional danger. Exploration is permanent progression and a major
source of long-term motivation.

------------------------------------------------------------------------

# World Structure

The game takes place in a single persistent online universe.

There are:

-   No separate servers for gameplay.
-   No instanced mining zones.
-   No level loading between regions.

Every player inhabits the same continuous world.

The central station acts as the origin of civilization and the primary
social hub.

------------------------------------------------------------------------

# Spatial Philosophy

The world is effectively infinite, but progression is directional.

Rather than expanding equally in every direction, danger and rewards
generally increase as players travel away from the station.

This keeps the player population concentrated while preserving the
feeling of an enormous universe.

------------------------------------------------------------------------

# Safe Zone

The station is surrounded by a large safe region.

Characteristics:

-   No harmful radiation.
-   Beginner-friendly asteroid fields.
-   Low-value resources.
-   High player density.
-   Instant safe logout.
-   Social atmosphere.

The safe zone should feel alive and welcoming.

------------------------------------------------------------------------

# Radiation Gradient

Radiation is the primary environmental danger.

As distance from safety increases:

-   Radiation increases.
-   Better asteroid fields appear.
-   Valuable discoveries become more common.
-   Expeditions become riskier.

Radiation naturally defines progression without using character levels.

------------------------------------------------------------------------

# Biomes

## Purpose

Biomes create variety and identity.

Players should remember places, not just coordinates.

Example:

> "I'm mining in the Crystal Belt today."

instead of

> "I'm at X=14000."

Every biome has its own visual identity and asteroid distribution.

------------------------------------------------------------------------

# Biome Properties

Each biome defines:

-   Visual style.
-   Background art.
-   Asteroid family probabilities.
-   Radiation intensity.
-   Resource rarity.
-   Exploration milestone.

For the MVP, every biome should feel distinct.

------------------------------------------------------------------------

# Asteroid Fields

Biomes are composed of asteroid fields.

Asteroid fields contain weighted probabilities for asteroid families.

Different fields therefore create different mining opportunities without
requiring handcrafted layouts.

------------------------------------------------------------------------

# Exploration

The player begins with almost no knowledge of the world.

Progress is achieved by travelling into unknown regions.

Exploration permanently expands the player's understanding of the
universe.

------------------------------------------------------------------------

# Fog of War

The map begins mostly hidden.

As players travel:

-   Fog is permanently removed.
-   Previously explored space remains visible.
-   Discovered biomes remain marked.

Exploration progress never resets.

------------------------------------------------------------------------

# Sharing Knowledge

Each player owns a personal map.

Knowledge is intentionally social.

Players may share:

-   Coordinates.
-   Interesting biomes.
-   Rare discoveries.
-   Good mining locations.

The game does not automatically reveal discoveries to everyone.

Community knowledge should emerge through conversation.

------------------------------------------------------------------------

# Travel

Travel intentionally serves several purposes.

It provides time for players to:

-   Relax.
-   Chat.
-   Observe other players.
-   Notice unusual asteroids.
-   Plan their expedition.

Travel is not wasted time; it is pacing.

------------------------------------------------------------------------

# Autopilot

Players may select previously discovered locations and enable autopilot.

Autopilot flies in a straight line until:

-   The destination is reached.
-   The player interrupts it.
-   The player clicks an asteroid.
-   Manual movement begins.

Autopilot exists to reduce repetitive travel while preserving
opportunities for discovery.

------------------------------------------------------------------------

# Safe Logout

Players may instantly log out whenever their ship is considered safe.

A ship is safe when:

-   It is not taking radiation damage.
-   It is stationary.
-   It is not actively mining.

Logging out should never become a way to escape danger.

After logout, the ship may remain visible as an inactive,
non-interactable object for a limited time to reinforce the feeling of a
persistent inhabited universe.

------------------------------------------------------------------------

# Station

The station is more than a shop.

It is the social center of the game.

Players visit the station to:

-   Sell cargo.
-   Choose ships.
-   Repair and recharge.
-   Browse leaderboards.
-   Inspect profiles.
-   Chat.
-   Plan expeditions.

Players should naturally spend time here even when not actively
progressing.

------------------------------------------------------------------------

# World Design Rules

-   The world should encourage players to encounter each other
    repeatedly.
-   Exploration should always produce permanent account progress.
-   Distance should represent increasing opportunity and increasing
    danger.
-   Geography should support social interaction rather than isolate
    players.
-   Every newly discovered biome should feel meaningful.

------------------------------------------------------------------------

# Future Expansion Hooks

The world structure intentionally supports future additions without
redesign.

Possible future expansions include:

-   New biome families.
-   Seasonal environmental events.
-   Ancient structures.
-   Abandoned mining stations.
-   World-scale discoveries.
-   Exploration achievements.
-   Community events tied to specific regions.

All future content should reinforce exploration, social interaction and
risk-versus-reward rather than replace them.
