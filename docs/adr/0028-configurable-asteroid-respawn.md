# Configurable asteroid respawn

Depleted asteroids respawn after a configurable cooldown. The in-memory world and recovery actor retain each depletion deadline, then restore the asteroid’s deterministic generated stats and orbital/static behavior and publish a respawn event to interested clients. Depletion deadlines are not written to SQLite for the MVP and reset if the whole server process loses its live state.
