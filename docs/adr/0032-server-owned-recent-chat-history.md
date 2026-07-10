# Server-owned recent chat history

The server retains and owns the latest 100 global chat messages in memory, each with a monotonic server ID and timestamp. On connection, the server delivers this canonical recent history before live messages; clients do not persist a separate local chat history. A full process restart may clear this history; a later moderation/audit retention policy may store more messages without increasing the player-facing history window.
