#!/bin/sh
set -eu

usage() {
	echo "usage: $0 APPS_DIRECTORY FIRST_PID_FILE SECOND_PID_FILE [CLIENT_ARGUMENT ...]" >&2
	exit 2
}

[ "$#" -ge 3 ] || usage

apps_directory=$1
first_pid_file=$2
second_pid_file=$3
shift 3

script_directory=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$script_directory/macos-dev-client-bundles.sh"
open_command=${SPACEMINER_OPEN_COMMAND:-/usr/bin/open}
first_app="$apps_directory/$first_app_name.app"
second_app="$apps_directory/$second_app_name.app"
first_waiter=
second_waiter=

cleanup() {
	trap - EXIT INT TERM HUP
	[ -z "$first_waiter" ] || kill "$first_waiter" >/dev/null 2>&1 || true
	[ -z "$second_waiter" ] || kill "$second_waiter" >/dev/null 2>&1 || true
	[ -z "$first_waiter" ] || wait "$first_waiter" 2>/dev/null || true
	[ -z "$second_waiter" ] || wait "$second_waiter" 2>/dev/null || true
}
trap cleanup EXIT INT TERM HUP

"$open_command" -W -n "$first_app" --args \
	-identity "$first_identity" \
	-window-title "$first_window_title" \
	-window-width 640 -window-height 720 -window-x "$first_window_x" -window-y 0 \
	-development-pid-file "$first_pid_file" \
	"$@" &
first_waiter=$!
"$open_command" -W -n "$second_app" --args \
	-identity "$second_identity" \
	-window-title "$second_window_title" \
	-window-width 640 -window-height 720 -window-x "$second_window_x" -window-y 0 \
	-development-pid-file "$second_pid_file" \
	"$@" &
second_waiter=$!

first_status=0
second_status=0
wait "$first_waiter" || first_status=$?
first_waiter=
wait "$second_waiter" || second_status=$?
second_waiter=
[ "$first_status" -eq 0 ] && [ "$second_status" -eq 0 ]
