#!/usr/bin/env sh
set -eu

repo=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
out=${1:-"$repo/dist/linux-server"}
case "$out" in /*) ;; *) out="$repo/$out" ;; esac
case "$out" in /|"$repo") echo "refusing unsafe output directory: $out" >&2; exit 1 ;; esac

rm -rf "$out"
mkdir -p "$out/content" "$out/content-assets" "$out/data"
GOCACHE=${GOCACHE:-/tmp/spaceminer-go-cache} GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags='-s -w' -o "$out/spaceminer-server" ./cmd/server
cp -R content/src/. "$out/content/"
cp -R content/assets/. "$out/content-assets/"

STEAM_WEB_API_PUBLISHER_KEY=preflight-not-a-real-key \
  GOCACHE=${GOCACHE:-/tmp/spaceminer-go-cache} go run ./cmd/server \
  -preflight -production -auth steam -steam-app-id 480 \
  -steam-web-api-identity spaceminer-production -metrics-listen '' \
  -content "$out/content" -content-assets "$out/content-assets" \
  -content-reload=false -database "$out/data/preflight.db"
rm -f "$out/data/preflight.db" "$out/data/preflight.db-wal" "$out/data/preflight.db-shm"

echo "built $out/spaceminer-server"
