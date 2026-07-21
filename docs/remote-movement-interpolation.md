# Remote movement interpolation profile

Remote ships advance from the latest accepted server-authoritative start,
destination, ship speed, and timestamp on every rendered frame. This rendering
cadence is independent of the held-input `MoveTo` publication cap of 700 ms.
Newer movement events replace the active destination immediately, while stale
events remain rejected by their authoritative timestamp.

The automated modest-network profile uses 100 ms nominal one-way latency with
deliveries bounded to 80-125 ms (up to 25 ms jitter), 120 FPS rendering, intent
replacement at the maximum ~0.7 Hz held-LMB cadence, and representative client
public-content ship-definition fixtures at speed values of 120 and 420 game
units per second. These exercise the same authored `speed` field delivered in
the public content snapshot and authoritative movement state.

Unlike the original layered prediction/correction stack (render offset,
forward-position heuristic, per-frame gradual interpolation), the current model
uses a three-bucket drift approach shared by local and remote paths:

- **Tolerated (< 20 game units):** The predicted position is kept; only the
  destination and speed are updated. Ordinary latency at 120 and 420 gu/s
  stays within this band.
- **Gradual reconcile (20-100 game units):** 10 % of the error is applied per
  authoritative update. This replaces the old per-frame interpolation over a
  fixed 150 ms interval.
- **Severe snap (>= 100 game units):** The authoritative position replaces the
  local prediction immediately. This handles recovery, reconnect, and large
  latency spikes.

The model intentionally omits the dedicated idle/mining snap described in
ADR-0012. The MVP does not require exact position matching for stationary
ships; a local overshoot at arrival of up to ~20 game units is tolerated
visually. This is a deliberate deviation from the original ADR text, which
stated "idle/mining ships may be corrected more directly." See the code
comment near `Flight.apply` for the rationale.

New movement-state broadcasts are sent immediately on `startTravel` to every
interested remote session, excluding the moving player who already predicted
locally. Authoritative transitions that arrive in the simulation tick (arrival
at destination, autopilot interruption) are visible to remote observers within
the next periodic `publishDueMovement` tick. The profile is an automated
behaviour boundary, not a substitute for the deferred two-client rendered
laptop playtest tracked separately in issue #78.
