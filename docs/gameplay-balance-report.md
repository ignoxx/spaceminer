# MVP gameplay balance report

Status: tuning implementation and simulator evidence, updated 2026-08-23 (third
pass plus crowded-universe evidence). The retained
second-pass evidence is 16,800 expeditions (every ship, biome, and policy over
30 deterministic seeds), 210 independent 40-expedition careers, 200 samples
per isolated ship/asteroid case, and 1,000 seeds per shared-asteroid matchup,
family/size value experiment, and production-generated biome field.

This report separates measured production behavior, hypotheses, and unresolved
design. Baseline raw results used the unmodified `main` content at commit
`0ed5088`, five deterministic seeds for every ship/biome/policy combination,
and seven 50-expedition careers. The tuned comparison repeats the same 2,800
expeditions and career seeds. Five seeds expose structural failures but do not
estimate rare-event tails; release candidates should still run at least 30.

## Third pass: deep-ring value ladder, freight gate, light holds

Direct simulation of the accepted second-pass content exposed an economy-wide
reward inversion: income per minute *collapsed* with depth. Comfortable cohorts
(ship radiation resistance at or above the ring's rating, productive returns
only) filled roughly 90% of their holds in every ring, so the collapse was pure
value density rather than risk-driven early retreats:

| Ring | Median haul before | Trip time | Income before |
|---|---:|---:|---:|
| Safe Belt | 48 cr | 32 s | 63 cr/min |
| Crystal Reach | 451 cr | 98 s | 231 cr/min |
| Ember Expanse | 539 cr | 194 s | 149 cr/min |
| Iron Frontier | 575 cr | 272 s | 120 cr/min |
| Ion Bloom | 775 cr | 391 s | 110 cr/min |
| Ashfall Verge | 640 cr | 510 s | 71 cr/min |
| Verdigris Shoals | 638 cr | 637 s | 58 cr/min |
| Eventide Halo | 1,877 cr | 823 s | 132 cr/min |

Iron paid less than the easier Ember ring, Ashfall and Verdigris paid less
than Ion Bloom two rings closer, and a Verdigris full hold (638 cr) took six
times longer than a Crystal full hold (451 cr) for barely more value. Beyond
Crystal or Ember, depth was economically irrational; half the map was dead
space for wealth-track players. A related cluster of pacing failures shared
the same root: credits-per-CU rose too slowly with depth.

### Accepted changes in this pass

- **Resource sell values** were refitted so each deeper ring pays visibly more
  per cargo unit while Crystal and Safe Belt stay near their accepted values.
  Ferrite stays 1 and prismite/lumen shards are unchanged; silicate 4→8,
  cindergrain 10→15, cobaltine 8→20, fluxstone 12→22, magnetite 11→25,
  auric salt 18→25, densite 14→30, tidequartz 16→36, frostiron 20→50,
  gravite 28→40, redshift ore 32→46, heliorite 35→47, duskglass 48→55,
  umbracite 55→65, nightbloom 60→65, starseed 75→80, void pearl 40→48.
  Hidden loot-table weights are untouched; only public fixed sell prices moved.
- **Ashfall and Verdigris family weights** now lean into their documented
  signatures instead of diluting them with shallow filler: Ashfall dropped its
  foundation share and shifted ember/iron weight into helior/magnetar;
  Verdigris shifted iron/crystal weight into tide/frost. Biome-owned family
  probability is the mechanism the GDC assigns to biomes.
- **Heavy Haul threshold 100 → 70 CU.** The old gate required a single haul no
  starter-tier hold could reach and that only Foundry (at exactly 100% fill),
  Citadel, or Freight itself could ever meet; four of seven career policies
  never unlocked Freight Mule in 40 expeditions. Seventy CU is reachable by
  any hauler-class expedition without trivializing the achievement.
- **Light-ship holds**: Kestrel 28→34, Ion Runner 32→38, Horizon Surveyor
  36→44. The three earliest purchasable ships previously all held *less* than
  the starter's 40 CU, so the first purchases felt like downgrades in the most
  legible statistic and cargo-minded pilots skipped them entirely. The scout
  still holds less than the starter (authored test invariant), and the drill
  trio keeps its compact-hold identity (60/48/72) plus all hauler ratios.
- **Simulator greedy-policy fix** (no production behavior change):
  `chooseCareerBiome` claimed to stretch "into the nearest biome beyond its
  rating" but actually returned the deepest equal-radiation band from an
  unstable sort, sending R2 ships to Verdigris (51,000+ GU at 3.25 hull/s)
  that they cannot even reach. Greedy now picks the nearest unrated band the
  hull can physically enter with 25% reserve and otherwise farms its deepest
  rated ring. The bug predated this pass; the Horizon hold bump exposed it.

### Matched evidence (same 30-seed matrix and career harness)

Comfortable-cohort ladder after tuning — fully monotonic haul growth with
smoothly decaying (never collapsing) income, and unchanged survival:

| Ring | Median haul | Income | Haul change |
|---|---:|---:|---:|
| Safe Belt | 48 cr | 64 cr/min | +0% |
| Crystal Reach | 501 cr | 255 cr/min | +11% |
| Ember Expanse | 809 cr | 227 cr/min | +50% |
| Iron Frontier | 1,150 cr | 244 cr/min | +100% |
| Ion Bloom | 1,332 cr | 196 cr/min | +72% |
| Ashfall Verge | 1,345 cr | 154 cr/min | +110% |
| Verdigris Shoals | 1,348 cr | 126 cr/min | +111% |
| Eventide Halo | 2,579 cr | 175 cr/min | +37% |

Global matrix totals moved income 91.9→130.5 cr/min with deaths 872→873,
productive returns 11,241→11,238, and trip times unchanged: the entire delta is
deep-ring value, not new risk or padding. The income-win concentration
(Citadel 27, Freight 21, Void Lance 8 of 56 cells) keeps the accepted baseline
shape, and the experience audit still passes every 120-speed/250-range floor.

Thirty-seed, 40-expedition careers on both content variants under the fixed
greedy policy show the pacing repair. Purchase medians (expedition number):

