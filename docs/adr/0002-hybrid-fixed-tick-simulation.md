# Hybrid fixed-tick simulation

The authoritative world uses a configurable fixed simulation step, defaulting to 10 Hz for the MVP, for continuous mechanics such as travel, mining, radiation, energy, cargo, and asteroid depletion. Clients send intent commands and may predict local presentation, while the server publishes filtered snapshots/deltas and immediate domain events for discrete changes; the simulation and network publication rates remain independently tunable.

When simulation falls behind wall time, the world runs at most two catch-up steps and discards older missed steps rather than entering an unbounded catch-up spiral. Tick overruns are logged and measured by the 100-player load test; deterministic orbital positions continue to derive from authoritative server time.
