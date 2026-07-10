# Explicit mining commands

Target selection and mining state are separate concerns. `SelectTarget(asteroidID)` updates the server-owned target and stops any active mining when the target changes; `StartMining` and `StopMining` are separate minimal commands that operate on the server-known target, keeping the wire format small without making command meaning depend on a mutable toggle state.

