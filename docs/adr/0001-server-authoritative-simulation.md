# Server-authoritative simulation

The server is authoritative for all shared and persistent gameplay facts, including validated ship state, asteroid state, mining eligibility, radiation, loot, cargo, credits, and depletion. The client may predict only local presentation for responsiveness; it cannot grant rewards, mutate shared objects, or broadcast state directly to other clients, and reconnecting clients must accept the latest valid server state.

