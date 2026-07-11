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
go mod download
go build ./cmd/server ./cmd/client ./cmd/showcase ./cmd/bot
```

## Run

```sh
go run ./cmd/server
go run ./cmd/client
go run ./cmd/showcase
go run ./cmd/bot
```

The server runs a local DevAuth endpoint until interrupted with Ctrl-C. The
client connects to its selected WebSocket address, passes the compatibility
gate, authenticates as the local development player, and waits for public
content plus the authoritative world snapshot before opening its window. The
showcase is always offline:
it performs no networking or authentication and uses the same presentation
renderer as the client.

Client images, fonts, shaders, and audio belong under `assets/`. Missing
required files are reported on startup; the current scene deliberately renders
clear programmatic placeholders so unfinished art never prevents visual work.

Useful options:

```sh
go run ./cmd/client -server ws://127.0.0.1:8080 -assets assets
go run ./cmd/showcase -assets assets
go run ./cmd/bot -server ws://127.0.0.1:8080
go run ./cmd/server -listen 127.0.0.1:8080 -compatibility-version 1 -shutdown-timeout 5s
```

## Validate

```sh
gofmt -w cmd internal
go test ./...
go vet ./...
go build ./cmd/server ./cmd/client ./cmd/showcase ./cmd/bot
```