| Policy | Before | After |
|---|---|---|
| progression | scout 3, horizon 7, hauler 13, ion 19, bore 32 | scout 3, horizon 6, hauler 10, ion 14, bore 22, cutter 34 |
| cautious | scout 4, horizon 8, ion 14, bore 22, citadel 31 | scout 4, horizon 6, ion 9, bore 16, citadel 17 |
| greedy | hauler 31, freight 36 | horizon 17, hauler 20, freight 23 |
| opportunist | hauler 30, freight 34 | horizon 17, hauler 20, freight 23 |
| selective | horizon 19, hauler 23, bore 30, cutter 39 | horizon 19, hauler 22, freight 26, bore 28, cutter 33, void lance 38 |

The mid-game drought closed: no goal-directed policy waits more than ~8
expeditions between purchases, Void Lance entered selective careers at all,
and station churn fell (greedy 19.4→10.1 trips/hour, opportunist 17.6→10.8,
cautious 8.8→6.8) because richer loads make each trip worth more docked
inventory. Progression turnover play remains deliberately short (2.27-minute
median flights, 23.8 trips/hour) because that policy pins itself to the fast
Ion Runner; it is a valid active playstyle, not a defect, and its real-time
income rose 97→167 cr/min. No goal-directed policy died in either variant;
reckless remains the intentional total-loss probe.

Deliberately untouched: ship prices (purchase timing healed without repricing),
energy duty cycle, radiation thresholds and damage rates, asteroid templates,
mining speeds, respawn timers, and the not-accepted mining-miss design question.

## Crowded shared-universe evidence

The new `crowd` simulator mode places several pilots in one persistent world:
they alternate expeditions against shared asteroid state and one clock, so
shared depletion, respawn windows, and search-cost inflation can be compared
under serialized departures. Every group size replays identical deterministic
worlds, so pilot count is the only configured difference; concurrent travel
and target selection remain outside this mode.

Thirty runs of 25 expeditions per pilot (homogeneous populations) give a clean
pair of bounds. Turnover play pays a real but bounded competition tax; patient
deep-ring play is essentially immune:

| Opportunist pilots | Search s/exp | Income | Premined-by-others share |
|---:|---:|---:|---:|
| 1 (solo) | 81.0 s | 125.5 cr/min | 0% |
| 2 | +36.9% | −18.2% | 18.2% |
| 4 | +58.9% | −26.9% | 30.7% |
| 8 | +63.8% | −30.6% | 35.7% |

Cautious pilots under the same crowding moved income by at most ±1% and search
by at most ±4%, despite seeing 20–48% premined deposits: their long deep-ring
expeditions leave large shared-clock respawn windows between visits, and their
large holds take partial bites of half-eaten dense rocks anyway. The two
styles also interact: in mixed cautious/opportunist worlds the aggregate tax
sits well below the homogeneous-opportunist bound because the styles deplete
different rings at different rhythms.

Reading for design: current authored field density and respawn timers
(1,200–2,700 s) hold up in serialized cohorts of up to eight same-policy
pilots—no collapse, no death-rate or reach change, and a bounded income tax
concentrated on nearest-target turnover play in shared inner belts. This is
enough to defer a density or respawn change, but not a claim about eight truly
concurrent pilots; live multiplayer observation remains the deciding evidence.

## Immediate movement and range playtest correction

Direct owner play established a comfort scale the economic simulation had not
encoded: speeds below 120 GU/s feel unacceptably slow, 120 is a useful starting
floor, 175 feels advanced, 210 feels fast, and 250 feels appropriately
endgame-fast. It also established 250 GU as the minimum comfortable mining
range. These judgments override a favorable income result: extra cargo or
hull cannot compensate for a ship that feels bad to fly or requires awkwardly
close mining.

The authored roster now uses these bands:

| Ship | Speed before → now | Range before → now | Preserved identity |
|---|---:|---:|---|
| Prospector | 120 → 120 | 350 → 350 | forgiving long-range starter |
| Citadel Barge | 95 → 130 | 190 → 300 | slowest purchasable bulwark, immense hull |
| Freight Mule | 100 → 135 | 205 → 300 | largest armored hold |
| Foundry Hauler | 105 → 145 | 180 → 275 | early large-hold ship |
| Ember Bore | 115 → 150 | 150 → 250 | accessible resistant-rock specialist |
| Void Lance | 110 → 165 | 220 → 325 | strongest drill and outer-ring protection |
| Ember Cutter | 145 → 175 | 175 → 250 | advanced high-risk extraction |
| Horizon Surveyor | 175 → 175 | 260 → 400 | advanced long-range survey comfort |
| Kestrel Scout | 210 → 210 | 170 → 275 | fast early explorer |
| Ion Runner | 250 → 250 | 210 → 300 | endgame-fast fragile courier |

This deliberately bends the earlier numeric ordering while preserving the
GDC's intent. The GDC describes collectible, horizontal ship progression and
says there is no perfect ship. The suggestion that each newly unlocked ship
must always be a little better would instead create a vertical upgrade ladder,
so it is not adopted. The comfort floor applies to every ship; identities
remain in cargo, drill/resistance matchup, range above the floor, energy,
radiation reach, hull, insurance, and speed bands above the floor. In
particular, “very slow but economically compensated” is no longer treated as a
healthy horizontal niche.

### Why the simulator missed the problem

- It evaluated speed mainly through trip duration, radiation survival, and
  credits per minute. A huge hold or hull could compensate mathematically for
  an unpleasant second-to-second flight experience.
- It had relative ship rankings but no absolute, human-calibrated comfort
  floor. A ship could be the “slow hauler” even when its absolute speed was
  already below what playtesting found acceptable.
- It automatically steered to 75% of mining range with perfect timing. The
  live client asks the player to judge range, move, stop, and issue mining, so
  the bot hid the input and readability cost of short range.
- It cannot render parallax, screen-edge motion, trails, camera response, or
  audio. A speed value can be mechanically adequate and still look slow.

