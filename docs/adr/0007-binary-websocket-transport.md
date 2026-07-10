# Binary WebSocket transport

The MVP uses binary WebSocket frames for the canonical client/server connection, including desktop clients and a possible future browser client. This keeps one transport path for the one-month MVP, works naturally with TLS and standard web infrastructure, and avoids maintaining a separate raw-TCP implementation; message efficiency will come from binary schemas and filtered deltas rather than a second transport.

Native WebSocket control frames provide liveness and latency measurement, not gameplay messages. The server sends a ping every 10 seconds and treats a session as lost after 30 seconds without a pong; the client sends a small timestamped ping about every two seconds to calculate and display round-trip latency. These intervals remain server/client configuration defaults rather than protocol semantics.
