# Interest-entry resynchronization

Movement events are only live updates for clients already interested in an entity. When an entity enters a client’s interest set, or a client reconnects, the server sends the entity’s current movement state—current position, destination, authoritative speed, server tick, and movement state—so the client does not depend on having received historical events.

