# TOML-authored content with runtime validation

Human-authored game content lives in small TOML files under `content/src/`: public, client-safe definitions are separate from server-only rules such as hidden loot probabilities, while visual and audio source files live in `content/assets/`. Files are grouped by meaningful game object, such as a ship or asteroid family, rather than put in one large document or fragmented by individual field.

For the MVP, server code reads, validates, and constructs the live content snapshot directly; no separate compiler executable or checked-in `content/generated/` artifacts are required. A directory watcher on `content/src/` debounces edits, validates the complete content set, and activates only a valid snapshot at the next world-tick boundary; an invalid edit logs its errors while the prior snapshot stays live. A future editor must use this same source format and validation path rather than introduce a second content system.