The simulator now treats direct play as calibration rather than noise. Every
matrix and sensitivity report audits the 120-speed and 250-range floors,
converts speed into seconds per 1,000 GU and seconds per reference screen, and
records target-selection distance, initially-in-range rate, and every target
approach's count, time, and distance. Mining range also has a paired ±20%
sensitivity experiment. These measurements cannot assign a numeric “fun”
score, but they prevent an economy result from silently overruling known feel.

### Matched simulation evidence

The current and previous rosters were rerun through the newly instrumented
simulator over the same 16,800 ship/biome/policy/seed cases. This isolates the
speed and range edits while keeping mining, energy, cargo, radiation, world
generation, and policy decisions unchanged:

| Measure | Previous roster | Current roster | Change |
|---|---:|---:|---:|
| Average expedition | 379.2s | 313.7s | −17.3% |
| Average travel | 350.5s | 284.8s | −18.8% |
| Average mining | 12.9s | 13.1s | +1.7% |
| Average target-approach time | 9.38s | 7.06s | −24.7% |
| Average approach legs | 1.93 | 1.71 | −11.4% |
| Target selected while already in range | 2.92% | 3.99% | +1.07 points |
| Productive returns | 11,135 | 11,241 | +106 |
| Deaths | 899 | 872 | −27 |
| Average real-time income | 74.2 cr/min | 91.9 cr/min | +23.9% |

The range result is intentionally interpreted as feel evidence, not only an
income buff. In a separate 30-seed, 50,400-outcome paired sensitivity run,
−20%/+20% range moved global income by −0.40%/+0.32%, approach time by
+3.62%/−3.68%, and the initially-in-range rate by −0.43/+0.41 percentage
points.
An economy-only optimizer would therefore keep undervaluing range. The larger
24.7% previous-to-current approach improvement comes from combining the
authored range increases with faster closing speeds. Citadel falls from 23.65
to 17.18 seconds of approach per expedition, Freight from 11.59 to 8.42, Ember
Bore from 12.90 to 9.52, and Void Lance from 14.20 to 8.85.

The income rise is large but does not create a single purchasable winner in
the simulator's dominance audit. Citadel wins 28 of 56 biome/policy income
cells, Freight 20, and Void Lance 8; no purchasable ship is dominated across
income, productive returns, survival, reach, arrival, and first reward. The
starter is mechanically dominated in that audit by several purchased ships,
but retains its unique unlimited recovery and forgiving 350-GU range. That is
an expected beginner-safety value which the economic audit does not score.

Thirty-seed, 40-expedition careers show the main pacing tradeoff. Cautious
median expeditions move from 8.35 to 6.60 minutes and selective from 5.04 to
4.20, both inside or near the first-hour hypotheses. Greedy, opportunist, and
progression careers remain shorter at 2.87, 3.15, and 2.12 minutes; faster
travel raises their station trips per hour. Those policies intentionally favor
nearby turnover, but the earlier playtest concern that cargo fills too quickly
remains valid. It should be addressed through cargo/expedition progression,
not by restoring ships that feel bad to fly.

### Presentation handoff (no presentation code changed here)

At the default 1 pixel/GU scale, 120 crosses a 1,280-GU screen in 10.67 seconds;
175 takes 7.31 seconds, 210 takes 6.10 seconds, and 250 takes 5.12 seconds. The
current 0.05-second camera lookahead moves framing by only 6 pixels at speed
120 and 12.5 pixels at speed 250. The background has parallax layers, but the
playtest shows they do not provide enough stable near-field optic flow.

Recommended presentation work for the separate UI session is: add sparse,
high-contrast near-field motes or debris concentrated near screen edges; scale
trail length, thrust bloom, and engine audio through the 120–250 speed band;
use smooth camera lookahead around 0.12–0.18 seconds; and retain clear motion
cues in reduced-effects mode. Avoid camera shake so the relaxed shared-world
identity remains intact. Mining range and station service range should be
visible in the world, but that presentation belongs to the UI overhaul.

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
  than or equal to ship resistance; otherwise it deals that biome's authored
  damage per second. Excess radiation above the threshold does not further
  multiply damage. The final content uses 2.0–3.25 hull/second through the
  first seven rings; Eventide uses a route-compensated 1.5 at radiation 4.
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
| Citadel Barge | 3.20 | 3.20 | 3.20 | 1.83 |
| Ember Bore | 7.00 | 7.00 | 7.00 | 7.00 |
| Ember Cutter | 8.50 | 8.50 | 8.50 | 8.50 |
| Void Lance | 9.50 | 9.50 | 9.50 | 9.50 |

Resistance is mechanically substantial: an Ion Runner falls to 25% of its
base rate on R28, Prospector to 29%, and Kestrel to 29%; the three deep drills
remain at full rate. Drill strength is therefore distinct from mining speed:
After the identity correction, Foundry narrowly beats Citadel across these
categories; Citadel's higher drill keeps the R28 gap to 1.93 versus 1.83 even
though Foundry has 41% more base mining speed. Citadel is an endurance ship,
not a hidden drill upgrade. The legibility problem is real, but the underlying
choice is not too small. Presentation should communicate effective rate/poor
matchup rather than exposing hidden loot odds.

## Isolated size, resistance, and hold evidence

Full-depletion timing below uses the exact production mining step, including
the confirmed zero-energy lock and 25% recovery threshold. “Dense hold” stops
at the real cargo limit; it is the time a player actually commits before a
return, not a fictional 180-CU hold.

