# Client asset bundle

Loose client images, shaders, fonts, and audio live in this directory. Keep the
same logical layout in development and beside release executables.

## Presentation lab workflow

Run the offline artist laboratory from the repository root:

```sh
go run ./cmd/showcase -assets ./assets
```

The laboratory is deterministic, never connects to a server, and labels every
fixture value as showcase-only. Its on-screen controls select ships, static or
orbital asteroids, mining, crowds, UI feedback states, bloom, and the MVP audio
cues. Image and Kage files are checked while drawing and reload after a valid
edit. An invalid or incomplete edit is reported while the previous valid
resource remains active. Missing images use a conspicuous crossed-box fallback.

UI text loads `fonts/InterVariable.ttf` from this same loose bundle and creates
faces at their rendered pixel sizes. If the font is missing or invalid, the
client reports it and uses an explicit built-in recovery face. The bundled
Inter license is retained in `fonts/Inter-LICENSE.txt`; `fonts/LICENSE` covers
the built-in Go recovery font.

Audio uses the same loose logical paths under `audio/`. Cue and ambient files
are Ogg Vorbis at any source sample rate; playback is resampled to 48 kHz.
Audio is decoded on first use. Cues have independent players and never stop
the ambient bed; station, safe-space, and deep-space beds loop and switch only
when the authoritative environment changes. Replace a file, then trigger the
cue again or restart the showcase.

Expected cue paths are:

- `audio/mining.ogg`
- `audio/discovery.ogg`
- `audio/cargo_full.ogg`
- `audio/achievement.ogg`
- `audio/selling.ogg`
- `audio/ship_selection.ogg`

Expected ambient paths are:

- `audio/ambient_station.ogg`
- `audio/ambient_safe.ogg`
- `audio/ambient_deep.ogg`

The checked-in `scripts/generate-audio.sh` creates the current original
oscillator/noise synthesis with the local FFmpeg Vorbis encoder. It documents
the provenance of the provisional MVP sounds and can be rerun to replace the
bundle deterministically.

Missing or invalid audio files are logged and do not crash the laboratory; the
last valid decoded resource remains active during hot reload.

The world pass and immutable generated star layer are cached by dimensions.
Decoded images and compiled shaders are replaced only when the source file
changes. Objects outside the viewport are culled before drawing. Draw batching
is intentionally deferred until diagnostics identify a repeated-draw hotspot;
the current fixture does not justify coupling presentation data to ECS handles.

The procedural space background is a single viewport-sized Kage pass. Press
`N` in the showcase to cycle the four MVP biome palettes, `Q` to cycle low,
medium, and high detail, and `G` to compare against the flat fallback. The
`T` key previews a continuous Safe Belt–Crystal Reach border crossing. The
background uses camera-relative infinite noise and star grids at several
parallax ratios; it never allocates world-sized textures or background
particles. Cloud banks, filaments, star layers, and fine cosmic dust drift at
independent rates even while the player is idle; medium and high detail also
include a rare, brief procedural shooting star. Each MVP biome also has its own
blended procedural grammar and deep-parallax landmark: the Safe Belt has calm
openings and a blue planet with a moon, Crystal Reach has prismatic facets and
orbiting shards, Ember Expanse has turbulent hot pockets and a living sun, and
Iron Frontier has magnetic bands around a dark ringed storm planet. Colors,
cloud structure, and celestial landmarks crossfade together over the same
border distance. Reduced Effects freezes autonomous motion while retaining
travel-driven parallax. Replacing `shaders/space_background.kage` hot reloads
the effect.

Asteroids use two standalone silhouette sprites, each paired with a tangent
space normal map using the same `_n` suffix as ship art:

- `images/asteroids/asteroid_1.png` + `asteroid_1_n.png`
- `images/asteroids/asteroid_2.png` + `asteroid_2_n.png`

`shaders/asteroid.kage` preserves the authored black line art while applying
family palettes, normal-map lighting, and a restrained rim. Connected play
chooses silhouette, rotation, and small size variation deterministically from
the authoritative asteroid ID; authored material capacity remains the primary
size signal. Smaller muted belt stones are presentation-only and never enter
selection, mining, or minimap state.

Celestial landmarks in the space shader are finite deep-parallax objects
rather than repeating tiles, so sustained travel can carry a planet out of
view. Medium and high background quality also add sparse near-camera ion
motes. `shaders/world_vignette.kage` is composited over the world before the
HUD, keeping edge atmosphere consistent without dimming interface text.
