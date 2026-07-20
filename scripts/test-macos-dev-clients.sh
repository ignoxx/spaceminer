#!/bin/sh
set -eu

script_directory=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
temporary_directory=$(mktemp -d "${TMPDIR:-/tmp}/spaceminer-macos-dev-test.XXXXXX")
trap 'rm -rf "$temporary_directory"' EXIT INT TERM HUP

fake_client="$temporary_directory/client"
printf '#!/bin/sh\nexit 0\n' >"$fake_client"
chmod +x "$fake_client"
mkdir "$temporary_directory/assets"

apps="$temporary_directory/apps"
"$script_directory/package-macos-dev-clients.sh" "$apps" "$fake_client" "$temporary_directory/assets"

assert_file_contains() {
	file=$1
	text=$2
	grep -F -- "$text" "$file" >/dev/null || {
		echo "$file does not contain expected text: $text" >&2
		exit 1
	}
}

check_bundle() {
	app_name=$1
	bundle_id=$2
	executable_name=$3
	app="$apps/$app_name.app"
	plist="$app/Contents/Info.plist"
	executable="$app/Contents/MacOS/$executable_name"

	[ -f "$plist" ] || { echo "missing Info.plist: $plist" >&2; exit 1; }
	[ -x "$executable" ] || { echo "missing executable: $executable" >&2; exit 1; }
	[ -L "$app/Contents/MacOS/assets" ] || { echo "missing asset link: $app" >&2; exit 1; }
	[ "$(readlink "$app/Contents/MacOS/assets")" = "$temporary_directory/assets" ] || {
		echo "incorrect asset link: $app" >&2
		exit 1
	}
	assert_file_contains "$plist" "<string>$app_name</string>"
	assert_file_contains "$plist" "<string>$bundle_id</string>"
	assert_file_contains "$plist" "<string>$executable_name</string>"
}

check_bundle "Spaceminer Dev One" "com.ignoxx.spaceminer.dev.one" "SpaceminerDev1"
check_bundle "Spaceminer Dev Two" "com.ignoxx.spaceminer.dev.two" "SpaceminerDev2"

launch_script="$script_directory/run-macos-dev-clients.sh"
assert_file_contains "$launch_script" '/usr/bin/open -W -n "$first_app" --args'
assert_file_contains "$launch_script" '/usr/bin/open -W -n "$second_app" --args'
assert_file_contains "$launch_script" '-identity local-player-1'
assert_file_contains "$launch_script" '-identity local-player-2'
assert_file_contains "$launch_script" '-window-title "Spaceminer Dev Client One"'
assert_file_contains "$launch_script" '-window-title "Spaceminer Dev Client Two"'
assert_file_contains "$launch_script" '-window-width 640 -window-height 720 -window-x 0 -window-y 0'
assert_file_contains "$launch_script" '-window-width 640 -window-height 720 -window-x 640 -window-y 0'
assert_file_contains "$launch_script" '"$@" &'
assert_file_contains "$launch_script" '/usr/bin/pkill -TERM -x "$process_name"'

echo "macOS development client bundle checks passed"