| Ship | 24 HP R5 | 40 HP R10 | 100 HP R16 | 180 HP R28 full | Dense hold time / wait | HP left |
|---|---:|---:|---:|---:|---:|---:|
| Prospector | 6.9s | 14.3s | 82.6s | 281.6s | 52.8s / 12.5s | 140 |
| Kestrel Scout | 8.0s | 16.7s | 85.1s | 285.9s | 37.4s / 4.5s | 152 |
| Foundry Hauler | 5.4s | 8.9s | 29.7s | 123.7s | 62.0s / 10.0s | 80 |
| Horizon Surveyor | 6.4s | 10.6s | 48.2s | 171.8s | 26.6s / 0s | 144 |
| Ion Runner | 8.6s | 20.5s | 90.3s | 305.4s | 45.8s / 0s | 148 |
| Freight Mule | 5.8s | 9.6s | 27.3s | 113.0s | 91.9s / 20.3s | 30 |
| Citadel Barge | 7.5s | 12.5s | 31.3s | 166.7s | 110.1s / 38.8s | 50 |
| Ember Bore | 3.5s | 5.8s | 14.3s | 35.3s | 8.6s / 0s | 120 |
| Ember Cutter | 2.9s | 4.8s | 11.8s | 34.1s | 5.7s / 0s | 132 |
| Void Lance | 2.6s | 4.3s | 10.6s | 19.0s | 7.6s / 0s | 108 |

Small deposits remain 2.6–8.6 seconds and therefore preserve rapid positive
reinforcement. Medium deposits distinguish weak drills (48–90 seconds) from
specialists (11–14 seconds). Large deposits either fill a specialist's compact
hold quickly or create a 92–110 second heavy-ship commitment. Freight leaves
30 HP and Citadel 50 HP; full depletion is now a deliberate revisit or
multiplayer opportunity rather than one economically dominant ship's routine
haul. Citadel can still finish the body in 166.7 seconds when given a lab hold,
exposing seven energy stalls and 67.8 seconds of recovery.

Size changes quantity, never rarity. A 24-HP Crystal-family deposit has 170
expected credits with a 1,000-seed p10/median/p90 of 109/167/236; the same
family at 180 HP has 1,274 expected and 1,110/1,262/1,428. Starseed at those
sizes is 1,442 and 10,816 expected. Foundation is exactly one credit per HP.
Large deposits are therefore worth committing to when the visible family and
route justify it, while the actual contents remain hidden. Production still
has no economic misses, so active-mining dry spells are only sub-unit timing,
not failed loot rolls.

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

## Second-pass simulator fidelity

The second pass found and corrected six balance-changing evidence errors:

- Policies could select asteroids from prefetched cells outside the client's
  authoritative 2,000 GU interest radius. Selection now uses only targets a
  real client receives and records first-visible time separately.
- No-target policies could remain stationary at a biome waypoint. They now
  execute deterministic local search legs inside that biome, and search time,
  distance, and legs are explicit.
- Career progression did not record the server's cargo-unit and largest-haul
  statistics. The 100/150 CU achievements and their ship unlocks now occur
  under the same conditions as production.
- Career mode bought every affordable ship in one station visit and reported
  one seed per policy. It now makes at most one policy-valued purchase per
  visit and reports 30-career unlock, affordability, purchase, usage, biome,
  discovery, achievement, death, insurance, and loss distributions.
- Pre-return movement was all labeled outbound travel. It is now partitioned
  into station-to-first-extraction, post-mining reposition, and return travel;
  search is an explicitly marked subset rather than extra elapsed time.
- Requested destinations were reported as reached even when a cautious pilot
  turned back in an earlier radiation band. Reports now distinguish attempt
  from actual biome entry and record hull at biome arrival and station return.

The isolated mining lab invokes `mining.Step` directly and gives every
ship/template pairing both a full-depletion test hold and the real authored
hold. Expedition observations no longer stand in for a clean depletion test.
Designer-only family/size sampling uses hidden production loot tables, but
policies and clients still cannot inspect them.

The authoritative mining step now returns behavior-neutral measurements for
active extraction time, energy consumed, energy-lock recovery, HP removed, and
attempt outcomes. This avoids inferring fractional-tick results in the
simulator when a deposit depletes, a hold fills, or the battery reaches zero.

The original 24/40/70/120 HP templates made medium and large deposits resolve
too quickly for strong drills. This pass retains 24 and 40 HP, increases the
moving medium template to 100 HP, and the dense large template to 180 HP.
That makes large deposits a commitment and intentionally means most specialist
holds fill before depletion. Even the 130–150 CU heavy ships leave a remainder
for another visit or another player, giving cargo ships and group mining
distinct expedition rhythms.

## Accepted tuning in this pass

- Kestrel Scout price: 250 to 100 credits. Progression, selective, greedy, and
  opportunist careers now unlock, afford, and purchase it on expedition 3;
  cautious does so on expedition 4. The baseline purchase was expedition 7–9.
- Foundry Hauler: speed 80 to 145 and mining drain 5 to 3.
- Freight Mule: speed 68 to 135 and mining drain 5 to 3.
- Citadel Barge: speed 52→95→130, cargo 185→130, mining speed 3.6→3.2, and
  drain 6→4. At 52 it could not complete an Eventide round trip inside the
  30-minute limit. The first 95-speed/185-hold hypothesis then won median
  income in 48 of 56 biome/policy cells, but direct play found 95 unacceptably
  slow regardless of that economy. The current bulwark keeps the immense 290
  hull and radiation-3 reach, but Freight owns the larger hauling case and
  drilling specialists finish resistant bodies sooner.
- Eventide Halo radiation: 3 to 4. This gives the Void Lance's resistance 4 a
  real purpose and turns Eventide into an adventurous, damaging destination
  for resistance-3 ships rather than another harmless outer ring.
- The earlier global speed pass moved Prospector 105→120, Kestrel 190→210,
  Foundry 90→105, Horizon 155→175, Ion Runner 230→250, Freight 85→100,
  Citadel 80→95, Ember Bore 100→115, Ember Cutter 125→145, and Void Lance
  92→110. A matched 5,600-expedition hypothesis cut mean expedition time
  414.7→366.9 seconds and raised real-time income 68.3→77.3 credits/minute
  without materially changing deaths (306→303), but the later direct playtest
  proved the relative increase was not enough. The current absolute comfort
  bands and per-ship values are recorded in the playtest correction above.
- Harmful-biome damage now distinguishes route risk instead of every unsafe
  ring dealing the same 2.5 hull/second: Crystal 2.0, Ember 2.25, Iron 2.5,
  Ion 2.75, Ashfall 3.0, Verdigris 3.25, and Eventide 1.5. Eventide remains
  uniquely dangerous through its radiation-4 threshold. Its lower raw damage
  is deliberate route compensation: resistance-3 ships receive a brief search
  and escape window after the 63,000 GU crossing; reckless runs still lose the
  ship in 90–100% of tested attempts.
