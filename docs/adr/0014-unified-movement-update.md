# Unified movement update

Movement start and early stop use the same server movement-state representation rather than separate stop messages. A stop is encoded with the authoritative current position as both start and destination, with speed zero or omitted; clients enter their idle state when no distance remains. Client `MoveTo` commands remain intents, while server movement updates remain authoritative and never trust client-reported current position or speed.

