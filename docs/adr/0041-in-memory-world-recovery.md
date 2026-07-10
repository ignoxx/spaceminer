# In-memory world recovery without durable world state

The MVP does not write live world or expedition state to SQLite. A separate, deliberately simple world recovery actor retains one immutable full recovery snapshot taken every 10 seconds; after a `WorldActor` panic, the restarted actor enters recovery, rebuilds its Ark ECS state from the latest snapshot, resynchronizes connected clients, and then resumes queued commands.

To prevent a periodic snapshot from contradicting an already committed sale or similar durable transition, the persistence actor sends the recovery actor a small sequenced patch after commit. Recovery applies patches newer than the snapshot's durable sequence. This exception is limited to transitions where restoring stale live state would duplicate or undo durable account state; it is not a general event log.

SQLite remains the durable authority for permanent account progression. Because the world and recovery actors share one process, a process or host failure may lose active positions, unsold cargo, targets, mining state, asteroid depletion, respawn deadlines, and recent chat history; this is an accepted Early Access MVP trade-off.

During an in-process world recovery, session connections remain open, clients pause world input and prediction behind a synchronization overlay, and the independent global chat remains available. Recovery completes with one full authoritative world snapshot that replaces client network state; exceeding Hollywood's restart limit falls back to normal disconnect and reconnect.
