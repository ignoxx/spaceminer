# Spaceminer

Spaceminer is an implementation-complete non-Steam MVP of a persistent online
space-mining world. It provides server, connected client, offline showcase,
simulation, bot, and connected-render benchmark entry points. Steam partner
configuration and live Steam playtesting remain release-owner work outside
this MVP tranche.

The authored MVP includes 10 ships reusing four presentation designs, 15
asteroid families, 20 resources, 20 achievements, insurance and recovery, and
contextual station/safe/deep ambient audio. See [docs/mvp-status.md](docs/mvp-status.md)
for the scope-to-evidence checklist.

## Requirements

- Go 1.24 or newer.
- The platform dependencies listed in the
  [Ebitengine installation guide](https://ebitengine.org/en/documents/install.html)
  when building the graphical client or showcase on Linux or BSD.

## Build

From a clean checkout, download dependencies and build the entry points:

```sh
make download
make build
```

## Run

```sh
make run-server
make run-client
make run-two-clients
make run-two-clients-macos
make run-showcase
make run-bot
make load-test
```

The server runs a local DevAuth endpoint until interrupted with Ctrl-C. The
client connects to its selected WebSocket address, passes the compatibility
gate, authenticates as the selected local development identity, and waits for public
content plus the authoritative world snapshot before opening its window. The
showcase is always offline:
it performs no networking or authentication and uses the same presentation
renderer as the client. Its DebugUI panel selects every authored ship, ship
palette variation, mineable asteroid silhouette, biome, FTL state, mining
strength, depletion stage, and presentation cue. The catalogue is loaded from
`content/src/` by default, so the lab and connected client do not maintain
separate ship or palette fixtures.

Client images, fonts, shaders, and audio belong under `assets/`. Missing
required files are reported on startup; the current scene deliberately renders
clear programmatic placeholders so unfinished art never prevents visual work.

Useful options:

```sh
make run-client CLIENT_ARGS="-server ws://127.0.0.1:8080"
make run-two-clients
make run-client CLIENT_ARGS="-identity another-player -window-width 640 -window-height 720 -window-x 640 -window-y 0"
make run-showcase SHOWCASE_ARGS="-assets assets"
make run-showcase SHOWCASE_ARGS="-assets assets -content content/src"
make run-bot BOT_ARGS="-server ws://127.0.0.1:8080 -metrics http://127.0.0.1:8081/debug/load-metrics -clients 100 -duration 15s"
make run-server SERVER_ARGS="-listen 127.0.0.1:8080 -metrics-listen 127.0.0.1:8081 -compatibility-version 17 -shutdown-timeout 5s"
```

The ordinary development client targets load `./assets` automatically. Use
`CLIENT_ASSETS=/path/to/assets` to select a different loose bundle.

On macOS, `make run-two-clients-macos` builds the current development client,
wraps it in two temporary minimal application bundles, and launches both through
LaunchServices as separately addressable applications. The bundles use stable
development bundle identifiers, names, identities, window titles, and
side-by-side positions. Stop the target with Ctrl-C to quit both applications
and remove the temporary bundles. Extra client flags are forwarded in the same
way as the existing targets, for example:

```sh
make run-two-clients-macos CLIENT_ARGS="-server ws://127.0.0.1:8080 -assets assets"
```

This target is development-only and exits with a clear error on non-macOS
hosts. It does not alter the ordinary `run-client` or `run-two-clients` paths.

`make load-test` starts a fresh local server, runs 100 independent DevAuth bots
in one concentrated destination-movement scenario, and writes one JSON result to
standard output. Override the bounded run with, for example,
`make load-test LOAD_ARGS="-duration 30s"`. The command exits non-zero when
connections, protocol traffic, liveness, or full colocated replication fail.
Server telemetry is served separately from the game connection and defaults to
the loopback-only address `127.0.0.1:8081`.

## Validate

```sh
make validate
```

Production Windows/Steam packaging, Linux single-host startup, live balance
updates, backup/restore verification, and release smoke are documented in
[`docs/release.md`](docs/release.md).
