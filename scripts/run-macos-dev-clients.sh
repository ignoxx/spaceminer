#!/bin/sh
set -eu

if [ "$(uname -s)" != "Darwin" ]; then
	echo "run-two-clients-macos requires macOS (Darwin); use run-two-clients on this host" >&2
	exit 1
fi

script_directory=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repository_root=$(CDPATH= cd -- "$script_directory/.." && pwd)
work_directory=$(mktemp -d "${TMPDIR:-/tmp}/spaceminer-macos-dev.XXXXXX")
apps_directory="$work_directory/apps"
first_app="$apps_directory/Spaceminer Dev One.app"
second_app="$apps_directory/Spaceminer Dev Two.app"
first_waiter=
second_waiter=
cleaning_up=false

terminate_client() {
	bundle_id=$1
	process_name=$2

	/usr/bin/osascript -e "tell application id \"$bundle_id\" to quit" >/dev/null 2>&1 || true
	/usr/bin/pkill -TERM -x "$process_name" >/dev/null 2>&1 || true
	count=0
	while /usr/bin/pgrep -x "$process_name" >/dev/null 2>&1 && [ "$count" -lt 20 ]; do
		sleep 0.1
		count=$((count + 1))
	done
	/usr/bin/pkill -KILL -x "$process_name" >/dev/null 2>&1 || true
}

cleanup() {
	[ "$cleaning_up" = false ] || return
	cleaning_up=true
	trap - EXIT INT TERM HUP
	terminate_client "com.ignoxx.spaceminer.dev.one" "SpaceminerDev1"
	terminate_client "com.ignoxx.spaceminer.dev.two" "SpaceminerDev2"
	[ -z "$first_waiter" ] || kill "$first_waiter" >/dev/null 2>&1 || true
	[ -z "$second_waiter" ] || kill "$second_waiter" >/dev/null 2>&1 || true
	[ -z "$first_waiter" ] || wait "$first_waiter" 2>/dev/null || true
	[ -z "$second_waiter" ] || wait "$second_waiter" 2>/dev/null || true
	rm -rf "$work_directory"
}
trap cleanup EXIT INT TERM HUP

cd "$repository_root"
go build -o "$work_directory/spaceminer-client" ./cmd/client
"$script_directory/package-macos-dev-clients.sh" "$apps_directory" "$work_directory/spaceminer-client" "$repository_root/assets"

echo "Launching Spaceminer Dev One and Spaceminer Dev Two; press Ctrl-C to stop both."
/usr/bin/open -W -n "$first_app" --args \
	-identity local-player-1 \
	-window-title "Spaceminer Dev Client One" \
	-window-width 640 -window-height 720 -window-x 0 -window-y 0 \
	"$@" &
first_waiter=$!
/usr/bin/open -W -n "$second_app" --args \
	-identity local-player-2 \
	-window-title "Spaceminer Dev Client Two" \
	-window-width 640 -window-height 720 -window-x 640 -window-y 0 \
	"$@" &
second_waiter=$!

wait "$first_waiter" "$second_waiter"
