# Connected-client release evidence

Date: 2026-08-01

This is the human-inspection companion to the automated MVP gates. The
connected client was built from the final working tree and run against the
development server with a seeded local proof account. The seed only supplied
inspection data (earned achievements, titles, credits, and ship ownership); it
is not repository content or a production migration.

## Screens inspected

The proof captures are stored in the agent session's `/private/tmp` directory:

- `/private/tmp/spaceminer-seeded-station-cargo-final.png` — bounded cargo
  viewport and shared disabled action button.
- `/private/tmp/spaceminer-journal-scroll-final.png` and
  `/private/tmp/spaceminer-journal-scroll-bottom-final.png` — collection and
  achievement/title viewports at both scroll positions, including centered
  `EQUIP`/`EQUIPPED` buttons and the recent-progress area.
- `/private/tmp/spaceminer-settings-components-final.png` — shared settings
  rows and contained flight-control values.
- `/private/tmp/spaceminer-control-reference-final.png` — standalone,
  scrollable control-reference modal with no settings panel behind it.
- `/private/tmp/spaceminer-flight-hud-final.png` — flight HUD with the equipped
  title rendered above the local ship.
- `/private/tmp/spaceminer-button-proof-hangar-final.jpeg`,
  `/private/tmp/spaceminer-button-proof-journal-titles-final.jpeg`,
  `/private/tmp/spaceminer-button-proof-personal-map-final.jpeg`,
  `/private/tmp/spaceminer-button-proof-return-summary-final.jpeg`,
  `/private/tmp/spaceminer-button-proof-profile-final.jpeg`, and
  `/private/tmp/spaceminer-button-proof-death-final.jpeg` — additional shared
  button states across hangar, journal, map, summary, profile, and recovery
  flows.

The inspection covered centered button labels, enabled/disabled/selected
states, modal isolation, clipped/scrollable lists, title equip feedback,
ship/title flight labels, and the lost-ship recovery presentation.

## Automated evidence

- `GOCACHE=/private/tmp/spaceminer-go-cache-final make validate` passed.
- `GOCACHE=/private/tmp/spaceminer-go-cache-final scripts/run-release-smoke.sh`
  passed. It intentionally retains warning-only reports for authored raster
  references that render through the explicit placeholder path.
- `GOCACHE=/private/tmp/spaceminer-go-cache-final
  scripts/run-performance-gate.sh /private/tmp/spaceminer-performance-final`
  passed all four scenarios, including the unshortened 5-minute endurance
  run. The endurance report measured zero tick overruns, zero dropped
  essential/state updates, 20 successful reconnects, and 5 accepted sales.

Steam partner login, human audio listening, and final raster-art sign-off are
still release-owner gates; this evidence does not claim those external
checks.
