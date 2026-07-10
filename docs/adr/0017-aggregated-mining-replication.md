# Aggregated mining replication

The server evaluates mining continuously on its fixed simulation clock but publishes aggregated progress updates rather than one message per damage or loot unit. Cargo and loot changes are private to the mining account, shared clients receive only relevant asteroid/mining state, and discrete events such as mining start/stop, discoveries, out-of-range cancellation, and asteroid depletion are published immediately; interest-entry and reconnect snapshots provide current state without replaying history.

