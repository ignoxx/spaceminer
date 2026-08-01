# Connected-client checklist

Tester: Codex local desktop session
Date: 2026-08-01
Source commit: `6eb9ae7eac3125dce05faed8d96865fe43f9b9b0`
Automated report: `/private/tmp/spaceminer-performance-final`

Desktop proof environment: MacBookPro18,4, Apple M1 Max (10 cores), 32 GB,
macOS 26.6 (25G72). The proof window was 1280×720; the automated renderer
gate uses its own 2560×1440 reference canvas.

This checklist records what was actually inspected. “Partial” means the
connected client was inspected, but the item still needs a release-owner or
longer-duration confirmation.

| Gate item | Result | Evidence / limitation |
| --- | --- | --- |
| Player-centered flight view and world presentation | Pass | `/private/tmp/spaceminer-flight-hud-final.png`, `/private/tmp/spaceminer-feedback-travel.jpeg`, and the ship-flight comparison captures show the connected world, HUD, ship render, title label, and authoritative player presentation. A release owner should still repeat a long multi-biome route. |
| World map, saved destinations, and autopilot interaction | Partial | `/private/tmp/spaceminer-button-proof-personal-map-final.jpeg`, `/private/tmp/spaceminer-feedback-map-wide.jpeg`, and `/private/tmp/spaceminer-feedback-map-zoomed-out.jpeg` cover map zoom, markers, and bounded actions. Autopilot was covered by automated bot scenarios but not separately replayed in this final desktop session. |
| Dock, station, expedition return, and summary flow | Pass | Cargo, hangar, journal, return-summary, and recovery captures cover the workflow. The final cargo proof is `/private/tmp/spaceminer-seeded-station-cargo-final.png`; the bounded summary proof is `/private/tmp/spaceminer-button-proof-return-summary-final.jpeg`. |
| Movement feel, corrections, and actions under load | Partial | The final connected HUD was visually stable and the performance gate passed with zero tick overruns and zero dropped essential/state updates. The 120 Hz human pacing observation remains a release-owner check. |
| Frame pacing with 100 relevant ships/effects | Partial | Automated renderer evidence: 101/101 player ships, 498 effect frames, 7.695 ms p95 frame work. Display-compositor pacing was not claimed as a headless result. |
| HUD, chat, map, profiles, and station UI | Pass | Shared button proof covers cargo, hangar, journal/title equip, map, settings, controls, summary, profile, and death/recovery states. Chat evidence is `/private/tmp/spaceminer-feedback-chat.jpeg`; refreshed settings and controls are `/private/tmp/spaceminer-settings-components-final.png` and `/private/tmp/spaceminer-control-reference-final.png`. |
| Effects, audio, and missing-art behavior | Partial | Audio assets decode and cue dispatch is covered by automated tests; the connected client renders explicit placeholders for missing authored raster references. Human audio listening and final raster-art approval were not claimed. |

The remaining partial items are deliberate release-owner sign-offs, not hidden
automated failures. Steam partner login is also outside this non-Steam MVP
tranche.