- Biomes now author independent field density and template weights through the
  same data-driven content pipeline. This is a small extension of the GDC's
  explicit “own asteroid distribution” rule: Safe favors quick static rocks;
  Ember, Iron, and Ashfall favor resistant commitments; Ion favors orbital
  rocks; Verdigris and Eventide mix both. Family selection remains independent
  of template selection, so size still never indicates rarity. The public
  snapshot carries these authored generation facts and compatibility advances
  to version 18.

These are authored-content changes, not new systems. They preserve the
confirmed rule that regeneration pauses while mining and an empty battery must
recover to 25% before extraction restarts.

The resulting identities remain horizontal:

- Kestrel and Ion Runner minimize travel but have small holds and weak dense-
  asteroid matchups; Horizon trades some speed for range, battery, and hull.
- Foundry, Freight, and Citadel extend expedition capacity. Foundry is the
  near-ring hauler, Freight the largest radiation-2 armored hauler, and Citadel
  the slowest but deepest/hardest-to-kill bulwark.
- Ember Bore, Ember Cutter, and Void Lance win resistant-rock throughput, but
  their 48–72 CU holds prevent them from replacing haulers. Ember Cutter's
  permanent no-insurance rule makes its high speed a real risk choice.

No tuned ship has every maximum: the fastest ship has 32 cargo and 62 hull;
the largest hold has radiation resistance 2; the largest hull has a 3.2 mining
rate and slowest travel; the strongest drill has only 72 cargo. The starter is
intentionally superseded in specific roles, but no purchasable ship is a strict
upgrade over every other purchasable ship.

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

The first tuned matrix retained the duty cycle but concentrated it in long
resistant commitments:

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

The previous 30-seed matrix separated stationary waiting from all time spent
recovering while locked. Among 11,295 runs that mined, mean stationary wait is
1.05 seconds, median and p90 are zero, 9.0% stall at least once, and mean total
locked recovery is 1.56 seconds. Policies reposition on 46.7% of stalled runs
when another visible deposit exists. Commitment policies remain put. The
isolated dense-deposit lab shows the important tail obscured by that aggregate:
the Prospector needs 281.6 seconds including 100.0 seconds waiting to deplete
180 HP, while the Void Lance needs 19.0 seconds with no wait. With real holds,
the Prospector fills 40 CU after 52.8 seconds and 12.5 seconds wait; the Lance
fills 72 CU after 7.6 seconds with none. Energy is therefore a matchup and
commitment decision without altering the confirmed regeneration rule. After
the Citadel identity correction, its 130-CU real hold takes 110.1 seconds with
38.8 seconds waiting and leaves 50 HP; forcing full depletion takes 166.7
seconds with 67.8 seconds recovery. Its safety now buys patience rather than
best-in-roster income.

The current speed/range matrix leaves this behavior effectively intact. Among
11,452 runs that mine, mean stationary wait is 1.08 seconds, 9.6% stall at
least once, and mean total locked recovery is 1.64 seconds. Faster flight does
not implement regeneration during mining or erase the intended 25% recovery
cycle.

## First-hour and expedition pacing

The simulator is a perfect-input mechanical lower bound, so it cannot validate
human orientation time. With that limitation:

- Prospector cautious Safe Belt: 29.1-second median flight expedition, 6.9
  seconds to first resource, 30 credits, plus 15 seconds station service. It
  now visits two deposits and depletes one on the median run instead of filling
  opportunistically from one large body.
- Prospector progression Safe Belt: 33.6 seconds, 6.6 seconds to first
  resource, 36 credits, and 90% hold fill.
- Prospector cautious Crystal Reach: 124.2 seconds, 59.2 seconds to first
  resource, 179 credits, and no deaths. The travel leg makes this a clearly
  larger commitment, but it misses the 45-second first-reward target.
- The first ship purchase now occurs on expedition 3 for the progression
  policy (2.71 simulated wall-clock minutes). Human learning and interface
  time will increase the clock, but the expedition-count target is met.

The 4–7 minute first-complete-expedition hypothesis is not met mechanically;
stretching the Safe Belt solely to reach it would delay the reward cadence and
make repeat station trips worse. Treat 4–7 minutes as a human onboarding
playtest target, not a reason to add empty travel. The first dangerous-biome
temptation and selling-page time remain presentation/manual-play questions.

The simulator now exposes pilot timing instead of silently pretending a human
makes instant decisions. With explicit new-player assumptions (5 seconds to
depart, 2 seconds per target, 1.5 seconds to return), the Prospector's Safe Belt
first reward is 13.3–16.0 seconds across policies and a complete flight is
39–49 seconds. The learned profile spans 8.2–11.2 seconds to reward and 32–42
seconds in flight. These are hypotheses, not observed UI timings. A real first expedition
can still approach the 4–7 minute onboarding target through orientation and
station interaction, but the spaceflight itself should not be padded.

## Comfortable and adventurous attempts

The following uses 30 deterministic seeds. Cautious pilots attempt the first
biome above their rating; resistance-3 ships use opportunist play in Eventide
because that is the intended short-window probe. Void Lance has no more
dangerous authored biome, so its deepest comfortable route is shown.

