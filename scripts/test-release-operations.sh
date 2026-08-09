#!/usr/bin/env sh
set -eu

unit=release/server/spaceminer.service
content_version=$(sed -n 's/^compatibility_version = \([0-9][0-9]*\)$/\1/p' content/src/public/content.toml)
service_version=$(sed -n 's/.*-compatibility-version \([0-9][0-9]*\).*/\1/p' "$unit")
test -n "$content_version" && test "$content_version" = "$service_version" || {
  echo "release compatibility mismatch: content=$content_version service=$service_version" >&2
  exit 1
}
grep -qx 'StateDirectory=spaceminer' "$unit"
grep -qx 'StateDirectoryMode=0700' "$unit"
grep -qx 'UMask=0077' "$unit"
timeout=$(sed -n 's/^TimeoutStopSec=\([0-9][0-9]*\)s$/\1/p' "$unit")
test -n "$timeout" && test "$timeout" -ge 30 || { echo 'systemd stop timeout lacks shutdown headroom' >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM
printf database > "$tmp/spaceminer.db"
scripts/backup-release-data.sh "$tmp/spaceminer.db" "$tmp/backup.tar.gz" >/dev/null
if stat -f '%Lp' "$tmp/backup.tar.gz" >/dev/null 2>&1; then
  mode=$(stat -f '%Lp' "$tmp/backup.tar.gz")
else
  mode=$(stat -c '%a' "$tmp/backup.tar.gz")
fi
test "$mode" = 600 || { echo "backup mode is $mode, want 600" >&2; exit 1; }
echo 'release operations tests passed'
