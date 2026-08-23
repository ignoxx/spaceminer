# Accelerated gameplay simulation

The maintained simulator runs expeditions and progression careers on a virtual
clock. It advances the authoritative 100 ms step without sleeping, so minutes
or hours of game time complete as quickly as the CPU permits.

It loads the same TOML content and hidden loot tables as the server and reuses
the production movement, deterministic world-cell generation, mining, energy,
cargo, progression, radiation, and insurance rules. The simulator owns only
player-policy decisions and orchestration around those rules.

## Commands

Run a compact matrix across every authored ship, biome, and playstyle:

```sh
make run-sim SIM_ARGS="-mode matrix -runs 30"
```

Restrict a matrix while iterating on one balance question:

```sh
make run-sim SIM_ARGS="-mode matrix -runs 200 -ship starter -biome crystal_reach -policy cautious,greedy,reckless"
```

Run full progression careers from the starter ship:

```sh
make run-sim SIM_ARGS="-mode career -runs 30 -expeditions 40 -policy all"
```

Run the isolated production-rule mining lab across every ship and asteroid
size/resistance pairing:

```sh
make run-sim SIM_ARGS="-mode lab -runs 200"
```

Measure one, two, and four identical miners plus every mixed ship pair on a
single shared asteroid:

```sh
make run-sim SIM_ARGS="-mode contention -runs 200"
```

Run crowded shared-universe careers. Several pilots alternate expeditions in
one persistent field with one shared clock, so shared depletion, respawn
pressure, and search-cost inflation under serialized departures are measured
against a solo reference group:

```sh
make run-sim SIM_ARGS="-mode crowd -runs 30 -expeditions 30 -policy opportunist,cautious -pilots 1,2,4,8"
```

Crowd reports compare group sizes on search seconds per expedition, asteroids
visited/depleted/abandoned, the share of visited deposits previously mined by
another pilot, income per minute, death rate, and biome reach. Per-policy and
per-departure-slot slices expose which playstyles suffer most from crowding
and whether departing first is a systematic advantage. Every group size
replays identical deterministic worlds, so group differences isolate pilot
count rather than world layout. It does not model concurrent travel or target
selection, and it does not model simultaneous same-rock extraction; use
contention mode for that fairness question. JSON output includes every
per-expedition observation.

Run paired one-axis perturbations around the exact current baseline. This
tests speed and mining at ±10%, mining range, cargo, and both energy axes at
±20%, and radiation at ±15% with the same scenarios and seeds:

```sh
make run-sim SIM_ARGS="-mode sensitivity -runs 30 -format json"
```

Run only the hypotheses relevant to the current decision when a high-seed
full sweep would waste iteration time:

```sh
make run-sim SIM_ARGS="-mode sensitivity -runs 30 -sensitivity-variant range_-20pct,range_+20pct -format json"
```

Use `-format json` for complete per-expedition evidence suitable for later
comparison. Runs are deterministic for the same content, seed, virtual step,
and flags.

JSON outcomes separate outbound, post-mining reposition, search, return,
mining, decision, stationary energy wait, and total energy-recovery time.
Search is an annotated subset of travel rather than extra elapsed time. They
also report target-biome reach time, hull on biome arrival and return, first visible
deposit and first resource; extraction attempts, hits, misses, longest miss
streak, reward intervals, longest no-reward gap, and active-mining dry spells;
HP removed; cargo extracted, returned, lost, and wasted; gross and returned
value; effective resistance rate; return reason; and per-asteroid starting and
ending HP, depletion, and abandonment. Current production extraction
guarantees one cargo unit per HP, so hit rate is 100%, miss fields remain zero,
and full holds waste zero cargo: unmined HP remains on the asteroid. Reports
separately count the asteroid HP left behind when a hold fills so capacity
pressure is visible without falsely labeling persistent shared-world value as
destroyed cargo. Target decisions also report visible option count, options at
least 75% efficient against resistance, selections with an alternative, and
nearest-alternative distance. They also report target distance at selection,
the share selected while already in mining range, and the number, duration,
and distance of subsequent approach legs. These fields make short-range
friction visible even when a policy's perfect automatic steering hides its
human input burden. The 75% “well matched” threshold is a declared
triage band, not an authored gate; every ship can still mine every asteroid.

