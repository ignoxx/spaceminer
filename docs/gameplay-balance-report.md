# MVP gameplay balance report

Status: tuning implementation and simulator evidence, 2026-08-12.

This report separates measured production behavior, hypotheses, and unresolved
design. Baseline raw results used the unmodified `main` content at commit
`0ed5088`, five deterministic seeds for every ship/biome/policy combination,
and seven 50-expedition careers. The tuned comparison repeats the same 2,800
expeditions and career seeds. Five seeds expose structural failures but do not
estimate rare-event tails; release candidates should still run at least 30.

## Current authoritative behavior

- Mining runs at a 100 ms fixed step. Effective mining speed is
  `mining_speed * min(1, drill_strength / asteroid_resistance)`.
- Every whole HP removed always produces exactly one cargo unit. HP and cargo
  are changed atomically. Current hit rate is therefore 100% and income has no
  dry streaks.
- Energy regeneration pauses during active mining. Reaching zero locks mining
  until energy regenerates to 25% of battery capacity. The owner has confirmed
  that this duty cycle is intended behavior.
- Radiation is a threshold: a biome is harmless when its radiation is less
  than or equal to ship resistance; otherwise it deals the biome's flat 2.5
  hull per second. Excess radiation does not increase damage.
- Boosting and shields appear in the GDC but have no accepted production
  implementation. They are not included in this tuning pass. The former
  Citadel copy referring to a shield was inaccurate and has been corrected.
- Size templates control HP and duration, never loot rarity. Family and biome
  weights select hidden loot tables independently of size.

## Resistance and extraction rate

The exact production formula is
`mining_speed × min(1, drill_strength / asteroid_resistance)`. Every ship can
mine every authored asteroid because every pairing remains above zero; weaker
drills lose rate rather than encountering a lock. Effective HP/second is:

| Ship | R5 / 24 HP | R10 / 40 HP | R16 / 100 HP | R28 / 180 HP |
|---|---:|---:|---:|---:|
| Prospector | 3.50 | 2.80 | 1.75 | 1.00 |
| Kestrel Scout | 3.00 | 2.40 | 1.50 | 0.86 |
| Foundry Hauler | 4.50 | 4.50 | 3.38 | 1.93 |
| Horizon Surveyor | 3.80 | 3.80 | 2.38 | 1.36 |
| Ion Runner | 2.80 | 1.96 | 1.23 | 0.70 |
| Freight Mule | 4.20 | 4.20 | 3.68 | 2.10 |
| Citadel Barge | 3.60 | 3.60 | 3.60 | 2.06 |
| Ember Bore | 7.00 | 7.00 | 7.00 | 7.00 |
| Ember Cutter | 8.50 | 8.50 | 8.50 | 8.50 |
| Void Lance | 9.50 | 9.50 | 9.50 | 9.50 |

Resistance is mechanically substantial: an Ion Runner falls to 25% of its
base rate on R28, Prospector to 29%, and Kestrel to 29%; the three deep drills
remain at full rate. Drill strength is therefore distinct from mining speed:
Foundry beats Citadel on low-resistance rock, while Citadel overtakes it on R16
and R28. The legibility problem is real, but the underlying choice is not too
small. Presentation should communicate effective rate/poor matchup rather than
exposing hidden loot odds.

## Baseline findings

Across 2,800 baseline expeditions, completion was 68.0% and death was 29.4%.
These totals deliberately include every ship attempting every biome and a
reckless policy, so they are diagnostic rather than release targets. The
baseline simulator also let policies fly past a return boundary during an
asteroid approach; the tuned comparison corrects that policy behavior without
changing production movement or radiation.

The starter's cautious Safe Belt expedition had a 43.8-second median, 31.5
seconds of travel, 10.8 seconds of mining, and 30 credits. This meets the first
reward target but is much shorter than the hypothesized 4–7 minute first
expedition. A cautious Crystal Reach attempt completed in 138.7 seconds and
returned 91 credits. Every deeper starter attempt died before mining because
the route itself exceeded its hull budget. The adventurous case therefore
works only for the first hazardous ring; deeper biomes currently behave as
travel-time death gates for the starter.

Career results vary more by policy than by progression. In the tuned
50-expedition set, progression reached six ships, fourteen discoveries, and
12,433 lifetime credits; cautious reached all nine purchasable ships, fourteen
discoveries, and 38,429 credits. Greedy and opportunist still favor short inner
runs and therefore progress much less broadly. Reckless died on all 50
expeditions and earned zero. This proves that policy matters, but the extreme
policies are stress cases rather than expected-player forecasts.

