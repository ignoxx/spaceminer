# Remote movement interpolation profile

Remote ships advance from the latest accepted server-authoritative start,
destination, ship speed, and timestamp on every rendered frame. This rendering
cadence is independent of the held-input `MoveTo` publication cap of 10 Hz.
Newer movement events replace the active destination immediately, while stale
events remain rejected by their authoritative timestamp.

The automated modest-network profile uses 100 ms nominal one-way latency with
deliveries bounded to 80–125 ms (up to 25 ms jitter), 120 FPS rendering, rapid
destination replacement at the maximum 10 Hz intent cadence, and representative
client public-content ship-definition fixtures at speed values of 120 and 420
game units per second. These exercise the same authored `speed` field delivered
in the public content snapshot and authoritative movement state. Under that
profile, ordinary same-trajectory discrepancies remain below the 20-game-unit
severe-correction boundary. Moderate discrepancies are interpolated over at
least 150 ms, preserving the position already rendered at delivery. A rapid
destination reversal can create a larger expected discrepancy because the
remote client continued along the superseded trajectory during transit; that
intent replacement is also interpolated, with correction speed capped at 420
game units per second. When the currently rendered trajectory reaches its known
destination, the authoritative state becomes idle immediately while any remaining
presentation offset settles under the same correction speed bound; this prevents
an arrival update from exposing a release-time snap. An idle update that does not
match the client's extant trajectory still corrects directly, and severe
divergence on an unchanged moving trajectory still corrects decisively as required
by ADR 0012.

The profile is an automated behavior boundary, not a substitute for the deferred
two-client rendered laptop playtest tracked separately in issue #78.
