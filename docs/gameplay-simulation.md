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
value; effective resistance rate; return reason; and per-asteroid depletion and
abandonment. Current production extraction guarantees one cargo unit per HP,
so hit rate is 100%, miss fields remain zero, and full holds waste zero cargo:
unmined HP remains on the asteroid.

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

Return reasons distinguish a policy's cargo target, a genuinely full hold, and
a radiation-margin turn. Return quality is a compact evidence label:
`safe`, `narrow` (three seconds or less of simulated radiation margin),
`too_early` (returned empty), `destroyed`, or `timed_out`. These labels describe
the simulated outcome; they do not prescribe how a human pilot should play.

Use `-radiation-scale` and `-mining-speed-scale` for explicit balance
hypotheses without editing authored content. Both default to `1`, which always
means the exact current game values; reports used as a baseline must retain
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
income; and early-versus-late ten-expedition credits/minute with a growth ratio.

The default 15-second station service exceeds every authored full-hull repair
duration (maximum 10 seconds), so default careers correctly begin repaired.
Experiments with a shorter `-station-service` still reset hull between runs and
therefore do not model partially repaired departures.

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
network delay, or mistakes beyond policy and selected pilot timing. Its time
remains a lower bound or an explicit timing hypothesis, not a forecast of
human fun. Reward gaps, search, decision density, risk, and progression rhythm
are playtest-triage proxies, not a numeric fun score.
