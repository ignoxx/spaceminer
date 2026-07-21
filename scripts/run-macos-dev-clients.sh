#!/bin/sh
set -eu

if [ "$(uname -s)" != "Darwin" ]; then
	echo "run-two-clients-macos requires macOS (Darwin); use run-two-clients on this host" >&2
	exit 1
fi

script_directory=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repository_root=$(CDPATH= cd -- "$script_directory/.." && pwd)
. "$script_directory/macos-dev-client-bundles.sh"
work_directory=$(mktemp -d "${TMPDIR:-/tmp}/spaceminer-macos-dev.XXXXXX")
apps_directory="$work_directory/apps"
first_app="$apps_directory/$first_app_name.app"
second_app="$apps_directory/$second_app_name.app"
first_pid_file="$work_directory/first.pid"
second_pid_file="$work_directory/second.pid"
launcher_pid=
clients_finished=false
cleaning_up=false

terminate_client() {
	pid_file=$1
	executable=$2
	count=0
	while [ ! -f "$pid_file" ] && [ "$count" -lt 20 ]; do
		sleep 0.1
		count=$((count + 1))
	done
	[ -f "$pid_file" ] || return
	pid=$(sed -n '1p' "$pid_file")
	case "$pid" in
		''|*[!0-9]*) return ;;
	esac
	command=$(/bin/ps -ww -p "$pid" -o command= 2>/dev/null || true)
	case "$command" in
		"$executable"|"$executable "*) ;;
		*) return ;;
	esac
	kill -TERM "$pid" >/dev/null 2>&1 || true
	count=0
	while kill -0 "$pid" >/dev/null 2>&1 && [ "$count" -lt 20 ]; do
		sleep 0.1
		count=$((count + 1))
	done
	command=$(/bin/ps -ww -p "$pid" -o command= 2>/dev/null || true)
	case "$command" in
		"$executable"|"$executable "*) kill -KILL "$pid" >/dev/null 2>&1 || true ;;
	esac
}

cleanup() {
	[ "$cleaning_up" = false ] || return
	cleaning_up=true
	trap - EXIT INT TERM HUP
	[ -z "$launcher_pid" ] || kill "$launcher_pid" >/dev/null 2>&1 || true
	[ -z "$launcher_pid" ] || wait "$launcher_pid" 2>/dev/null || true
	launcher_pid=
	if [ "$clients_finished" = false ]; then
		terminate_client "$first_pid_file" "$first_app/Contents/MacOS/$first_executable_name"
		terminate_client "$second_pid_file" "$second_app/Contents/MacOS/$second_executable_name"
	fi
	rm -rf "$work_directory"
}
trap cleanup EXIT INT TERM HUP

cd "$repository_root"
go build -o "$work_directory/spaceminer-client" ./cmd/client
"$script_directory/package-macos-dev-clients.sh" "$apps_directory" "$work_directory/spaceminer-client" "$repository_root/assets"

echo "Launching $first_app_name and $second_app_name; press Ctrl-C to stop both."
"$script_directory/launch-macos-dev-clients.sh" "$apps_directory" "$first_pid_file" "$second_pid_file" "$@" &
launcher_pid=$!
launcher_status=0
wait "$launcher_pid" || launcher_status=$?
launcher_pid=
[ "$launcher_status" -ne 0 ] || clients_finished=true
exit "$launcher_status"
