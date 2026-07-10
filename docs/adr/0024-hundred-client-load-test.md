# 100-client load-test gate

The MVP is not multiplayer-ready until a headless bot harness can connect 100 clients through the real WebSocket/Protobuf protocol and exercise movement, targeting, mining, interest transitions, chat, and reconnects in a concentrated area. The test must measure world-tick overruns, actor/mailbox pressure, per-client bytes, event latency, SQLite commit latency, and client rendering performance with 100 visible players.

On an agreed reference desktop, the client must sustain 120 FPS at 2560×1440 with 100 nearby visible players and representative MVP asteroid and visual effects. The reference hardware is recorded when selected; this is a benchmark target, not a claim that every player machine will reach it.