The original 24/40/70/120 HP templates made medium and large deposits resolve
too quickly for strong drills. This pass retains 24 and 40 HP, increases the
moving medium template to 100 HP, and the dense large template to 180 HP.
That makes large deposits a commitment and intentionally means most specialist
holds fill before depletion; 150–185 CU haulers can finish them, giving cargo
ships a distinct expedition rhythm.

## Accepted tuning in this pass

- Kestrel Scout price: 250 to 100 credits. Progression, selective, greedy, and
  opportunist careers now unlock, afford, and purchase it on expedition 3;
  cautious does so on expedition 4. The baseline purchase was expedition 7–9.
- Foundry Hauler: speed 80 to 90 and mining drain 5 to 3.
- Freight Mule: speed 68 to 85 and mining drain 5 to 3.
- Citadel Barge: speed 52 to 80 and mining drain 6 to 3. At 52, the ship named
  as an outer-ring lifter could not complete an Eventide round trip inside the
  30-minute expedition limit. At 80, it can make that commitment while still
  being far slower than dedicated scouts and couriers.
- Eventide Halo radiation: 3 to 4. This gives the Void Lance's resistance 4 a
  real purpose and turns Eventide into an adventurous, damaging destination
  for resistance-3 ships rather than another harmless outer ring.

These are authored-content changes, not new systems. They preserve the
confirmed rule that regeneration pauses while mining and an empty battery must
recover to 25% before extraction restarts.

The resulting identities remain horizontal:

- Kestrel and Ion Runner minimize travel but have small holds and weak dense-
  asteroid matchups; Horizon trades some speed for range, battery, and hull.
- Foundry, Freight, and Citadel extend expedition capacity. Foundry is the
  near-ring hauler, Freight the radiation-2 armored hauler, and Citadel the
  slowest but deepest/hardest-to-kill cargo commitment.
- Ember Bore, Ember Cutter, and Void Lance win resistant-rock throughput, but
  their 48–72 CU holds prevent them from replacing haulers. Ember Cutter's
  permanent no-insurance rule makes its high speed a real risk choice.

No tuned ship has every maximum: the fastest ship has 32 cargo and 62 hull;
the largest hold is still slower with a 3.6 mining rate; the strongest drill
has only 72 cargo. The starter is intentionally superseded in specific roles,
but no purchasable ship is a strict upgrade over every other purchasable ship.

## Mining misses: explicit GDC conflict

The GDC states both that each HP mined generates loot and that mining should
deliver frequent rewards. The new owner feedback requests occasional misses.
These interpretations are possible:

1. **Loot-roll miss:** every HP is an extraction attempt, but the hidden roll
   may yield no cargo. Feel gains visible dry beats and income variance; ship
   identity could use hit rate, but this directly revises “each HP generates
   loot.” Long misses can make income feel arbitrary.
2. **Separate extraction progress and cargo success:** HP always falls while a
   hidden efficiency roll determines cargo. This is mechanically clear and
   allows partial deposits without guaranteed cargo, but creates the same GDC
   revision and risks making large deposits feel wasteful.
3. **Audiovisual misses only:** economic output remains one cargo per HP while
   some laser beats look or sound weak. This fully preserves the GDC economy,
   but the miss is cosmetic and cannot strengthen ship identity.
4. **Bundled cadence:** every HP remains economically productive, but rewards
   are accumulated and presented in irregular bundles. This preserves total
   income and surprise but changes feedback timing, not extraction success.

Recommendation: accept model 1 with a high, server-only base hit rate (initial
hypothesis 85–90%), a guaranteed-success pity bound of at most two consecutive
misses, and no new ship statistic in the MVP. Drill strength already expresses
material matchup and mining speed expresses throughput. A separate hit-rate
stat would be difficult to read and likely collapse into another throughput
ranking. If later play proves a ship-identity gap, “extraction efficiency” can
be tested as a small modifier after the base cadence works.

This recommendation is **not accepted behavior yet**. No economic miss has
been implemented. The simulator now records attempts, hits, misses, longest
streak, first reward time, and HP removed so the rule can be tested immediately
after owner acceptance. Hidden probabilities must remain server-only.

## Energy findings

The authoritative duty cycle is intentional: regeneration pauses during active
mining, and an empty battery must recover to 25% before mining resumes. In the
original report, scenario-group median energy waiting averaged 6.33 seconds.
That number combined true lockouts with a simulator error: energy was frozen
during travel even though production applies passive recharge whenever mining
is inactive. After reusing the authoritative recharge rule during simulated
travel and counting only actual energy locks, the corrected baseline among the
1,991 expeditions that mined is:

