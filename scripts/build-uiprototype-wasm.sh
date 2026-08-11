#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
go_bin="${SPACEMINER_GO_BIN:-/usr/local/go/bin/go}"
live_dir="$repo_dir/artifacts/ui-prototype/live"

mkdir -p "$live_dir"
GOOS=js GOARCH=wasm "$go_bin" build -o "$live_dir/uiprototype.wasm" "$repo_dir/cmd/uiprototype"
cp "$(dirname "$(dirname "$go_bin")")/lib/wasm/wasm_exec.js" "$live_dir/wasm_exec.js"
printf 'Built %s\n' "$live_dir/uiprototype.wasm"
