# Hollywood actor topology with role-specific supervision

The server uses Hollywood actors with one `WorldActor` as the sole owner of the server Ark ECS; session actors own WebSocket connections and backpressure, while dedicated actors own persistence, global chat, and in-memory world recovery. Application state crosses these boundaries only through immutable messages rather than shared mutable access.

Failure policy follows resource ownership: the world restores from recovery and resynchronizes clients, persistence restarts and reopens SQLite, recovery restarts empty, the acceptor restarts without replacing healthy sessions, chat restarts with empty volatile history, and a failed client session closes its socket so that client reconnects cleanly.