- 7.32 seconds mean wait; median zero; p90 25.5 seconds; maximum 97.7 seconds.
- 19.8% of mining expeditions stall at least once.
- Citadel averages 42.18 seconds and stalls in 83.2% of mining runs; Freight
  averages 12.83 seconds / 54.3%; Foundry averages 7.02 seconds / 46.7%.

The tuned matrix retains the duty cycle but concentrates it in long resistant
commitments:

- 1.79 seconds mean wait; median zero; p90 3.3 seconds; maximum 29.4 seconds.
- 10.6% of mining expeditions stall at least once.
- Citadel averages 9.26 seconds and stalls in 41.8% of mining runs; Freight
  averages 3.97 seconds / 27.1%; Foundry averages 1.89 seconds / 19.0%.

Allowing regeneration during mining was tested and rejected after owner
clarification. It reduced scenario-group median waiting to 0.22 seconds but
removed the intended duty cycle. Further improvement should retain the rule
and tune drain and expedition behavior. The current pass does that: travel and
repositioning are recovery windows, while a pilot who insists on finishing a
resistant large deposit can still trigger the 25% recovery cycle.

## First-hour and expedition pacing

The simulator is a perfect-input mechanical lower bound, so it cannot validate
human orientation time. With that limitation:

- Prospector cautious Safe Belt: 43.8-second median flight expedition, 8.4
  seconds to first resource, 30 credits, plus 15 seconds station service.
- Prospector progression Safe Belt: 41.6 seconds, 12.7 seconds to first
  resource, 36 credits, and 90% hold fill.
- Prospector cautious Crystal Reach: 138.4 seconds, 66.7 seconds to first
  resource, 91 credits, and no deaths. The travel leg makes this a clearly
  larger commitment, but it misses the 45-second first-reward target.
- The first ship purchase now occurs on expedition 3 for the progression
  policy (2.75 simulated wall-clock minutes). Human learning and interface
  time will increase the clock, but the expedition-count target is met.

The 4–7 minute first-complete-expedition hypothesis is not met mechanically;
stretching the Safe Belt solely to reach it would delay the reward cadence and
make repeat station trips worse. Treat 4–7 minutes as a human onboarding
playtest target, not a reason to add empty travel. The first dangerous-biome
temptation and selling-page time remain presentation/manual-play questions.

## Comfortable and adventurous attempts

The following uses the cautious policy and five deterministic seeds. Each ship
attempts the first biome above its radiation rating; resistance-3 ships attempt
the new radiation-4 Eventide Halo. Void Lance has no more dangerous authored
biome, so its deepest comfortable route is shown.

| Ship | Test route | Productive returns | Deaths | Mean haul | Mean hull lost | Reading |
|---|---|---:|---:|---:|---:|---|
| Prospector | Crystal Reach | 80% | 0% | 85 cr | 51 / 90 | Small haul is possible, but the starter must turn early |
| Foundry Hauler | Ember Expanse | 100% | 0% | 603 cr | 46 / 170 | Hold and hull buy a useful underprepared haul |
| Kestrel Scout | Iron Frontier | 100% | 0% | 145 cr | 21 / 65 | Speed enables a small escape haul |
| Horizon Surveyor | Iron Frontier | 100% | 0% | 214 cr | 40 / 78 | Battery/range identity supports cautious scouting |
| Freight Mule | Iron Frontier | 100% | 0% | 880 cr | 164 / 215 | Valuable but genuinely narrow due to slow return |
| Ion Runner | Eventide Halo | 80% | 0% | 85 cr | 27 / 62 | Fastest deep temptation; narrow hold limits reward |
| Ember Bore | Eventide Halo | 100% | 0% | 631 cr | 66 / 120 | Strong drill converts a short unsafe window well |
| Ember Cutter | Eventide Halo | 100% | 0% | 482 cr | 55 / 105 | Fast extraction works, but uninsured loss remains the stake |
| Citadel Barge | Eventide Halo | 100% | 0% | 1,979 cr | 195 / 290 | Huge, long, costly commitment; reckless policy dies 60% |
| Void Lance | Eventide Halo (comfortable) | 100% | 0% | 607 cr | 0 / 135 | Resistance 4 creates the only harmless Eventide route |

This is the intended soft-gradient result: the next band is inefficient and
damaging rather than locked. It does not imply that every ship should reach
Eventide; lower-resistance ships correctly exhaust their hull before crossing
several unsafe bands.

## Biome promises and adventurous entry

