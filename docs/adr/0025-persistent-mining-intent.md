# Persistent mining intent

Mining distinguishes the player’s requested state from the server’s currently valid activity. Moving out of range pauses `MiningActive` but preserves `MiningIntent` for the selected asteroid; returning to range may resume mining automatically when all conditions are valid. Selecting a different asteroid clears the mining intent and changes the target without starting mining on the new target. The server atomically applies mining progress so asteroid HP decreases and the miner’s cargo increases together.

This supersedes the earlier re-entry behavior described in ADR 0016.

