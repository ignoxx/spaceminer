# Global chat safety floor

Global chat enforces server-configurable message-length and per-account rate limits, with persistent timed mutes and a minimal administrative mute/unmute path. Administrator authority comes from a server-side SteamID allowlist. An authorized administrator selects a player's display name from chat; the client submits the account ID already attached invisibly to that message, and the server independently verifies authorization before applying the action. Active mutes can likewise be listed and selected for unmuting, so operators never type or resolve long SteamIDs or ambiguous display names.

Automatic profanity filtering, player reports, direct messages, a web dashboard, and advanced moderation tooling are deferred while retaining enough server-side control to prevent basic spam and abuse.
