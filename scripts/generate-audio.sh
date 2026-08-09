#!/bin/sh
set -eu

# Spaceminer's temporary authored audio is synthesized from deterministic
# oscillator/noise layers so the loose bundle is reproducible and carries no
# third-party recording license. Replace these outputs with authored takes
# later without changing the logical paths consumed by the client.

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
audio_dir="$root/assets/audio"
ffmpeg_bin=${FFMPEG:-ffmpeg}
mkdir -p "$audio_dir"

render_tone() {
	name=$1
	frequency=$2
	duration=$3
	volume=$4
	"$ffmpeg_bin" -hide_banner -loglevel error -y \
		-f lavfi -i "sine=frequency=$frequency:sample_rate=48000" \
		-t "$duration" -af "volume=$volume,afade=t=in:st=0:d=0.015,afade=t=out:st=$(awk "BEGIN {print $duration-0.08}"):d=0.08" \
		-ac 2 -strict -2 -c:a vorbis -q:a 4 "$audio_dir/$name.ogg"
}

render_ambient() {
	name=$1
	frequency=$2
	noise_color=$3
	"$ffmpeg_bin" -hide_banner -loglevel error -y \
		-f lavfi -i "sine=frequency=$frequency:sample_rate=48000" \
		-f lavfi -i "anoisesrc=color=$noise_color:amplitude=0.08:sample_rate=48000" \
		-t 18 -filter_complex "[0:a]volume=0.035[a];[1:a]volume=0.18[b];[a][b]amix=inputs=2:duration=longest,afade=t=in:st=0:d=2,afade=t=out:st=16:d=2" \
		-ac 2 -strict -2 -c:a vorbis -q:a 3 "$audio_dir/$name.ogg"
}

render_tone mining 180 0.42 0.20
render_tone discovery 880 0.72 0.22
render_tone cargo_full 140 0.50 0.24
render_tone achievement 660 0.86 0.22
render_tone selling 520 0.36 0.18
render_tone ship_selection 320 0.52 0.20

render_ambient ambient_station 196 brown
render_ambient ambient_safe 110 pink
render_ambient ambient_deep 58 violet
