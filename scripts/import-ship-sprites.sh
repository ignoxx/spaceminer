#!/usr/bin/env bash

set -euo pipefail

# Import the designer's 60-frame base/normal ship renders into the sprite-sheet
# format consumed by the Ebitengine client. Every model uses one scale for all
# rotations, and each normal frame reuses the base frame's crop and placement.
#
# Usage:
#   scripts/import-ship-sprites.sh [archive-directory] [output-directory]
#
# Defaults match the designer handoff and the runtime asset tree.

archive_dir="${1:-${HOME}/Downloads}"
output_dir="${2:-assets/images/ships}"
frame_size=256
sheet_columns=10
sheet_rows=6
frame_count=$((sheet_columns * sheet_rows))

for command_name in bsdtar magick awk; do
	if ! command -v "${command_name}" >/dev/null 2>&1; then
		echo "missing required command: ${command_name}" >&2
		exit 1
	fi
done

mkdir -p "${output_dir}"
work_dir="$(mktemp -d "${TMPDIR:-/tmp}/spaceminer-ships.XXXXXX")"
trap 'rm -rf "${work_dir}"' EXIT

# Maximum rendered extent inside a 256x256 frame. These preserve the authored
# silhouette hierarchy without allowing any rotation to touch the frame edge:
# 024 compact, 023 agile, 021 bulky, 025 largest.
ship_ids=(024 023 021 025)
target_extents=(160 196 214 236)

alpha_geometry() {
	local source_path="$1"
	magick "${source_path}" \
		-alpha extract \
		-threshold 1% \
		-format '%@' \
		info:
}

geometry_width() {
	local geometry="$1"
	awk -F'[x+]' '{print $1}' <<<"${geometry}"
}

geometry_height() {
	local geometry="$1"
	awk -F'[x+]' '{print $2}' <<<"${geometry}"
}

render_frame() {
	local source_path="$1"
	local crop_geometry="$2"
	local output_width="$3"
	local output_height="$4"
	local canvas_color="$5"
	local destination_path="$6"

	magick "${source_path}" \
		-crop "${crop_geometry}" +repage \
		-filter Lanczos \
		-resize "${output_width}x${output_height}!" \
		-background "${canvas_color}" \
		-gravity center \
		-extent "${frame_size}x${frame_size}" \
		-strip \
		-define png:color-type=6 \
		"${destination_path}"
}

assemble_sheet() {
	local frames_dir="$1"
	local destination_path="$2"
	local rows_dir="$3"
	local row_index column_index frame_index
	local -a row_paths=()

	mkdir -p "${rows_dir}"
	for ((row_index = 0; row_index < sheet_rows; row_index++)); do
		local -a row_inputs=()
		for ((column_index = 0; column_index < sheet_columns; column_index++)); do
			frame_index=$((row_index * sheet_columns + column_index + 1))
			row_inputs+=("${frames_dir}/$(printf '%04d' "${frame_index}").png")
		done
		row_path="${rows_dir}/row_$(printf '%02d' "${row_index}").png"
		magick "${row_inputs[@]}" +append "${row_path}"
		row_paths+=("${row_path}")
	done
	magick "${row_paths[@]}" -append "${destination_path}"
}

for ship_index in "${!ship_ids[@]}"; do
	ship_id="${ship_ids[${ship_index}]}"
	target_extent="${target_extents[${ship_index}]}"
	base_archive="${archive_dir}/ship_${ship_id}.rar"
	normal_archive="${archive_dir}/ship_${ship_id}_n.rar"

	for archive_path in "${base_archive}" "${normal_archive}"; do
		if [[ ! -f "${archive_path}" ]]; then
			echo "missing ship archive: ${archive_path}" >&2
			exit 1
		fi
	done

	ship_work_dir="${work_dir}/ship_${ship_id}"
	mkdir -p "${ship_work_dir}/source" "${ship_work_dir}/base" "${ship_work_dir}/normal"
	bsdtar -xf "${base_archive}" -C "${ship_work_dir}/source"
	bsdtar -xf "${normal_archive}" -C "${ship_work_dir}/source"

	base_source_dir="${ship_work_dir}/source/ship_${ship_id}"
	normal_source_dir="${ship_work_dir}/source/ship_${ship_id}_n"
	for source_dir in "${base_source_dir}" "${normal_source_dir}"; do
		actual_count="$(find "${source_dir}" -maxdepth 1 -type f -name '*.png' | wc -l | tr -d ' ')"
		if [[ "${actual_count}" -ne "${frame_count}" ]]; then
			echo "ship ${ship_id}: expected ${frame_count} frames in ${source_dir}, found ${actual_count}" >&2
			exit 1
		fi
	done

	declare -a frame_geometries=()
	max_source_extent=0
	for frame_number in $(seq -w 1 "${frame_count}"); do
		frame_name="$(printf '%04d' "$((10#${frame_number}))")"
		geometry="$(alpha_geometry "${base_source_dir}/${frame_name}.png")"
		if [[ -z "${geometry}" ]]; then
			echo "ship ${ship_id}: base frame ${frame_name} has no visible pixels" >&2
			exit 1
		fi
		frame_geometries[$((10#${frame_number} - 1))]="${geometry}"
		width="$(geometry_width "${geometry}")"
		height="$(geometry_height "${geometry}")"
		if (( width > max_source_extent )); then max_source_extent="${width}"; fi
		if (( height > max_source_extent )); then max_source_extent="${height}"; fi
	done

	for frame_number in $(seq -w 1 "${frame_count}"); do
		frame_name="$(printf '%04d' "$((10#${frame_number}))")"
		geometry="${frame_geometries[$((10#${frame_number} - 1))]}"
		width="$(geometry_width "${geometry}")"
		height="$(geometry_height "${geometry}")"
		output_width="$(( (width * target_extent + max_source_extent / 2) / max_source_extent ))"
		output_height="$(( (height * target_extent + max_source_extent / 2) / max_source_extent ))"

		render_frame \
			"${base_source_dir}/${frame_name}.png" "${geometry}" \
			"${output_width}" "${output_height}" 'rgba(0,0,0,0)' \
			"${ship_work_dir}/base/${frame_name}.png"
		render_frame \
			"${normal_source_dir}/${frame_name}.png" "${geometry}" \
			"${output_width}" "${output_height}" 'rgba(128,128,255,0)' \
			"${ship_work_dir}/normal/${frame_name}.png"
	done

	assemble_sheet \
		"${ship_work_dir}/base" \
		"${output_dir}/ship_${ship_id}.png" \
		"${ship_work_dir}/base_rows"
	assemble_sheet \
		"${ship_work_dir}/normal" \
		"${output_dir}/ship_${ship_id}_n.png" \
		"${ship_work_dir}/normal_rows"

	for sheet_path in "${output_dir}/ship_${ship_id}.png" "${output_dir}/ship_${ship_id}_n.png"; do
		sheet_dimensions="$(magick identify -format '%wx%h' "${sheet_path}")"
		if [[ "${sheet_dimensions}" != '2560x1536' ]]; then
			echo "ship ${ship_id}: unexpected sheet dimensions ${sheet_dimensions}: ${sheet_path}" >&2
			exit 1
		fi
	done

	echo "ship ${ship_id}: ${frame_count} frames, source max ${max_source_extent}px, rendered max ${target_extent}px"
done

echo "ship sprite sheets written to ${output_dir}"
