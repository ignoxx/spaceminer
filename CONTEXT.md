# Spaceminer Domain Context

This context defines the shared language for the persistent space-mining world described by the accepted GDC. It is intentionally implementation-independent so game design, server code, client code, and later artist-led polish refer to the same concepts.

## World and exploration

**Universe**:
The single persistent shared world inhabited by all players in the MVP.
_Avoid_: Server, shard, instance

**Game unit**:
The logical unit of distance used to describe locations, movement, range, and size in the universe.
_Avoid_: Pixel (when referring to gameplay geometry)

**Station**:
The central safe social hub where players prepare expeditions, sell cargo, select ships, and meet other players.
_Avoid_: Base, home, lobby

**Expedition**:
A player’s journey from the station into space and back, including travel, mining, risk, and return.
_Avoid_: Run, mission, session

**Safe zone**:
The region around the station where radiation is absent or harmless and players can safely prepare or leave the game.
_Avoid_: Beginner area, spawn zone

**Biome**:
A named region of space with a distinct visual identity, asteroid distribution, radiation level, resource rarity, and exploration significance.
_Avoid_: Level, zone, map

**Asteroid field**:
A region within a biome containing a distribution of asteroid families and resource nodes.
_Avoid_: Dungeon, instance

**Asteroid**:
A shared resource node with a family, size, remaining material, resistance, and loot rules.
_Avoid_: Ore node, rock, target

**Asteroid family**:
A recognizable visual category that suggests the kinds of resources an asteroid may contain without revealing exact rewards.
_Avoid_: Asteroid type (when referring to visual/resource identity), ore class

**Asteroid size**:
The quantity category that determines an asteroid's available material and mining duration, but not its rarity.
_Avoid_: Rarity, tier

**Asteroid HP**:
The amount of material remaining in an asteroid; mining reduces it until the asteroid is depleted.
_Avoid_: Health (when implying a living or combat entity), durability

**Asteroid resistance**:
The property that reduces mining efficiency when a ship's drill strength is insufficient.
_Avoid_: Armor, hardness

**Hidden loot table**:
The undisclosed distribution of resources produced while an asteroid is mined.
_Avoid_: Drop list, visible odds

**Static asteroid**:
An asteroid whose position remains fixed during an expedition.
_Avoid_: Stationary asteroid (when distinguishing it from a temporarily stopped object)

**Orbital asteroid**:
An asteroid that moves along an elliptical path within an asteroid belt; its changing position affects mining range.
_Avoid_: Drifting asteroid, moving background object

**Asteroid belt**:
A named or spatial grouping of asteroids that may contain orbital asteroids and creates a moving mining environment.
_Avoid_: Particle field, visual belt

**Radiation**:
The environmental danger that generally increases with distance from the station and makes deeper expeditions riskier.
_Avoid_: Damage zone, level scaling

**Exploration**:
The permanent player progress created by travelling into unknown space and revealing new areas or biomes.
_Avoid_: Discovery (when referring to map knowledge)

**Personal map**:
An account's permanent record of explored space, discovered biomes, saved destinations, and personal markers.
_Avoid_: Global map, shared map

**Fog of war**:
The unrevealed portion of a personal map that is permanently removed through exploration.
_Avoid_: Darkness, undiscovered content lock

**Autopilot**:
Straight-line travel toward a previously discovered destination until arrival or player interruption.
_Avoid_: Fast travel, teleport, pathfinding

**Safe logout**:
A voluntary logout while the ship is stationary, not actively mining, and not taking radiation damage.
_Avoid_: Disconnect, emergency escape

## Player, ships, and progression

**Account**:
The persistent identity that owns a player’s credits, collections, ships, achievements, statistics, and exploration progress.
_Avoid_: Character, profile

**Display name**:
The account's current public Steam persona name; it may change and is not a stable identity.
_Avoid_: Username, account ID, SteamID

**Player**:
The person controlling a ship in the shared universe; use **account** when referring to persistent ownership or progression.
_Avoid_: User (when discussing in-world activity)

**Ship**:
The player’s selectable vehicle and primary progression identity, with a role and statistics that shape expedition playstyle.
_Avoid_: Class, loadout, character

**Ship personality**:
The recognizable combination of role, trade-offs, appearance, effects, sound, and feel that makes a ship distinct.
_Avoid_: Tier, power level

**Hangar**:
The permanent collection of ships owned by an account.
_Avoid_: Inventory, roster

**Horizontal progression**:
Progression through ships with different strengths, weaknesses, and playstyles rather than a sequence of strictly stronger replacements.
_Avoid_: Upgrade ladder, gear tier

**Insurance**:
Protection associated with a ship that reduces or prevents permanent ship loss when that ship is destroyed.
_Avoid_: Account protection, warranty

**Ship loss**:
The permanent removal of an uninsured destroyed ship from the hangar, including loss of its cargo while preserving account progression; an account left without a usable ship receives the starter ship.
_Avoid_: Respawn, temporary destruction

