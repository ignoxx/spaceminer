# Spaceminer

A persistent online 2D space-mining game built in **Go** with **Ebitengine**, an authoritative server, WebSocket + Protobuf networking, and a custom sci-fi UI.

Explore procedurally charted sectors, mine 15 asteroid families for 20 resources, haul cargo back to Central Station, unlock and insure 10 ships, and chart your personal fog-of-war map across biomes.

![Spaceminer flight](docs/screenshots/flight.png)

<p align="center">
  <img src="docs/screenshots/mining.png" alt="Asteroid targeting and mining HUD" width="49%" />
  &nbsp;
  <img src="docs/screenshots/station.png" alt="Central Station hangar" width="49%" />
</p>
<p align="center">
  <img src="docs/screenshots/map.png" alt="Personal exploration map" width="72%" />
</p>

## Highlights

- **Authoritative multiplayer server:** Real-time WebSocket + Protobuf replication, spatial interest management, reconnect recovery, and a 100-bot load harness (`make load-test`).
- **Ebitengine 2D client:** Smooth ship flight with engine trails, nebula biome backgrounds, normal-mapped asteroid & station sprites, contextual ambient audio, and a scalable HUD.
- **Progression & world:** 10 ships across 4 visual classes, 15 asteroid families, 20 resources, 20 achievements, ship insurance & recovery, leaderboards, and a persistent personal exploration map.
- **Offline showcase & simulation:** Run the offline presentation showcase (`make run-showcase`) to inspect every ship, palette, asteroid, and biome without starting a server, plus an accelerated gameplay simulator (`cmd/sim`).

## Requirements

- **Go 1.24+**
- On Linux/BSD, the [Ebitengine system dependencies](https://ebitengine.org/en/documents/install.html) for the graphical client/showcase.

## Quick Start

```sh
make download
make build
```

Run the local server and client in two terminals:

```sh
# Terminal 1 — authoritative server (DevAuth on 127.0.0.1:8080)
make run-server

# Terminal 2 — Ebitengine client
make run-client
```

Or launch the offline showcase without a server:

```sh
make run-showcase
```

### Other useful targets

```sh
make run-two-clients        # Launch two local clients side by side
make run-two-clients-macos  # macOS multi-client dev launcher
make load-test              # Spin up a server + 100 DevAuth bots
make validate               # Format, test, vet, and build everything
```

## Project Layout

- `cmd/server` — Authoritative game server & metrics endpoint
- `cmd/client` — Ebitengine graphical client
- `cmd/showcase` — Offline ship/asteroid/biome presentation showcase
- `cmd/bot` & `cmd/sim` — 100-client load harness and accelerated economy simulator
- `internal/` — Shared movement/ECS simulation, networking, content loading, and Ebitengine renderer/UI
- `proto/` — Protobuf wire schemas
- `content/` & `assets/` — Authored ships, asteroids, biomes, sprites, shaders, fonts, and audio
- `docs/` — Architecture Decision Records (`docs/adr/`), MVP checklist (`docs/mvp-status.md`), and release docs (`docs/release.md`)