| Ship | Test route | Productive returns | Deaths | Median haul | Median hull lost | Reading |
|---|---|---:|---:|---:|---:|---|
| Prospector | Crystal Reach | 100% | 0% | 179 cr | 48 / 90 | A small valuable haul is reliable, but hull loss forces the turn |
| Foundry Hauler | Ember Expanse | 73% | 0% | 629 cr | 135 / 170 | Hold and hull buy value, but a poor field can force an empty retreat |
| Kestrel Scout | Iron Frontier | 93% | 0% | 85 cr | 35 / 65 | Speed enables a small escape haul; dense rocks curb throughput |
| Horizon Surveyor | Iron Frontier | 87% | 0% | 235 cr | 18 / 78 | Range and speed support cautious scouting |
| Freight Mule | Iron Frontier | 100% | 0% | 1,218 cr | 133 / 215 | The armored hold turns danger into a valuable commitment |
| Ion Runner | Eventide Halo | 60% | 0% | 18 cr | 53 / 62 | Fastest deep temptation; a narrow hold and narrow escape |
| Ember Bore | Eventide Halo | 53% | 0% | 40 cr | 111 / 120 | Strong drilling helps only when the search finds a deposit quickly |
| Ember Cutter | Eventide Halo | 70% | 0% | 335 cr | 96 / 105 | Fast extraction works, but uninsured loss remains the stake |
| Citadel Barge | Eventide Halo | 77% | 0% | 2,599 cr | 264 / 290 | Huge valuable commitment with most hull consumed |
| Void Lance | Eventide Halo (comfortable) | 80% | 0% | 1,997 cr | 0 / 135 | Resistance 4 creates the only harmless Eventide route |

This is the intended soft-gradient result: the next band is inefficient and
damaging rather than locked. It does not imply that every ship should reach
Eventide; lower-resistance ships correctly exhaust their hull before crossing
several unsafe bands.

## Generated biome differentiation

The prior generator used one global density and template distribution in every
biome. A biome's family/value mix and radiation were real, but claims such as
“dense industrial field” or “moving ion field” were not mechanically true.
The new authored overrides were sampled through the production world generator
across 1,000 deterministic seeds per biome:

| Biome | Asteroids/cell | In client view | Orbital | Mean HP | Median HP | Mean resistance | Mean expected deposit value |
|---|---:|---:|---:|---:|---:|---:|---:|
| Safe Belt | 15.9 | 14.0 | 13% | 37 | 24 | 7.6 | 37 cr |
| Crystal Reach | 14.0 | 12.2 | 40% | 56 | 40 | 10.6 | 475 cr |
| Ember Expanse | 12.0 | 10.6 | 35% | 97 | 100 | 16.3 | 1,217 cr |
| Iron Frontier | 12.0 | 10.5 | 29% | 117 | 100 | 19.2 | 1,231 cr |
| Ion Bloom | 13.9 | 12.1 | 65% | 79 | 100 | 13.8 | 1,344 cr |
| Ashfall Verge | 11.0 | 9.6 | 34% | 119 | 100 | 19.4 | 1,582 cr |
| Verdigris Shoals | 11.9 | 10.5 | 51% | 75 | 40 | 13.4 | 913 cr |
| Eventide Halo | 14.0 | 12.2 | 50% | 90 | 100 | 15.5 | 2,657 cr |

The expected-value column is designer-only and combines generated family mix,
template HP, and hidden loot expectations; policies and clients cannot inspect
loot tables. The per-view counts show no ring becomes empty by construction.
Mean nearest-neighbor spacing ranges from 370 GU in Safe Belt to 451 GU in
Ashfall, creating a modest density difference without turning search into hard
downtime. Safe Belt's 65% small-deposit share drives the median two-target,
one-depletion opening expedition. Iron's 45% dense share and Ion's 65% orbital
share now make their stated ship preferences mechanically true.

Target-choice evidence adds the decision layer the raw field counts missed.
Among expeditions that made at least one target choice:

| Biome | Mean visible options | Mean ≥75%-efficient options | Choices with an alternative | Mean search |
|---|---:|---:|---:|---:|
| Safe Belt | 5.06 | 4.69 | 89% | 3.6s |
| Crystal Reach | 5.21 | 4.34 | 88% | 1.4s |
| Ember Expanse | 2.61 | 1.74 | 53% | 27.8s |
| Iron Frontier | 4.47 | 2.64 | 84% | 1.5s |
| Ion Bloom | 3.46 | 2.81 | 75% | 4.7s |
| Ashfall Verge | 2.69 | 1.88 | 64% | 9.1s |
| Verdigris Shoals | 4.36 | 3.50 | 84% | 1.7s |
| Eventide Halo | 2.05 | 1.58 | 37% | 48.7s |

Safe and Crystal reliably offer a real “which rock?” choice. Eventide and
Ember more often force commitment to what the pilot can find, while Iron,
Ion, and Verdigris preserve alternatives with different resistance/motion
profiles. The 75% label is a reporting threshold, never a mining gate.

In the matched 16,800-expedition before/after matrix, this differentiation did
not create a broad economy or survival regression: mean duration changed
366.40→365.98 seconds, real-time income 78.89→78.86 credits/minute, productive
returns 11,149→11,133, and stress-matrix deaths 888→900. Its effect is local and
intentional. Safe Belt mean deposits visited/depleted rose 2.08/0.93→2.54/1.56;
Iron depletion fell 0.73→0.26 and Ember 0.87→0.44 because their larger deposits
are now partial-haul commitments. Ashfall's mean search increased 11.3→18.6
seconds, making its sparse-field promise measurable without producing a new
death-rate increase.

## Biome promises and adventurous entry

| Biome | Promise and mining character | Risk / comfortable ships | Return reason |
|---|---|---|---|
| Safe Belt | Dense quick-rock learning field; mostly static and small | Harmless; every ship | Fast ferrite, repeated depletion beats, social proximity |
| Crystal Reach | First valuable collection ring; 40% moving deposits | Starter is adventurous; shielded scouts comfortable | Early rare-resource variety and first motion pressure |
| Ember Expanse | Hot drill commitment; 60% medium/dense deposits | Radiation-2 ships comfortable | Cindergrain, Heliorite, Fluxstone |
| Iron Frontier | Dense industrial hauling; 45% large deposits | Radiation-3 haulers; weaker drills inefficient | Densite, Cobaltine, Magnetite |
| Ion Bloom | High-value moving field; 65% orbital deposits | Fast/ranged radiation-3 ships | Duskglass, Gravite, Tidequartz |
| Ashfall Verge | Sparsest, most resistant outer commitment | Deep miners and barges | Heliorite/Flux/Magnetar mixture |
| Verdigris Shoals | Even static/orbital collection expedition | Outer-ring haulers and surveyors | Cobalt, frost, and tide crossover |
| Eventide Halo | Longest mixed rare-resource hunt; 50% orbital | Radiation 4; Void Lance comfortable, resistance-3 ships adventurous | Umbra, Starseed, Duskglass, Gravite |

