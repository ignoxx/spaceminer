# Logical game units with quantized wire coordinates

World geometry, movement, ranges, and gameplay sizes use logical game units that are independent of source-image resolution and display pixels. The renderer maps an asset to a chosen game-unit size, so changing art resolution or a player’s screen resolution does not change gameplay geometry.

Server and client presentation calculations may use floating-point values, while positions and destinations crossing the Protobuf boundary are signed 32-bit integers quantized to one tenth of a game unit. A single shared conversion keeps the network representation precise, compact, and consistent without introducing a fixed-point simulation system.
