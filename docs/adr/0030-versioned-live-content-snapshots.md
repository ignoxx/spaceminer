# Versioned live content snapshots

Content is compiled and validated into immutable versioned snapshots that can replace the server’s active snapshot at a world-tick boundary without a restart. Authoritative balance changes apply immediately, including to active expeditions, while preserving safety invariants: existing cargo is never deleted when capacity drops, energy/hull clamp to a reduced maximum, and loot-table changes affect only future rolls. Before a newly connected client becomes playable, it receives the active public snapshot; connected compatible clients receive public updates when the snapshot changes. Executable code and new asset bundles continue to ship through Steam, with missing assets rendered as explicit placeholders and update status marked as recommended or required according to compatibility.

This extends the hot-reload scope in ADR 0011 to include validated content snapshots.
