# Disconnect grace period

An unexpected client disconnect immediately ends interaction and mining, but the ship remains in the live world as inactive and non-interactable for a 60-second configurable grace period. Reconnection during that period restores the last authoritative session state; after expiry, the ship is removed and the latest valid durable account/session state remains authoritative.
