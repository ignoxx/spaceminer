#!/usr/bin/env sh
set -eu

archive=${1:?usage: scripts/verify-restore.sh BACKUP.tar.gz SERVER_RELEASE_DIRECTORY}
release=${2:?usage: scripts/verify-restore.sh BACKUP.tar.gz SERVER_RELEASE_DIRECTORY}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
tar -xzf "$archive" -C "$tmp"
database=$(find "$tmp" -maxdepth 1 -type f | head -1)
test -n "$database" || { echo 'backup contains no database' >&2; exit 1; }
STEAM_WEB_API_PUBLISHER_KEY=preflight-not-a-real-key "$release/spaceminer-server" \
  -preflight -production -auth steam -steam-app-id 480 \
  -steam-web-api-identity spaceminer-production -metrics-listen '' \
  -content "$release/content" -content-assets "$release/content-assets" \
  -content-reload=false -database "$database"
echo 'restore verified without opening player ingress'