The middle outer rings intentionally remain radiation 3 and are differentiated
by travel commitment and family mix. Eventide's increase to 4 restores the
distance/radiation gradient without a hard gate: radiation-3 ships can take a
small or costly haul and escape, while Void Lance converts its otherwise idle
resistance point into a comfortable route. The 1.5 Eventide damage is a
deliberate bend from a monotonically rising damage curve: the 63,000 GU route
already supplies commitment, while the lower rate creates time to locate one
deposit. No safe pockets or route compression were added.

## Second-pass career progression and ship relevance

The following thirty 40-expedition careers per policy preserve the second-pass
evidence that led to the third-pass corrections at the start of this report.
They are an audit trail, not the current progression result:

- Progression buys Kestrel on expedition 3, Horizon on 7, Foundry on 13, Ion
  Runner around 19–20, and Ember Bore around 31–32 in 80% of careers. Its median
  is six collected ships, ten discoveries, 9,423 lifetime credits, 2.13-minute
  flights, and 25.2 station trips/hour.
- Cautious careers slow to 8.35-minute flights and 7.0 trips/hour as heavy ships
  enter use. Citadel takes 22% of their trips, Ember Bore 21%, Foundry 16%, and
  no one ship crosses one quarter. Median lifetime income is 23,051 credits and
  median collection reaches seven ships.
- Greedy and opportunist pilots now decline unlocked ships that do not improve
  their strategy, save for Foundry (median expedition 30), then pursue Freight.
  Previously they spent on unused scouts and remained permanently in the
  starter. By expedition 40, opportunist careers reach nine median discoveries
  and 13,202 lifetime credits.
- Explorer splits flights among starter (26%), Kestrel (41%), and Ion Runner
  (33%). Selective shifts among starter, Horizon, Foundry, Ember Bore, and
  eventually Ember Cutter. These different purchase/use patterns are the
  strongest evidence that the roster is horizontal rather than converging on
  one universal ship.
- Early-versus-late ten-expedition income shows strategy evolution rather than
  universal stat inflation. Progression remains essentially flat at
  100.9→101.0 credits/minute while buying breadth; cautious stays near
  65.4→67.3 (0.92× median per-career ratio) while flights lengthen; selective
  rises 26.2→44.3 (1.74×). Explorer
  and opportunist rise sharply from deliberately poor starter-era deep probes
  to 51.1 and 184.8 credits/minute respectively. These are policy trajectories,
  not promises that every player converges on the opportunist rate.
- Reckless is an intentional failure probe: it loses every expedition but the
  unlimited starter insurance always recovers the ship, proving the career
  cannot softlock. It is not a target player forecast.

No normal goal-directed policy died in this 8,400-expedition career set, so the
one-time insurance economy still needs deliberate human risk playtesting. The
matrix reports cargo/value lost on death, while ship audits expose insurance
cost and recovery condition for every definition. Absence of normal-policy
deaths is evidence that policy margins are conservative, not that insurance is
irrelevant.

## Paired sensitivity and empirical ship niches

Sensitivity mode perturbs one axis while replaying identical deterministic
ship/biome/policy seeds. A three-seed full-roster screen (1,680 outcomes per
variant) is intentionally a hotspot finder rather than final tail evidence:

- Ship speed is the strongest time lever. ±10% speed changes mean real-time
  income by -8.5%/+10.2% and mean expedition duration by +9.3%/-7.3%.
  This agrees with the human “ship feels slow” report, but the current branch
  already contains a 9–19% roster-wide speed increase and needs a presentation
  retest before another global increase.
- Cargo is the strongest economy lever. ±20% capacity changes mean income by
  -15.0%/+15.2% and mining time by -19.3%/+18.9%, while total expedition time
  moves less than 1.2%. Travel still dominates the all-route stress matrix, so
  capacity mostly determines how much value survives each fixed journey.
- ±10% mining speed changes global income only -1.6%/+1.6%, even though mining
  time changes +10.1%/-8.3%. Mining/drill identity matters strongly on the
  selected deposit, but global economics can hide it behind travel and holds.
- ±20% drain and regeneration each move global income less than 0.6%.
  Drain +20% nevertheless adds 0.46 seconds mean stationary wait, 0.67 seconds
  total locked recovery, and 0.18 stalls per outcome. Energy is a local
  commitment/feel lever, not a safe broad economy knob.
- ±15% radiation changes income by +2.4%/-1.9% and productive-return rate by
  +0.9/-1.7 percentage points in this small screen. The global death delta is
  below 0.3 points; focused underprepared routes remain the correct validation
  rather than another blanket radiation adjustment.

The 30-seed empirical niche audit compares all ships in the same 56
biome/policy cells. It counts income, arrival, first-reward, and reach wins and
only emits a strict dominance warning when another ship matches every measured
axis. Before the final Citadel correction, Citadel won income in 48/56 cells
and was within 5% of best in 52; Ion Runner won fastest arrival in all 56 and
first reward in 55. No ship strictly dominated another once speed/reward/reach
were included, but Citadel's economy concentration still violated the spirit
of horizontal choice.

At that earlier stage, the matched Citadel identity hypothesis reduced its
hold 185→130, mining speed 3.6→3.2, and drain 3→4 while retaining speed 95,
290 hull, and resistance 3.
Across the same 1,680 Citadel scenarios, mean income falls 180.35→133.86
credits/minute, productive returns hold at 94.3→94.4%, and deaths change 25→24.
Income wins redistribute from Citadel/Freight/Void 48/5/3 to 29/24/3: Freight
owns Safe, Crystal, and Ember hauling; Citadel owns the patient outer-ring
bulwark case; Void retains its fast Eventide cases. This is an identity
correction, not a generic nerf to every expedition.

