# Steam production authentication verification

Production authentication follows Valve's current backend-ticket flow:

- configure one non-secret Web API identity string on both builds; the client
  implementation of `client.TicketSource` passes it to
  `ISteamUser::GetAuthTicketForWebApi`, then waits for
  `GetTicketForWebApiResponse_t`, and returns the callback's ticket bytes;
- the server starts with `-auth steam -steam-app-id <APP_ID>` and
  `-steam-web-api-identity <IDENTITY>` using the same identity, and reads the
  publisher credential only from `STEAM_WEB_API_PUBLISHER_KEY`;
- the server validates the hex-encoded ticket through
  `ISteamUserAuth/AuthenticateUserTicket`, including the matching `identity`
  parameter, and uses the returned 64-bit SteamID;
- persona names are fetched by the server through
  `ISteamUser/GetPlayerSummaries/v2`. A cached value or neutral name is used
  when that presentation-only lookup is unavailable.

Official references: [User Authentication and
Ownership](https://partner.steamgames.com/doc/features/auth?language=english),
[ISteamUserAuth Web API](https://partner.steamgames.com/doc/webapi/isteamuserauth?language=english),
[ISteamUser Web API](https://partner.steamgames.com/doc/webapi/isteamuser?l=english),
and [Web API key authentication](https://partner.steamgames.com/doc/webapi_overview/auth?language=english).

## Manual production check

1. Build the client with its Steamworks SDK adapter for `TicketSource`, launch
   it through Steam, and select the production WebSocket endpoint.
2. Configure the server's AppID and publisher key as above. Confirm the key is
   absent from client files, logs, process arguments, and protocol captures.
3. Connect and confirm the authenticated account ID is stable across restarts,
   the displayed name matches the current Steam persona, and no world state is
   sent before authentication succeeds.
4. Connect the same Steam account from a second client. Confirm the first is
   closed with “session replaced by a newer connection”, the second controls
   the existing ship, and only one ship presence remains.
5. Launch a client with an older compatibility version. Confirm it receives an
   update-required rejection and never enters the universe.
6. Exercise invalid, expired, and replayed tickets in the Steam partner test
   environment and confirm they are rejected without leaking ticket/key data.

Automated tests use local HTTP test doubles and never contact Steam.
