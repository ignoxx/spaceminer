# Steam session-ticket authentication

The Steam client may read its local SteamID for display or diagnostics, but the server authenticates the connection using a Steam Web API session ticket obtained through `GetAuthTicketForWebApi` and validated server-side with `AuthenticateUserTicket`. The verified SteamID maps to an internal account; Steam publisher credentials never reach the client, and authentication is isolated behind an identity-provider interface.

For the Steam-only MVP, the public display name is the account's current Steam persona name rather than a separate game username. After authentication, the server retrieves the persona name from Steam and caches the last-known value; if Steam is temporarily unavailable it uses the cached value, or a generated neutral fallback when none exists. Display names are presentation data only: identity and authorization always use the internal account ID and verified SteamID.
