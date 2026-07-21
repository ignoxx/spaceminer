#!/bin/sh
set -eu

script_directory=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$script_directory/macos-dev-client-bundles.sh"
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

check_bundle "$first_app_name" "$first_bundle_id" "$first_executable_name"
check_bundle "$second_app_name" "$second_bundle_id" "$second_executable_name"

launch_script="$script_directory/run-macos-dev-clients.sh"
if grep -F -- '/usr/bin/pkill' "$launch_script" >/dev/null || grep -F -- 'tell application id' "$launch_script" >/dev/null; then
	echo "cleanup must not target global process names or bundle identifiers" >&2
	exit 1
fi
assert_file_contains "$launch_script" 'terminate_client "$first_pid_file" "$first_app/Contents/MacOS/$first_executable_name"'
assert_file_contains "$launch_script" 'terminate_client "$second_pid_file" "$second_app/Contents/MacOS/$second_executable_name"'
kill_line=$(grep -nF -- 'kill -KILL "$pid"' "$launch_script" | cut -d: -f1)
ps_checks_before_kill=$(sed -n "1,${kill_line}p" "$launch_script" | grep -cF -- '/bin/ps -ww -p "$pid" -o command=')
[ "$ps_checks_before_kill" -ge 2 ] || {
	echo "cleanup must verify the exact executable again before KILL" >&2
	exit 1
}

capture_directory="$temporary_directory/capture"
mkdir "$capture_directory"
fake_open="$temporary_directory/open"
cat >"$fake_open" <<'EOF'
#!/bin/sh
set -eu
case "$3" in
	*"Dev One.app") capture="$SPACEMINER_CAPTURE_DIRECTORY/one" ;;
	*"Dev Two.app") capture="$SPACEMINER_CAPTURE_DIRECTORY/two" ;;
	*) echo "unexpected application path: $3" >&2; exit 1 ;;
esac
for argument do
	printf '%s\n' "$argument"
done >"$capture"
EOF
chmod +x "$fake_open"

SPACEMINER_OPEN_COMMAND="$fake_open" SPACEMINER_CAPTURE_DIRECTORY="$capture_directory" \
	"$script_directory/launch-macos-dev-clients.sh" "$apps" \
	"$temporary_directory/one.pid" "$temporary_directory/two.pid" \
	-server ws://127.0.0.1:9999 -assets "assets with spaces"

assert_launch_arguments() {
	capture=$1
	app_name=$2
	identity=$3
	title=$4
	x=$5
	pid_file=$6
	expected="$temporary_directory/expected"
	cat >"$expected" <<EOF
-W
-n
$apps/$app_name.app
--args
-identity
$identity
-window-title
$title
-window-width
640
-window-height
720
-window-x
$x
-window-y
0
-development-pid-file
$pid_file
-server
ws://127.0.0.1:9999
-assets
assets with spaces
EOF
	cmp -s "$expected" "$capture" || {
		echo "incorrect launch arguments for $app_name" >&2
		diff -u "$expected" "$capture" >&2 || true
		exit 1
	}
}

assert_launch_arguments "$capture_directory/one" "$first_app_name" "$first_identity" \
	"$first_window_title" "$first_window_x" "$temporary_directory/one.pid"
assert_launch_arguments "$capture_directory/two" "$second_app_name" "$second_identity" \
	"$second_window_title" "$second_window_x" "$temporary_directory/two.pid"

echo "macOS development client bundle checks passed"
