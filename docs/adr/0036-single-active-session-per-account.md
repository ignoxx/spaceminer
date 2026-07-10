# One active session per account

An account has exactly one active game session. On successful authentication of a newer connection, the server atomically transfers command authority to it, notifies and closes the former connection, and rejects any subsequent commands from that former session.

The account’s existing ship presence is retained rather than duplicated. This prevents conflicting movement, mining, and progression updates while allowing a player to recover cleanly from a stale connection or launch on another device.
