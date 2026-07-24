#!/usr/bin/env sh
set -eu

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
mkdir -p "$tmp/empty"
if scripts/verify-release.sh linux-server "$tmp/empty" >/dev/null 2>&1; then
  echo 'empty Linux release unexpectedly passed' >&2
  exit 1
fi
if scripts/verify-release.sh windows-client "$tmp/empty" >/dev/null 2>&1; then
  echo 'empty Windows release unexpectedly passed' >&2
  exit 1
fi

linux="$tmp/linux"
mkdir -p "$linux/content/public" "$linux/content/server" "$linux/content-assets"
printf server > "$linux/spaceminer-server"
chmod 700 "$linux/spaceminer-server"
printf 'compatibility_version = 12\n' > "$linux/content/public/content.toml"
printf '[entry]\n' > "$linux/content/server/loot.toml"
scripts/verify-release.sh linux-server "$linux" >/dev/null
rm "$linux/content/public/content.toml"
if scripts/verify-release.sh linux-server "$linux" >/dev/null 2>&1; then
  echo 'incomplete Linux release unexpectedly passed' >&2
  exit 1
fi

windows="$tmp/windows"
mkdir -p "$windows/assets/shaders"
printf exe > "$windows/spaceminer.exe"
printf bridge > "$windows/spaceminer_steam_bridge.dll"
printf steam > "$windows/steam_api64.dll"
printf shader > "$windows/assets/shaders/showcase.kage"
printf shader > "$windows/assets/shaders/space_background.kage"
if command -v sha256sum >/dev/null 2>&1; then
  bridge_hash=$(sha256sum "$windows/spaceminer_steam_bridge.dll" | awk '{print $1}')
  steam_hash=$(sha256sum "$windows/steam_api64.dll" | awk '{print $1}')
else
  bridge_hash=$(shasum -a 256 "$windows/spaceminer_steam_bridge.dll" | awk '{print $1}')
  steam_hash=$(shasum -a 256 "$windows/steam_api64.dll" | awk '{print $1}')
fi
printf '{"sdk_version":"approved","bridge_dll_sha256":"%s","steam_api64_dll_sha256":"%s"}\n' "$bridge_hash" "$steam_hash" > "$windows/steamworks-sdk-inputs.json"
scripts/verify-release.sh windows-client "$windows" >/dev/null
rm "$windows/steam_api64.dll"
if scripts/verify-release.sh windows-client "$windows" >/dev/null 2>&1; then
  echo 'incomplete Windows release unexpectedly passed' >&2
  exit 1
fi
echo 'release layout verifier tests passed'
