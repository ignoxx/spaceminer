#!/usr/bin/env sh
set -eu

root=${1:?usage: scripts/verify-release.sh RELEASE_DIRECTORY}
test -d "$root" || { echo "release directory does not exist: $root" >&2; exit 1; }

if find "$root" -type f \( -name '*.go' -o -name '*.toml~' -o -name '*.prof' -o -name 'steam_appid.txt' -o -name '.env' -o -name '.env.*' \) | grep -q .; then
  echo 'release contains source, development, profiling, or local Steam files:' >&2
  find "$root" -type f \( -name '*.go' -o -name '*.toml~' -o -name '*.prof' -o -name 'steam_appid.txt' -o -name '.env' -o -name '.env.*' \) >&2
  exit 1
fi
if grep -R -I -E 'STEAM_WEB_API_PUBLISHER_KEY=.|BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY|gh[pousr]_[A-Za-z0-9_]{20,}' "$root" >/dev/null 2>&1; then
  echo 'release appears to contain a publisher credential, private key, or access token' >&2
  exit 1
fi

manifest="$root/SHA256SUMS"
(cd "$root" && find . -type f ! -name SHA256SUMS -print | LC_ALL=C sort | while IFS= read -r file; do
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$file"; else shasum -a 256 "$file"; fi
done) > "$manifest"
echo "verified $root"
