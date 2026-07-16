# Development capture

The connected development client can produce a lightweight, agent-readable
record of a play session without recording every frame:

```sh
make run-client CLIENT_ARGS="-capture-dir dev-captures/test-run -capture-interval 5s"
```

The output directory contains:

- `timeline.jsonl`: one compact record per local action, important state
  transition, visual checkpoint, or severe movement-correction anomaly.
- numbered PNGs: the actual fully rendered screen at startup, at the requested
  interval, after important UI/game-state transitions, and after severe
  movement corrections.

Actions such as ordinary movement remain JSONL-only. This keeps the record
small while each checkpoint still links to the exact PNG filename and includes
viewport, player position, entity counts, mining/docking status, and major UI
open/closed state and station tab. A five-second interval is the default; increase it for long
sessions on constrained machines.

This is a development observation aid, not an exhaustive UI test or a gameplay
replay. It records rendered output and selected client-visible state but does
not synthesize input.

## Production boundary

Capture is opt-in and only implemented in non-production builds. The Windows
release script builds with `-tags production`; in that build the capture flags
are absent and the capture implementation is replaced by an inert stub that
does not create files or directories.
