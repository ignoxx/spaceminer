# Game Design Document

## Chapter 7 -- UI & Player Experience

**Project:** Untitled Space Mining MMO\
**Document Version:** 0.1 (Living Document)

------------------------------------------------------------------------

# Purpose

The user interface should disappear into the background.

Players should spend their attention watching space, other players and
asteroid fields rather than managing windows.

The interface should communicate information clearly while preserving
the calm atmosphere of the game.

------------------------------------------------------------------------

# UX Philosophy

The interface follows four principles:

-   Readability over realism.
-   One-click interactions whenever possible.
-   Important information always visible.
-   Advanced information available without clutter.

The UI should feel calm, lightweight and responsive.

------------------------------------------------------------------------

# Player Journey

A typical session follows this flow:

``` text
Login
 ↓
Station
 ↓
Check Chat
 ↓
Select Ship
 ↓
Choose Destination
 ↓
Travel
 ↓
Mine
 ↓
Return
 ↓
Sell
 ↓
Review Progress
 ↓
Repeat
```

Every interface should support this loop with as few interruptions as
possible.

------------------------------------------------------------------------

# Heads-Up Display

The HUD should display only information required during an expedition.

Core HUD elements:

-   Hull (HP)
-   Energy
-   Radiation Exposure
-   Cargo Usage
-   Credits
-   Current Target
-   Current Biome
-   Chat

Optional panels should remain collapsible.

------------------------------------------------------------------------

# Minimap & World Map

## Minimap

Displays:

-   Nearby asteroids
-   Nearby players
-   Station direction
-   Destination marker

## World Map

The world map is permanently revealed through exploration.

Features include:

-   Fog of war
-   Discovered biomes
-   Saved destinations
-   Personal markers
-   Shared coordinates (manual)

The map is a record of the player's journey.

------------------------------------------------------------------------

# Ship Selection

Ships are selected before leaving the station.

The hangar should present each ship with:

-   Large render
-   Description
-   Role
-   Statistics
-   Insurance status
-   Personal statistics

Choosing a ship should feel meaningful rather than administrative.

------------------------------------------------------------------------

# Mining Interface

Mining should require very little interface.

Workflow:

1.  Click asteroid.
2.  Move into range.
3.  Press Mine.
4.  Observe progress.

Displayed while mining:

-   Asteroid HP
-   Cargo gained
-   Energy usage
-   Mining status

The player should spend most of their attention on the world itself.

------------------------------------------------------------------------

# Cargo

Cargo display should communicate:

-   Current capacity
-   Percentage full
-   Recently collected discoveries

Rare discoveries should receive visual emphasis.

------------------------------------------------------------------------

# Selling

Selling should be immediate and satisfying.

After docking:

-   Cargo summary
-   Credits earned
-   Lifetime score gained
-   New discoveries
-   Achievement progress

The summary screen reinforces the feeling of completing an expedition.

------------------------------------------------------------------------

# Notifications

Notifications should celebrate progress without becoming distracting.

Examples:

-   New discovery
-   Achievement unlocked
-   New title
-   Ship unlocked
-   Collection milestone

Rare events should feel special.

------------------------------------------------------------------------

# Player Profiles

Profiles should be accessible with a single click.

They should emphasize identity over statistics.

Information includes:

-   Current ship
-   Title
-   Lifetime score
-   Collection progress
-   Exploration records
-   Latest achievements

Profiles should encourage admiration and conversation.

------------------------------------------------------------------------

# Leaderboards

Leaderboards should be easy to browse.

Categories include:

-   Lifetime score
-   Discoveries
-   Ships collected
-   Furthest expedition
-   Largest haul

Players should also be able to compare themselves with nearby ranks.

------------------------------------------------------------------------

# Chat

Chat should always remain visible by default.

The interface should encourage casual conversation without dominating
the screen.

Future channels may include:

-   Local
-   Global
-   Help
-   Trade (future)
-   Guild (future)

------------------------------------------------------------------------

# Audio Feedback

The interface should use subtle sounds for:

-   Mining
-   Discoveries
-   Cargo full
-   Achievements
-   Selling
-   Ship selection

Audio reinforces progression without requiring visual attention.

------------------------------------------------------------------------

# Accessibility

The MVP should support:

-   UI scaling
-   Adjustable text size
-   Colorblind-friendly indicators
-   Rebindable controls
-   Reduced visual effects

Accessibility should be considered from the beginning rather than added
later.

------------------------------------------------------------------------

# Design Rules

-   The world is more important than the UI.
-   One click should accomplish most common actions.
-   Players should never search for important information.
-   Expedition summaries should celebrate progress.
-   The station should feel comfortable to spend time in.

------------------------------------------------------------------------

# Design Risks

Potential risks:

-   HUD clutter.
-   Too many menus.
-   Progress hidden behind windows.
-   Social interaction interrupted by interface friction.

Mitigation:

-   Minimal HUD.
-   Context-sensitive panels.
-   Large readable icons.
-   Simple navigation.

------------------------------------------------------------------------

# Future Expansion Hooks

Future interface additions may include:

-   Ship comparison.
-   Advanced statistics.
-   Collection encyclopedia.
-   Expedition history.
-   Screenshot gallery.
-   Personal journal.
-   Achievement timeline.
-   Station customization.

All future interface features should preserve clarity and reinforce the
feeling of inhabiting a calm persistent world.
