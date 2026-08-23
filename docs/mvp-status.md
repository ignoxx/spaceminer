# MVP status

This checklist maps the accepted MVP scope in `GDC/08_MVP_and_Roadmap.md` to
implementation and verification evidence. Steam-owner work is explicitly
deferred per the completion objective; the existing Steam authentication code
and fail-closed release boundaries remain in place.

The authored MVP tranche currently contains 10 meaningful ship definitions
using four reusable visual designs, 15 asteroid families, 20 resources, and 20
achievements. Compatibility version 18 covers the insurance, death/recovery,
expanded authored content, and per-biome field-generation protocol. The asset bundle contains original
generated Ogg cues for mining, discovery, cargo-full, achievement, selling,
and ship selection plus station, safe-space, and deep-space ambient loops.

| Requirement | Implementation | Verification |
| --- | --- | --- |
| Shared world, station, radial biomes, radiation | `internal/server/application.go`, `internal/worldcells/`, authored `content/src/public/world/` and `biomes/` | server lifecycle/expedition tests; simulator matrix |
| Fog of war, saved destinations, autopilot, minimap/world map | `internal/exploration/`, server coordinate commands, `internal/presentation/ebitenapp/world_overlays.go` and map input | exploration/map tests; connected-client inspection |
| Procedural static/orbital asteroid fields and respawn | `internal/worldcells/`, `internal/mining/`, authored biome density/template weights | world-cell/mining tests; simulator field lab and matrix |
| Mining laser, resistance, energy, cargo, hidden loot | `internal/mining/`, `internal/server/mining.go`, server-only loot tables | mining/server tests; connected-client inspection |
| Hangar, horizontal ships, authored insurance, ship loss/recovery | `internal/progression/`, `internal/server/`, protocol station/death/insurance messages, authored `ships/` | progression/insurance tests; station/death inspection |
| Credits, lifetime score, collections, achievements, statistics | `internal/progression/`, `internal/persistence/`, station and expedition summary UI | SQLite/persistence tests; simulator careers |
| Shared presence, global chat, profiles, nearby leaderboards | chat actor, social queries, HUD/station panels | chat/social tests; load-test behavior counters |
| Clean HUD, expedition summary, accessible settings and controls | `internal/presentation/ebitenapp/`, including shared `ui_components.go`, `ui_scroll.go`, and mutually-exclusive modal routing | presentation tests; connected-client screenshots in `/private/tmp/spaceminer-polish-*.png` |
| Visual reuse with readable ship/asteroid variants and placeholders | authored visual variations, asteroid palettes, loose assets, fallback renderer | content validation warnings; showcase inspection |
| Original feedback and contextual ambient audio | `assets/audio/`, asset runtime audio lifecycle | decode tests; showcase/runtime audio inspection |
| Non-Steam release and performance gates | `scripts/`, `docs/release.md`, `docs/performance-release-gate.md` | release smoke; full performance gate; manual connected-client checklist remains an explicit sign-off |

Out of scope for this MVP: combat, NPC missions/dialogue, crafting,
player-to-player trading, guilds, skill trees, housing, factories, and drones.

## Automated release evidence

The final validation run on 2026-08-02 passed the release smoke checks and the
unshortened `scripts/run-performance-gate.sh` (100 clients, three 30-second
scenarios, and 5-minute endurance). Performance evidence is retained at
`/private/tmp/spaceminer-performance-final-polish` for this agent session: the
connected renderer recorded 7.813 ms p95 frame work, 101/101 visible player
ships, and active mining effects on 491 measured frames. All four load
scenarios passed with zero essential/state-message drops and zero world-tick
overruns; endurance completed for 300.040 seconds with 100/100 clients,
20/20 reconnect and recovery observations, five accepted sales, and five
correlated progression transitions. The earlier full `make validate` run
remains recorded in the preceding release evidence; the final source build,
vet pass, and all non-GUI tests were repeated after this polish commit.

The simulator matrix (`30` runs) and career policy run (`40` expeditions)
also passed. Release smoke intentionally reports the missing authored raster
references listed by content validation; those paths use the explicit client
placeholder renderer. A human connected-client/showcase inspection of raster
visuals, audio playback, accessibility, and Steam partner login remains an
explicit release-owner sign-off and is not claimed by this headless run.

The latest connected-client polish pass also verified that map overlays use a
quiet explored-area treatment, modal surfaces do not stack over the station
workspace, and journal achievement/title labels fit their rows across scroll
positions. The journal retains a recent-progress log for missed transient
awards; final proof captures are kept in `/private/tmp/spaceminer-polish-*.png`.
