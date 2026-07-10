# Asynchronously persisted account progression

Credits, ships, discoveries, achievements, lifetime score, exploration progress, and permanent statistics are persistent account state. Once the authoritative world validates an operation, it applies and reports the result immediately, then sends an asynchronous save intent to the persistence actor; SQLite latency never delays gameplay or client confirmation.

Economy operations that could duplicate value on retry, such as selling cargo or purchasing a ship, carry a server-generated operation ID recorded in the same transaction. Retrying an existing ID returns its prior result rather than applying it again. Expected database failures are logged and retried asynchronously instead of panicking the persistence actor; naturally unique progression such as discoveries and achievements uses database uniqueness constraints.

The in-process world and recovery actor remain authoritative while the server runs. A full process or host failure may lose live state and any already-visible account operation that had not yet reached SQLite; this is an accepted Early Access MVP trade-off.
