#!/usr/bin/env sh
set -eu

mode=${1:?usage: scripts/verify-release.sh windows-client|linux-server RELEASE_DIRECTORY}
root=${2:?usage: scripts/verify-release.sh windows-client|linux-server RELEASE_DIRECTORY}
test -d "$root" || { echo "release directory does not exist: $root" >&2; exit 1; }

require_file() { test -s "$root/$1" || { echo "release is missing required non-empty file: $1" >&2; exit 1; }; }
sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'; else shasum -a 256 "$1" | awk '{print $1}'; fi
}
verify_evidence_hash() {
  key=$1
  file=$2
  expected=$(sed -n "s/.*\"$key\"[[:space:]]*:[[:space:]]*\"\([0-9a-f][0-9a-f]*\)\".*/\1/p" "$root/steamworks-sdk-inputs.json")
  test "${#expected}" -eq 64 || { echo "Steam SDK evidence has no valid $key" >&2; exit 1; }
  actual=$(sha256_file "$root/$file")
  test "$actual" = "$expected" || { echo "$file does not match pinned SDK evidence" >&2; exit 1; }
}
case "$mode" in
  windows-client)
    require_file spaceminer.exe
    require_file spaceminer_steam_bridge.dll
    require_file steam_api64.dll
    require_file steamworks-sdk-inputs.json
    require_file assets/shaders/showcase.kage
    require_file assets/shaders/space_background.kage
    if grep -q 'UNAPPROVED' "$root/steamworks-sdk-inputs.json"; then
      echo 'Steam SDK evidence is not release-owner approved' >&2
      exit 1
    fi
    verify_evidence_hash bridge_dll_sha256 spaceminer_steam_bridge.dll
    verify_evidence_hash steam_api64_dll_sha256 steam_api64.dll
    ;;
  linux-server)
    require_file spaceminer-server
    test -x "$root/spaceminer-server" || { echo 'spaceminer-server is not executable' >&2; exit 1; }
    require_file content/public/content.toml
    test -d "$root/content/server" || { echo 'release is missing server-only authored content' >&2; exit 1; }
    test -d "$root/content-assets" || { echo 'release is missing content-assets directory' >&2; exit 1; }
    ;;
  *) echo "unknown release package type: $mode" >&2; exit 1 ;;
esac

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
test -s "$manifest" || { echo 'release manifest is empty' >&2; exit 1; }
echo "verified $mode $root"
