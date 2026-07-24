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
orbital asteroids, mining, crowds, UI feedback states, bloom, and the six MVP
audio cues. Image and Kage files are checked while drawing and reload after a
valid edit. An invalid or incomplete edit is reported while the previous valid
resource remains active. Missing images use a conspicuous crossed-box fallback.

UI text loads `fonts/Go-Regular.ttf` from this same loose bundle and creates
faces at their rendered pixel sizes. If the font is missing or invalid, the
client reports it and uses its explicit built-in Go Regular recovery face.
The bundled font license is retained in `fonts/LICENSE`.

Audio uses the same loose logical paths under `audio/`. Cue files are Ogg
Vorbis at any source sample rate; playback is resampled to 48 kHz. Audio is
decoded when the cue is triggered. Replace a file, then trigger that cue again
or restart the showcase. Playback already in progress is never mutated, which
keeps rapid edits from destabilizing the audio device.

Expected cue paths are:

- `audio/mining.ogg`
- `audio/discovery.ogg`
- `audio/cargo_full.ogg`
- `audio/achievement.ogg`
- `audio/selling.ogg`
- `audio/ship_selection.ogg`

Missing or invalid cue files are logged and do not crash the laboratory. No
procedural substitute is played, so artists cannot mistake fallback audio for
an authored asset.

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
