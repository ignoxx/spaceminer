# Bounded slow-client outbound handling

Each client session owns a bounded outbound path so a slow, frozen, or disconnected client cannot accumulate unbounded work or delay world simulation. Replaceable state updates retain only the newest relevant state; stale position, movement, and periodic mining updates are discarded rather than queued.

Important discrete events remain ordered and are retained while the connection is healthy. If that essential outbound data cannot drain within a configured timeout, the server closes the session and relies on normal reconnect and authoritative interest-entry snapshots to recover it.