That pass's full 16,800-outcome matrix confirmed the containment: mean duration
moves only 365.98→364.18 seconds, productive returns 11,133→11,135, and deaths
900→899. Mean income falls 78.86→74.21 credits/minute because the previous
Citadel was genuinely overpaying, not because more runs fail. Among runs that
mine, stationary wait moves 0.90→1.05 seconds and stall incidence
9.4%→9.0%; the restored drain creates a longer Citadel tail without broad
energy downtime.

## Shared-asteroid contention

The new contention lab runs one, two, and four identical miners plus every
mixed two-ship pair against every authored asteroid template. It calls the
production atomic mining step on one shared finite HP pool and shuffles
same-tick miner order deterministically to sample the live server's unspecified
session-map iteration order. Across 1,000 seeds per matchup:

- Four identical miners split every sampled deposit evenly: maximum cargo
  Gini is zero and no miner receives zero cargo. Where both solo and group
  cases can fit the whole deposit, mean four-miner parallel efficiency is 97.7%
  and p10 is 95.8%. There is no scheduler-starvation signal in current content.
- One Citadel now fills at 130 CU after 110.1 seconds and leaves 50 HP; two
  Citadels finish the 180 HP body in 68.8 seconds and four finish in 24.7.
  Splitting the work keeps each battery out of the solo commitment's lock
  cycles and restores a final depletion beat. That creates a useful multiplayer
  cooperation benefit without changing the energy rule.
- Four Prospector holds total 160 CU and therefore stop with 20 HP left on a
  180 HP dense asteroid; Kestrel, Horizon, and Ion groups are also collectively
  capacity-limited. Foundry, Freight, Citadel, Ember Bore/Cutter, and Void
  Lance groups can deplete it. Large bodies therefore remain shared-world
  commitments rather than guaranteed solo set pieces.
- No mixed pair produces a zero-reward participant. Maximum top-miner p90
  share is 85% and maximum cargo Gini is 0.344. The largest deviations from
  raw resistance-adjusted rate share occur when the faster drill fills its
  small hold, after which the large-hold partner finishes the body. That is a
  ship-role interaction, not same-tick order bias.
- Forty-seven of 225 mixed pairs cannot deplete the 180 HP body because their
  combined authored holds are smaller than it. The HP persists; production
  discards no rolled cargo. Expedition reports now distinguish actual cargo
  waste (zero under the accepted one-HP/one-cargo rule) from deposit HP left
  when a hold fills.

This lab validates simultaneous same-asteroid extraction scaling and share
behavior. The separate crowd mode models complete policies against one
persistent field under serialized departures; neither mode models social
coordination or fully concurrent travel and target selection.

## Station turnaround fidelity and GDC conflict

Career experiments now carry current production hull state between
expeditions. Docking fills energy immediately, while hull repairs at the
authored per-second rate during `-station-service`. The policy sells, purchases,
and prepares its next ship at arrival, then spends the declared turnaround on
that hull. Reports record starting, return, prepared-ship, and post-service
hull, so a short-turnaround hypothesis can no longer receive a hidden full
repair. All 8,400 final default-service expeditions departed at 100% hull and
had a fully repaired prepared ship; the zero-service regression test produces
and reports partial-hull departures instead.

This uncovered a design/implementation conflict. Production owns one live
miner entity per account and keeps its absolute hull value when the player
selects a different hangar definition, clamping only if the new maximum is
lower. A fully repaired 65 HP Kestrel selected into a 78 HP Horizon therefore
has 65/78 HP until it waits at the station. More seriously, damage on an
insured recovered ship can carry into another selected ship. The GDC describes
permanently collected individual ships and specifically says the recovered
ship has low hull and energy, which implies another docked ship should not
inherit that damage.

The simulator mirrors production and flags the conflict; it does not invent
per-ship condition storage. A complete fix needs per-owned-ship hull/energy
state with persistence and recovery semantics, or an explicit designer ruling
that hull condition belongs to the account entity. Treating every selection as
fully repaired would enable switch-away/switch-back recovery and contradict
the insured-ship rule, so that shortcut is not recommended.

## Comparable-game principles

- Far Mining's official description says the ship automatically fires at nearby
  asteroids while the player stays close, then advances through a large
  technology tree in a deliberately short 2.5–3 hour game. Its useful lesson
  is low-friction continuity: movement/positioning stays active while rewards
  and upgrades arrive steadily. Spaceminer should preserve mining intent while
  in range, make range and pauses unmistakable, and keep ship-changing cadence;
  it should not copy auto-targeting, unlimited cargo, a vertical tech tree, or
  removal of death. Those would erase its expedition decisions and
  shared-world identity. This is an inference from the official feature
  description and player reports, not a copy of its numbers.
  [Far Mining store page](https://store.steampowered.com/app/4685070/Far_Mining/)
  [Far Mining Steam reviews](https://steamcommunity.com/app/4685070/reviews/?browsefilter=toprated)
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

The simulator still models direct paths and competent execution. Mechanical
timing is a lower bound; learned/new decision profiles are declared assumptions,
not player measurements. It now restricts decisions to actually visible
asteroids and reports search, decision time, reward gaps, active-mining dry
spells, stationary versus moving recovery, cargo loss, insurance outcomes, and
30-seed tails. The lab isolates resistance, duty cycle, hold pressure, and
family/size value over 1,000 deterministic seeds.

Remaining gaps are human: whether an asteroid is visually recognized after it
is network-visible, target/input errors, selling interaction time, perceived
speed and scale, multiplayer influence, and the emotional effect of hull and
insurance risk. Career policies are goal-directed probes, not a forecast of the
player population. Crowd mode now runs full policies against one persistent
field, but serializes complete expeditions; contention mode isolates
simultaneous same-asteroid extraction. Neither predicts concurrent travel,
target selection, or social coordination in a live population.

Default career station service (15 seconds) exceeds every authored full-repair
duration (maximum 10 seconds), and short-turnaround experiments now carry hull
and repair forward. Current production's account-entity hull behavior across
ship selection remains the explicit GDC conflict described above.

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
