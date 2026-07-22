# Remote movement interpolation profile

Remote ships advance from the latest accepted server-authoritative start,
destination, ship speed, and timestamp on every rendered frame. This rendering
cadence is independent of the held-input `MoveTo` publication cap of 100 ms.
Newer movement events replace the active destination immediately, while stale
events remain rejected by their authoritative timestamp.

The automated modest-network profile uses 100 ms nominal one-way latency with
deliveries bounded to 80-125 ms (up to 25 ms jitter), 120 FPS rendering, intent
replacement at the maximum ~1.4 Hz held-LMB cadence, and representative client
public-content ship-definition fixtures at speed values of 120 and 420 game
units per second. These exercise the same authored `speed` field delivered in
the public content snapshot and authoritative movement state.

Unlike the original layered prediction/correction stack (render offset,
forward-position heuristic, per-frame gradual interpolation), the current model
uses a three-bucket drift approach for remote presentation:

- **Tolerated (< 20 game units):** The predicted position is kept; only the
  destination and speed are updated. Ordinary latency at 120 and 420 gu/s
  stays within this band.
- **Gradual reconcile (20-100 game units):** 10 % of the error is applied per
  authoritative update. This replaces the old per-frame interpolation over a
  fixed 150 ms interval.
- **Severe snap (>= 100 game units):** The authoritative position replaces the
  local prediction immediately. This handles recovery, reconnect, and large
  latency spikes.

The controlled local ship snaps to an authoritative idle position so camera,
targeting, and mining calculations cannot retain presentation drift. Remote
ships may retain a small stationary visual offset to avoid a visible arrival
snap; moderate and severe idle divergence still reconciles or snaps.

New movement-state broadcasts are sent immediately on `startTravel` to every
interested remote session, excluding the moving player who already predicted
locally. Authoritative transitions that arrive in the simulation tick (arrival
at destination, autopilot interruption) are visible to remote observers within
the next periodic `publishDueMovement` tick. The profile is an automated
behaviour boundary, not a substitute for the deferred two-client rendered
laptop playtest tracked separately in issue #78.
