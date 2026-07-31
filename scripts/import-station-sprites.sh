#!/usr/bin/env bash

set -euo pipefail

# Inspect the designer's paired 60-frame turntable to recover one stable pivot,
# then import the selected fixed view at high resolution. The unused turntable
# stays in the source archives until station animation has an authored purpose.

archive_dir="${1:-${HOME}/Downloads}"
output_dir="${2:-assets/images/stations}"
static_frame_size=1024
static_target_extent=960
frame_count=60

for command_name in bsdtar magick awk; do
	if ! command -v "${command_name}" >/dev/null 2>&1; then
		echo "missing required command: ${command_name}" >&2
		exit 1
	fi
done

work_dir="$(mktemp -d "${TMPDIR:-/tmp}/spaceminer-station.XXXXXX")"
trap 'rm -rf "${work_dir}"' EXIT
mkdir -p "${output_dir}" "${work_dir}/source"

bsdtar -xf "${archive_dir}/station_003.rar" -C "${work_dir}/source"
bsdtar -xf "${archive_dir}/station_003_n.rar" -C "${work_dir}/source"
base_source_dir="${work_dir}/source/station_003"
normal_source_dir="${work_dir}/source/station_003_n"

for source_dir in "${base_source_dir}" "${normal_source_dir}"; do
	actual_count="$(find "${source_dir}" -maxdepth 1 -type f -name '*.png' | wc -l | tr -d ' ')"
	if [[ "${actual_count}" -ne "${frame_count}" ]]; then
		echo "expected ${frame_count} station frames in ${source_dir}, found ${actual_count}" >&2
		exit 1
	fi
done

alpha_geometry() {
	magick "$1" -alpha extract -threshold 1% -format '%@' info:
}

geometry_part() {
	awk -F'[x+]' -v field="$2" '{print $field}' <<<"$1"
}

center_x_twice_sum=0
center_y_twice_sum=0
union_min_x=0
union_min_y=0
union_max_x=0
union_max_y=0
for frame_number in $(seq 1 "${frame_count}"); do
	frame_name="$(printf '%04d' "${frame_number}")"
	geometry="$(alpha_geometry "${base_source_dir}/${frame_name}.png")"
	width="$(geometry_part "${geometry}" 1)"
	height="$(geometry_part "${geometry}" 2)"
	x="$(geometry_part "${geometry}" 3)"
	y="$(geometry_part "${geometry}" 4)"
	center_x_twice_sum=$((center_x_twice_sum + x * 2 + width))
	center_y_twice_sum=$((center_y_twice_sum + y * 2 + height))
	if (( frame_number == 1 || x < union_min_x )); then union_min_x="${x}"; fi
	if (( frame_number == 1 || y < union_min_y )); then union_min_y="${y}"; fi
	if (( x + width > union_max_x )); then union_max_x=$((x + width)); fi
	if (( y + height > union_max_y )); then union_max_y=$((y + height)); fi
done

pivot_x=$(((center_x_twice_sum + frame_count) / (frame_count * 2)))
pivot_y=$(((center_y_twice_sum + frame_count) / (frame_count * 2)))
half_extent=$((pivot_x - union_min_x))
if (( union_max_x - pivot_x > half_extent )); then half_extent=$((union_max_x - pivot_x)); fi
if (( pivot_y - union_min_y > half_extent )); then half_extent=$((pivot_y - union_min_y)); fi
if (( union_max_y - pivot_y > half_extent )); then half_extent=$((union_max_y - pivot_y)); fi
half_extent=$((half_extent + 3))
crop_extent=$((half_extent * 2))
crop_geometry="${crop_extent}x${crop_extent}+$((pivot_x - half_extent))+$((pivot_y - half_extent))"

# Runtime currently uses one carefully chosen broad three-quarter view. Keep a
# high-resolution standalone pair so the massive station is never enlarged
# from the lower-resolution animation sheet.
for layer in base normal; do
	source_dir="${base_source_dir}"
	background='rgba(0,0,0,0)'
	suffix=''
	if [[ "${layer}" == normal ]]; then
		source_dir="${normal_source_dir}"
		background='rgba(128,128,255,0)'
		suffix='_n'
	fi
	magick "${source_dir}/0001.png" \
		-crop "${crop_geometry}" +repage \
		-filter Lanczos -resize "${static_target_extent}x${static_target_extent}!" \
		-background "${background}" -gravity center \
		-extent "${static_frame_size}x${static_frame_size}" -strip \
		-define png:color-type=6 "${output_dir}/station_003_static${suffix}.png"
done

for static_path in "${output_dir}/station_003_static.png" "${output_dir}/station_003_static_n.png"; do
	dimensions="$(magick identify -format '%wx%h' "${static_path}")"
	if [[ "${dimensions}" != '1024x1024' ]]; then
		echo "unexpected static station dimensions ${dimensions}: ${static_path}" >&2
		exit 1
	fi
done
echo "station_003 fixed frame: pivot ${pivot_x},${pivot_y}, crop ${crop_extent}px, rendered ${static_target_extent}px"
