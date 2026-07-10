# Protocol Buffers wire format

Protocol Buffers is the canonical message format inside binary WebSocket frames. The `.proto` schemas are the engine-agnostic protocol contract; generated types are kept at the transport boundary and mapped into server or client domain models so a future move from Ebitengine to another client technology does not require changing the game protocol.

Field numbers are never renumbered, reused, or given a different meaning; removed fields are reserved. This inexpensive discipline prevents accidental misdecoding, while the server deliberately avoids protocol adapters and accepts only its configured current client boundary.
