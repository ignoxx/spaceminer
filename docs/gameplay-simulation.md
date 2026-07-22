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
make run-sim SIM_ARGS="-mode career -expeditions 20 -policy all"
```

Use `-format json` for complete per-expedition evidence suitable for later
comparison. Runs are deterministic for the same content, seed, virtual step,
and flags.

Use `-radiation-scale` and `-mining-speed-scale` for explicit balance
hypotheses without editing authored content. Both default to `1`, which always
means the exact current game values; reports used as a baseline must retain
those defaults.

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
It does not model hesitation, UI operation time, social behavior, rendering,
audio, network delay, or player mistakes beyond the selected policy. Its timing
is therefore best read as a mechanical lower bound plus an internally
consistent comparison between content choices.
