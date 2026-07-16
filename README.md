# Spaceminer

Spaceminer is currently a bootable game foundation. It provides four entry
points while gameplay systems and authored art are still under construction.

## Requirements

- Go 1.24 or newer.
- The platform dependencies listed in the
  [Ebitengine installation guide](https://ebitengine.org/en/documents/install.html)
  when building the graphical client or showcase on Linux or BSD.

## Build

From a clean checkout, download dependencies and build all four entry points:

```sh
make download
make build
```

## Run

```sh
make run-server
make run-client
make run-two-clients
make run-showcase
make run-bot
make load-test
make network-test NETWORK_PROFILE=good_broadband
```

The server runs a local DevAuth endpoint until interrupted with Ctrl-C. The
client connects to its selected WebSocket address, passes the compatibility
gate, authenticates as the selected local development identity, and waits for public
content plus the authoritative world snapshot before opening its window. The
showcase is always offline:
it performs no networking or authentication and uses the same presentation
renderer as the client.

Client images, fonts, shaders, and audio belong under `assets/`. Missing
required files are reported on startup; the current scene deliberately renders
clear programmatic placeholders so unfinished art never prevents visual work.

Useful options:

```sh
make run-client CLIENT_ARGS="-server ws://127.0.0.1:8080 -assets assets"
make run-two-clients
make run-client CLIENT_ARGS="-identity another-player -window-width 640 -window-height 720 -window-x 640 -window-y 0"
make run-client CLIENT_ARGS="-capture-dir dev-captures/test-run -capture-interval 5s"
make run-showcase SHOWCASE_ARGS="-assets assets"
make run-bot BOT_ARGS="-server ws://127.0.0.1:8080 -metrics http://127.0.0.1:8081/debug/load-metrics -clients 100 -duration 15s"
make run-server SERVER_ARGS="-listen 127.0.0.1:8080 -metrics-listen 127.0.0.1:8081 -compatibility-version 1 -shutdown-timeout 5s"
```

`make load-test` starts a fresh local server, runs 100 independent DevAuth bots
in one concentrated destination-movement scenario, and writes one JSON result to
standard output. Override the bounded run with, for example,
`make load-test LOAD_ARGS="-duration 30s"`. The command exits non-zero when
connections, protocol traffic, liveness, or full colocated replication fail.
Server telemetry is served separately from the game connection and defaults to
the loopback-only address `127.0.0.1:8081`.

Linux adverse-network testing uses an isolated network namespace and symmetric
`tc netem` profiles for latency, jitter, loss, bandwidth, and a bounded outage.
See [`docs/adverse-network-testing.md`](docs/adverse-network-testing.md) for the
profile matrix, local and private-staging commands, assertions, and human visual
testing limitations.

Development clients can optionally write sparse full-screen PNG checkpoints and
a compact `timeline.jsonl` containing actions, state changes, and movement
correction anomalies. See
[`docs/development-capture.md`](docs/development-capture.md). The capture flags
and writer are excluded from builds made with the `production` tag.

## Validate

```sh
make validate
```

Production Windows/Steam packaging, Linux single-host startup, live balance
updates, backup/restore verification, and release smoke are documented in
[`docs/release.md`](docs/release.md).