| Biome | Promise and mining character | Risk / comfortable ships | Return reason |
|---|---|---|---|
| Safe Belt | Immediate, dense common-income learning field | Harmless; every ship | Fast ferrite and social proximity |
| Crystal Reach | First valuable collection ring; crystal-heavy | Starter is adventurous; shielded scouts comfortable | Early rare-resource variety |
| Ember Expanse | Hot, drill-oriented deposits | Radiation-2 ships comfortable | Cindergrain, Heliorite, Fluxstone |
| Iron Frontier | Dense industrial hauling | Radiation-3 ships; weaker drills inefficient | Densite, Cobaltine, Magnetite |
| Ion Bloom | Mixed high-value families and moving targets | Fast radiation-3 ships | Duskglass, Gravite, Tidequartz |
| Ashfall Verge | Slow outer commitment and resistant mining | Deep miners and barges | Heliorite/Flux/Magnetar mixture |
| Verdigris Shoals | Broad collection expedition | Outer-ring haulers | Cobalt, frost, and tide crossover |
| Eventide Halo | Longest, broadest rare-resource hunt | Radiation 4; Void Lance comfortable, resistance-3 ships adventurous | Umbra, Starseed, Duskglass, Gravite |

The middle outer rings intentionally remain radiation 3 and are differentiated
by travel commitment and family mix. Eventide's increase to 4 restores the
distance/radiation gradient without a hard gate: radiation-3 ships can take a
small or costly haul and escape, while Void Lance converts its otherwise idle
resistance point into a comfortable route. No safe pockets or route
compression were added in this pass.

## Comparable-game principles

- EVE's mining-barge rebalance explicitly moved away from one dominant
  high-yield/large-hold choice and differentiated yield, durability, range,
  speed, and hold capacity. That strongly supports Spaceminer's horizontal
  ship goals rather than a universal deep-miner upgrade.
  [EVE ship-balance patch notes](https://www.eveonline.com/news/view/patch-notes-version-19-11)
- Deep Rock Galactic's own example debrief records a 21:39 mining mission and
  frames richer ground as more hostile. Spaceminer should borrow the readable
  risk/reward framing, not DRG's combat pressure or mission structure.
  [Deep Rock Galactic official site](https://www.deeprockgalactic.com/)
- No Man's Sky uses biome-specific resources and tool requirements to make
  exploration legible, and later expanded inventory substantially. The useful
  lesson is that capacity progression reduces friction; hard tool locks and
  crafting conflict with Spaceminer's MVP.
  [Foundation update](https://www.nomanssky.com/foundation-update/)
  [Waypoint update](https://www.nomanssky.com/waypoint-update/)
- SteamWorld Dig ties riches to descent and permanent traversal capability.
  The transferable principle is that return capacity should expand alongside
  ambition; its platforming and hard terrain gates do not fit Spaceminer.
  [SteamWorld Dig](https://thunderfulgames.com/games/steamworld-dig/)
- Dome Keeper and Wall World create “one more node” through a recurring return
  deadline. Spaceminer can use radiation margin and hold pressure for the same
  question, but combat waves would violate its relaxed shared-world identity.
  [Dome Keeper Relic Hunt](https://domekeeper.wiki.gg/wiki/Relic_Hunt)
  [Wall World store description](https://store.steampowered.com/app/2187290)

## Remaining simulator limitations

The simulator still models direct paths, perfect input, immediate decisions,
and no social or presentation time. Its timing is a mechanical lower bound.
The new raw evidence distinguishes outbound/return travel, per-asteroid
resistance and effective rate, depletion time, cargo and credit yield, partial
abandonment, energy stalls, cargo fill, first reward, station service,
real-minute income, return reason/quality, and distribution tails. Career
reports include unlock, affordability, and purchase milestones.

Remaining gaps are human rather than formulaic: visibility and decision time,
how quickly a new player identifies a useful asteroid, manual target selection,
selling interaction time, and the emotional effect of hull/insurance risk.
Five seeds are also too few for final tail confidence, especially once an
economic miss rule is accepted. Career policy choice is deterministic and
should not be read as a forecast of the player population.

## Human playtest checklist

- Time first visible asteroid, first reward, and first completed sale from a
  new account.
- Mine one 24, 40, 100, and 180 HP deposit with the Prospector, Ember Bore,
  Foundry Hauler, and Void Lance; record whether resistance is inferable.
- Deliberately empty each battery. Record whether recovery invites movement or
  leaves only waiting, and whether the 25% restart point is understandable.
- Run Safe Belt, Crystal Reach, and one underprepared deeper attempt. Note the
  turn-back decision, haul value, and whether death felt chosen.
- Compare two consecutive Prospector expeditions with a Kestrel Scout and
  Foundry Hauler expedition; check station-trip annoyance and ship identity.
- Verify the 180 HP final depletion feels climactic and remains visible before
  respawn ambiguity. Coordinate visual/audio changes with the presentation
  owner rather than changing presentation code in this branch.
