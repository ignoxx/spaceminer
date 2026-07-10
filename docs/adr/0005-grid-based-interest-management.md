# Grid-based interest management

The world grid is a server-side spatial index used to find candidate entities for each connection’s live interest set; it is not a gameplay instance, server boundary, persistence boundary, or mandatory actor ownership boundary. Exact distance determines relevance rather than cell membership alone, with entities leaving at a configurable margin initially 10% beyond the entry radius to prevent boundary flicker. Connections receive initial state when entering an interest region and then filtered deltas plus enter/leave changes, while persistent exploration knowledge is handled separately.

The maximum interest radius is server-configured for the supported maximum zoom-out and viewport plus margin. Clients may locally cull a smaller subset but cannot request a larger synchronization radius.

The world recalculates each connected player's interest set on every 10 Hz simulation tick using grid candidates followed by exact distance checks. Unchanged membership produces no network message; optimization to a dirtier event-driven scheme is deferred unless profiling demonstrates a need.