Lab mode removes procedural travel, radiation, and policy contamination. Its
`full_depletion` case gives the deposit enough temporary capacity to finish;
its `authored_hold` case uses the real ship hold. This makes resistance
efficiency, ideal continuous time, actual duty-cycle time, energy stalls, and
whether the hold fills first directly comparable. A separate designer-only
family/size table samples production loot rolls and reports expected, p10,
median, and p90 asteroid values. Size never changes family odds.

Lab mode also samples the production world generator across the requested
number of deterministic seeds for every biome. It reports asteroids per cell
and client-visible neighborhood, static/orbital share, HP and resistance tails,
nearest-neighbor spacing, family/template shares, and expected deposit value.
This makes a biome definition auditable as generated gameplay rather than only
as TOML intent.

Contention mode calls the same atomic production mining step sequentially
against one shared asteroid. Because the live server iterates a Go session map
whose same-tick order is unspecified, the lab deterministically shuffles miner
order each tick. It reports depletion scaling, parallel efficiency, cargo-share
inequality, zero-reward and full-hold rates, and each ship's observed share
beside the share implied by its resistance-adjusted mining rate. This is an
isolated fairness/capacity experiment, not a complete multiplayer expedition.

Sensitivity mode runs the baseline and fourteen one-axis variants over identical
ship/biome/policy seeds. It reports global deltas, ship/biome/policy slices,
the twenty most changed scenario cells, ship niche/dominance warnings, and
range effects on target-approach time and initially-in-range selections.
These variants do not modify authored files. A large delta identifies fragile
tuning that needs focused simulation and play; it is not itself a tuning
recommendation.

Return reasons distinguish a policy's cargo target, a genuinely full hold, and
a radiation-margin turn. Return quality is a compact evidence label:
`safe`, `narrow` (three seconds or less of simulated radiation margin),
`too_early` (returned empty), `destroyed`, or `timed_out`. These labels describe
the simulated outcome; they do not prescribe how a human pilot should play.

Use `-radiation-scale`, `-mining-speed-scale`, and `-mining-range-scale` for
explicit balance hypotheses without editing authored content. All default to
`1`, which always means the exact current game values; reports used as a baseline must retain
those defaults.

Additional hypothesis controls are `-ship-speed-scale`, `-cargo-scale`,
`-energy-drain-scale`, and `-energy-regen-scale`. They apply to the same loaded
ship definitions used by production rules and appear in report parameters.
They are experiments, never hidden content changes.

`-pilot mechanical` is the zero-hesitation lower bound. `learned` adds 1.5s
departure, 0.6s target, 0.8s search-course, and 0.5s return decisions; `new`
adds 5s, 2s, 2.5s, and 1.5s respectively. These timings are explicit
hypotheses—not measurements of players—and are reported as decision time
instead of disguised as travel or mining.

Career mode runs `-runs` independent deterministic careers per policy and
summarizes distribution tails rather than presenting one favorable seed. Each
career keeps one procedural world for the whole campaign. Asteroid hull
and depletion timers survive station visits, the virtual clock advances during
station service, and reports distinguish expedition time from total wall-clock
time. This prevents repeated runs from receiving a freshly populated belt and
makes nearby-resource exhaustion visible in progression results. Adjust the
modeled sell/refit delay with `-station-service` (default `15s`).

Career JSON records the first expedition and wall-clock minute when each ship
became unlocked, affordable, and first purchased; at most one policy-valued
purchase per station visit; ship usage; biome attempt and death rates;
discovery curves; achievement acquisition; insurance recovery and ship loss;
station trips per hour; expedition-duration distributions; per-ship real-time
income; early-versus-late ten-expedition credits/minute with a growth ratio;
and starting, return, and post-station-service hull for every expedition.

The default 15-second station service exceeds every authored full-hull repair
duration (maximum 10 seconds), so default policy-selected departures begin
repaired. Career orchestration models selling, purchasing, and selection at
arrival, then gives the prepared ship the declared service duration. Shorter
`-station-service` experiments preserve the authoritative absolute hull value,
add repair at the prepared ship's authored per-second rate, and clamp that
value if policy selection changes to a lower-maximum hull. Selecting a larger
hull preserves the lower absolute value before repair because that is current
production behavior; this exposes a GDC conflict documented in the balance
report rather than silently inventing a simulator-only fleet condition rule.
Docking still fills energy immediately, matching production.

