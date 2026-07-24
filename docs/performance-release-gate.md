# 100-player performance release gate

This gate is evidence, not a promise inferred from unit tests. A release candidate passes only when every command below succeeds and a human records the loaded-client observations. The bot and desktop client use the production binary WebSocket/Protobuf path. The connected benchmark refuses showcase fixtures and counts player ships only from authoritative interest messages.

## Reference desktop and scene

The provisional reference desktop is a `MacBookPro18,4` with an Apple M1 Max (10 CPU cores, 24 GPU cores), 32 GB memory, and macOS 26.5.1 (25F80). The reference render target is the ADR-defined 2560 by 1440 canvas at 120 FPS. The representative scene is one connected observer with at least 100 colocated authoritative player ships, the materialized station/biome asteroid field, active mining/chat traffic, the expedition HUD, minimap, and production asset/effect paths. This machine selection is provisional pending [the human decision in issue #60](https://github.com/ignoxx/spaceminer/issues/60); benchmark JSON records the runtime and architecture on every run.

The CPU frame-work budget is 8.33 ms at p95. The report separately records p50/p95/p99 update, draw, observed frame pacing, world draw, active-effects draw, UI draw, allocations/GC, and total versus drawn authoritative objects/player ships. Sampling begins only after at least 100 authoritative ships are drawn. Every measured frame must retain at least 100 ships, and at least one measured frame must draw an authoritative production mining effect; a single good ship-count frame cannot hide later culling or lost interest, while the effect distribution excludes frames with no active effect work. Observed pacing is deliberately reported but is not used as a headless pass criterion because window-compositor/display refresh can cap it independently of renderer work; the 120 Hz display pacing claim still requires the human observation below.

## Automated scenarios

Run from the repository root:

```sh
scripts/run-performance-gate.sh performance-results/candidate-name
```

The suite runs:

- `colocated_mvp_loop`: 100 players in one interest region while movement, targeting, mining, chat, safe logout, reconnect, selling, and progression responses are exercised.
- `spread_interest_transitions`: players travel in different directions far enough to force interest entry/leave traffic.
- `actor_network_stress`: high-overlap destinations exercise world mailbox and bounded session queues through the real protocol.
- `endurance_accumulation`: the same complete loop runs for five minutes by default to expose heap/object/queue accumulation. Set `PERF_ENDURANCE_DURATION` longer for a release candidate soak.

Each scenario starts a fresh server and database, so its latency reservoirs, maxima, overrun counts, queue peaks, persistence data, and memory baseline belong only to that scenario. Each scenario JSON contains RTT and jitter p50/p95/p99, per-client and aggregate traffic, behavior commands and accepted observations, replication/interest transitions, world tick and complete world-mailbox p50/p95/p99, aggregate and maximum per-session outbound queue pressure, persistence p50/p95/p99, authoritative object counts, heap/alloc/GC data, and per-client errors. Per-scenario final server snapshots and logs remain beside the reports.

The automated release budgets are explicit and deliberately conservative relative to the measured M1 Max baseline: zero world-tick overruns, world-tick p99 at or below the 100 ms fixed-tick interval, RTT p95/p99 at or below 250/500 ms, no essential drops, and maximum per-session queue depth strictly below the 512-message bound. The endurance scenario additionally permits at most 64 MiB retained heap growth and 200,000 retained heap objects from its fresh-server baseline. These are provisional engineering budgets, not hidden gameplay claims; revise them only with recorded reference-machine evidence. The 512-message queue remains enough for two complete 100-player mining start/stop bursts plus headroom, while a client that reaches the bound or cannot drain within the existing five-second write timeout fails the gate.

Use `PERF_CLIENTS`, `PERF_SCENARIO_DURATION`, `PERF_ENDURANCE_DURATION`, `PERF_LISTEN`, and `PERF_METRICS_LISTEN` only to select an explicit test environment. A release result must retain 100 clients and document any duration differing from the defaults.

## Real-client playtest under load

Keep the colocated bot process running and use the ordinary connected client, not the showcase:

```sh
go run ./cmd/client -server ws://127.0.0.1:18080 -assets ./assets -identity human-performance-observer -window-width 2560 -window-height 1440
```

Record tester, date, exact commit, hardware/OS/display refresh, report directory, and pass/fail notes for every item:

1. Player-centered camera remains correct while travelling across multiple authored biomes/fields; world-to-screen clicks continue to reach the intended location after movement.
2. World and minimap clicks, saved destinations, and autopilot start/interruption behave correctly.
3. Dock, station workspace, expedition departure, return, and summary transitions remain stable.
4. Movement feel and authoritative corrections do not hitch or jump; note delayed or lost actions.
5. Frame pacing remains visually even while 100 relevant ships, asteroids, mining effects, notifications, chat, and audio cues are active.
6. HUD, chat, minimap, world map, profiles, and station UI do not flicker, swallow world input, or display fixture values.
7. Effects and audio remain representative and synchronized; missing assets stay explicit rather than invisible.

The repository does not claim these human observations have occurred merely because automation passed. Add the completed checklist as a Markdown file beside the candidate JSON reports (or attach it to [the tracked human playtest in issue #61](https://github.com/ignoxx/spaceminer/issues/61)) and document every limitation. The release gate remains failed when the checklist is absent.
