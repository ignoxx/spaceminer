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
make run-sim SIM_ARGS="-mode career -expeditions 40 -policy all"
```

Use `-format json` for complete per-expedition evidence suitable for later
comparison. Runs are deterministic for the same content, seed, virtual step,
and flags.

JSON outcomes include outbound and return travel separately; first-resource
time; extraction attempts, hits, misses, and longest miss streak; HP removed;
energy spent and stall counts; cargo fill; return reason; and per-asteroid HP,
resistance, effective mining speed, mining/recovery time, cargo units, credit
value, depletion, and abandonment. Reports include the modeled station-service
time in total expedition duration and `credits_per_real_minute`, while retaining
the raw spaceflight duration separately. Current production extraction
guarantees one cargo unit per HP, so hit rate is 100% and miss fields remain
zero until an explicit design decision changes that rule. Full holds do not
waste cargo under that atomic rule: unmined HP remains on the asteroid.

Return reasons distinguish a policy's cargo target, a genuinely full hold, and
a radiation-margin turn. Return quality is a compact evidence label:
`safe`, `narrow` (three seconds or less of simulated radiation margin),
`too_early` (returned empty), `destroyed`, or `timed_out`. These labels describe
the simulated outcome; they do not prescribe how a human pilot should play.

Use `-radiation-scale` and `-mining-speed-scale` for explicit balance
hypotheses without editing authored content. Both default to `1`, which always
means the exact current game values; reports used as a baseline must retain
those defaults.

Career mode keeps one procedural world for the whole campaign. Asteroid hull
and depletion timers survive station visits, the virtual clock advances during
station service, and reports distinguish expedition time from total wall-clock
time. This prevents repeated runs from receiving a freshly populated belt and
makes nearby-resource exhaustion visible in progression results. Adjust the
modeled sell/refit delay with `-station-service` (default `15s`).

Career JSON also records the first expedition and wall-clock minute when each
ship became unlocked, affordable, and purchased, plus cargo capacity/value,
return reason, station trips per hour, and average expedition duration.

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
policies still model the travel required to reach those regions. It does not
model hesitation, UI operation time, social behavior, rendering, audio,
network delay, or player mistakes beyond the selected policy. Its timing is
therefore best read as a mechanical lower bound plus an internally consistent
comparison between content choices. Fast safe-belt runs are a real lower-bound
signal; depletion persistence and station service determine whether repeating
them remains an effective long-term strategy.