**Starter ship**:
The free fallback ship an account receives when it has no other usable ship, ensuring ship loss cannot prevent continued play.
_Avoid_: Loaner ship, rescue ship

**Cargo**:
The temporary contents carried by a ship during an expedition.
_Avoid_: Inventory (unless referring to a future broader system)

**Cargo unit (CU)**:
The unit used to measure cargo usage and ship cargo capacity; every MVP resource occupies one CU.
_Avoid_: Slot, stack

**Resource**:
An item extracted from an asteroid that occupies cargo space and can be sold or recorded as a collection item.
_Avoid_: Material, ore

**Loot**:
Resources generated continuously from an asteroid's hidden loot table while mining.
_Avoid_: Completion reward, drop

**Discovery**:
A resource or other collectible that an account has encountered for the first time; discoveries contribute to permanent collection progress.
_Avoid_: Exploration (when referring to a collected item), loot

**Collection**:
The permanent catalogue of distinct ships and discoveries acquired or encountered by an account.
_Avoid_: Inventory, cargo

**Credits**:
The primary spendable currency earned by selling cargo and used primarily to acquire ships.
_Avoid_: Gold, money, cash

**Lifetime score**:
The permanent record of credits earned over an account’s lifetime; spending credits does not reduce it.
_Avoid_: Balance, wealth, net worth

**Achievement**:
A permanent milestone that recognizes meaningful exploration, collection, risk, or progression accomplishments.
_Avoid_: Quest, challenge

**Ship unlock**:
Eligibility to purchase a ship after satisfying its achievement requirements; ownership still requires paying its credit cost.
_Avoid_: Ship purchase, free reward

**Profile**:
The public presentation of an account’s identity, ship, title, achievements, collections, and expedition history.
_Avoid_: Account page, character sheet

## Ship and mining statistics

**Ship speed**:
The rate at which a ship travels and repositions in the universe.
_Avoid_: Movement speed (when the ship context is already clear), velocity

**Cargo capacity**:
The maximum number of cargo units a ship can carry during an expedition.
_Avoid_: Inventory size, slots

**Battery capacity**:
The maximum energy a ship can store for continuous activity.
_Avoid_: Mana, fuel tank

**Energy**:
The replenishing ship resource consumed by mining and other active systems.
_Avoid_: Mana, fuel

**Energy regeneration**:
The rate at which a ship recovers energy over time.
_Avoid_: Recharge cooldown

**Mining speed**:
The rate at which a mining laser removes asteroid HP and generates loot.
_Avoid_: Damage, DPS

**Mining range**:
The maximum distance at which a mining laser can remain connected to its target.
_Avoid_: Attack range, reach

**Drill strength**:
The ship statistic that determines mining efficiency against asteroid resistance.
_Avoid_: Damage, armor penetration

**Radiation resistance**:
The ship statistic that determines how deeply it can travel before environmental radiation becomes dangerous.
_Avoid_: Radiation immunity, level requirement

## Activities and state

**Travel**:
Moving a ship through space toward a destination or point of interest.
_Avoid_: Movement (when discussing the player’s intent rather than the activity)

**Target**:
The asteroid or other world object currently selected by a player for an interaction.
_Avoid_: Focus, lock-on

**Mining**:
The activity of extracting resources from a targeted asteroid while the ship satisfies the required range, energy, cargo, and equipment conditions.
_Avoid_: Drilling, harvesting

**Mining laser**:
The continuous visual and gameplay representation of an active mining interaction between a ship and an asteroid.
_Avoid_: Beam (when referring to the activity rather than the visual effect)

**Depleted asteroid**:
An asteroid with no remaining material available for mining.
_Avoid_: Destroyed asteroid, dead node

**Docked**:
The state in which a ship is safely at the station and can perform station activities such as selling cargo or selecting a ship.
_Avoid_: Home, parked

**Selling**:
Converting returned cargo into credits while increasing lifetime score and relevant permanent progression.
_Avoid_: Trading, market sale

## Social interaction

**Third place**:
The project’s social ambition for the universe to become a comfortable place players return to for familiar people, conversation, and shared history.
_Avoid_: Lobby, matchmaking hub

**Reputation**:
Social recognition earned through familiar identity, visible accomplishments, ships, titles, presence, and conversation rather than a numerical currency.
_Avoid_: Reputation points, rank

**Title**:
A visible account distinction earned through achievement and shown as part of player identity.
_Avoid_: Username, role

**Leaderboard**:
A public ranking that recognizes long-term accomplishment across wealth, exploration, collection, and expedition records.
_Avoid_: Competitive ladder, PvP ranking

**Presence**:
The sense of an inhabited universe created by seeing recognizable players and their ships during ordinary play.
_Avoid_: Online status (when referring to the social experience)

**Global chat**:
The MVP’s single shared text channel, visible by default and available to all connected players regardless of location.
_Avoid_: Local chat, system feed

**Chat message**:
A player-authored text entry published through global chat.
_Avoid_: Notification, system message

**Recent chat history**:
The latest global chat messages available when a player joins the channel.
_Avoid_: Local chat cache, conversation archive