Matrix reports include an empirical ship-performance audit. For each ship it
counts income wins and cells within 5% of the best median income. A
`dominated_by` warning requires another ship to match or beat income,
productive-return rate, survival, biome reach, arrival time, and first-reward
performance in every selected biome/policy cell with a material advantage
somewhere. This is a triage warning, not proof that the ship lacks qualitative
human value.

Matrix and sensitivity reports also include a human-calibrated experience
audit. The current owner playtest establishes 120 GU/s as the minimum
comfortable authored speed and 250 GU as the minimum comfortable mining
range; 175 is labeled advanced, 210 fast, and 250 endgame-fast. Reports show
seconds per 1,000 GU, seconds to cross a 1,280-GU reference viewport, and
mining range as a share of a 720-GU reference viewport. These are explicit
guardrails from direct play, not values inferred from income. A warning means
an authored or scaled hypothesis crossed a known comfort floor even if its
economy remains competitive.

Independent matrix and career runs execute in parallel with `-workers`
(logical CPU count by default) while deterministic output order is preserved.

## Policies

- `cautious`: returns at 75% cargo or with twelve seconds of modeled radiation
  safety margin remaining.
- `greedy`: seeks large asteroids and stays until full cargo or a three-second
  safety margin.
- `explorer`: prefers orbital asteroids, returns at 85% cargo, and accepts an
  eight-second margin.
- `selective`: prefers nearby asteroids its drill can mine efficiently.
- `opportunist`: takes the nearest available asteroid and fills its cargo.
- `progression`: combines efficient target selection with career choices aimed
  at newly purchased ships and safely reachable biomes.
- `reckless`: seeks large asteroids, ignores radiation return margins, and only
  returns when cargo is full.

When energy reaches its authored lock threshold, cautious, explorer,
selective, opportunist, and progression pilots use a visible repositioning leg
as a recovery window when one exists. Greedy and reckless pilots remain on the
deposit and expose forced-wait behavior. Total recovery and stationary wait
remain separate, so movement does not make the interruption disappear from
the evidence.

Policies never inspect hidden loot probabilities when selecting an asteroid.
The probabilities are used only by the authoritative loot roll and reports.

## Interpretation

Reports retain raw timing and outcome distributions. The textual radiation
assessment uses provisional review bands:

- cautious death or no-return rates above 5% are `too aggressive`;
- non-cautious death rates from 5% through 35% are `meaningful risk`;
- death rates above 35% are `highly lethal`;
- harmless or resisted exposure is reported separately.

These labels are hypotheses for playtest triage, not accepted design. Human
play remains necessary for input feel, readability, tension, and satisfaction.

## Modeled limitations

The simulator follows direct travel paths and policy-driven target selection.
Policies re-evaluate radiation margin during travel and can abort an approach;
they do not blindly cross a no-return boundary while chasing a target.
Safe-belt policies begin with the same nearby-target choice available to a
human player instead of taking an artificial opening detour. Outer-biome
policies still model the travel required to reach those regions. Selection is
restricted to the server's authoritative 2,000 GU client-interest radius;
prefetched but undisclosed asteroids cannot influence a policy. When no target
is visible, deterministic local search legs remain inside the requested biome
and their cost is explicit.

The simulator does not model UI quality, social behavior, rendering, audio,
network delay, or mistakes beyond policy and selected pilot timing. The
reference viewport audit is only a unit conversion: it cannot see parallax,
screen-edge motion, engine trails, camera lookahead, scale, or other cues that
create perceived speed. Target approaches are perfectly steered by the bot;
the live client requires the player to judge range and issue movement and
mining commands. Approach time and leg counts therefore expose possible
friction but remain a lower bound on human effort. The
contention lab measures simultaneous extraction from one deposit, but does not
yet place several full expedition policies in one persistent field; it cannot
predict crowd-driven search or social coordination. Simulation time remains a
lower bound or an explicit timing hypothesis, not a forecast of human fun.
Reward gaps, search, decision density, risk, and progression rhythm are
playtest-triage proxies, not a numeric fun score.
