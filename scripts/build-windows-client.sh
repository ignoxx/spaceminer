#!/usr/bin/env sh
set -eu

repo=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
out=${1:-"$repo/dist/windows-client"}
bridge=${STEAM_BRIDGE_DLL:-}
steam_api=${STEAM_API64_DLL:-}
evidence=${STEAM_SDK_EVIDENCE:-}
test -f "$bridge" || { echo 'STEAM_BRIDGE_DLL must name the reviewed bridge built from release/steambridge' >&2; exit 1; }
test -f "$steam_api" || { echo 'STEAM_API64_DLL must name Steamworks redistributable_bin/win64/steam_api64.dll' >&2; exit 1; }
test -s "$evidence" || { echo 'STEAM_SDK_EVIDENCE must name steamworks-sdk-inputs.json from the pinned bridge build' >&2; exit 1; }
case "$out" in /*) ;; *) out="$repo/$out" ;; esac
case "$out" in /|"$repo") echo "refusing unsafe output directory: $out" >&2; exit 1 ;; esac

runtime=$(mktemp -d)
trap 'rm -rf "$runtime"' EXIT INT TERM
cp "$bridge" "$runtime/spaceminer_steam_bridge.dll"
cp "$steam_api" "$runtime/steam_api64.dll"
cp "$evidence" "$runtime/steamworks-sdk-inputs.json"

rm -rf "$out"
mkdir -p "$out/assets"
GOCACHE=${GOCACHE:-/tmp/spaceminer-go-cache} GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -tags production -trimpath -ldflags='-s -w' -o "$out/spaceminer.exe" ./cmd/client
cp "$runtime/spaceminer_steam_bridge.dll" "$out/spaceminer_steam_bridge.dll"
cp "$runtime/steam_api64.dll" "$out/steam_api64.dll"
cp "$runtime/steamworks-sdk-inputs.json" "$out/steamworks-sdk-inputs.json"
cp -R assets/. "$out/assets/"

echo "built $out/spaceminer.exe"
