#!/bin/sh
set -eu

usage() {
	echo "usage: $0 OUTPUT_DIRECTORY CLIENT_BINARY ASSET_DIRECTORY" >&2
	exit 2
}

[ "$#" -eq 3 ] || usage

output_directory=$1
client_binary=$2
asset_directory=$3
script_directory=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$script_directory/macos-dev-client-bundles.sh"

[ -f "$client_binary" ] || {
	echo "client binary does not exist: $client_binary" >&2
	exit 1
}
[ -d "$asset_directory" ] || {
	echo "asset directory does not exist: $asset_directory" >&2
	exit 1
}
[ ! -e "$output_directory" ] || {
	echo "output directory already exists: $output_directory" >&2
	exit 1
}

create_bundle() {
	app_name=$1
	bundle_id=$2
	executable_name=$3
	app_path="$output_directory/$app_name.app"
	macos_path="$app_path/Contents/MacOS"

	mkdir -p "$macos_path"
	cp "$client_binary" "$macos_path/$executable_name"
	chmod +x "$macos_path/$executable_name"
	ln -s "$asset_directory" "$macos_path/assets"
	cat >"$app_path/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleDisplayName</key>
  <string>$app_name</string>
  <key>CFBundleExecutable</key>
  <string>$executable_name</string>
  <key>CFBundleIdentifier</key>
  <string>$bundle_id</string>
  <key>CFBundleName</key>
  <string>$app_name</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>0.0.0-dev</string>
  <key>CFBundleVersion</key>
  <string>1</string>
  <key>LSMultipleInstancesProhibited</key>
  <false/>
</dict>
</plist>
EOF
}

mkdir -p "$output_directory"
create_bundle "$first_app_name" "$first_bundle_id" "$first_executable_name"
create_bundle "$second_app_name" "$second_bundle_id" "$second_executable_name"
