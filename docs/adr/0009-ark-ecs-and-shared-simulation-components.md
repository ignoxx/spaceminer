# Ark ECS with shared simulation components

The server and Go client may each use an independent Ark ECS world, but only pure simulation data is shared between them: positions, movement intent, targets, mining state, and other public gameplay state. Server-only authority/secrets, network protobuf messages, client prediction/interpolation, rendering effects, UI, persistence, and artist-facing presentation data remain separate; local Ark entity handles are never used as network IDs.

