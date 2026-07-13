# Windows-first Steam MVP release gate

This runbook selects one x86-64 Linux VPS with `systemd` and one durable local
volume mounted at `/var/lib/spaceminer`. It does not claim that a host, Steam
depot, AppID, publisher key, or backup target has been provisioned. Those are
release-owner sign-off items.

## Clean builds

Use Go 1.24 or newer. The Linux server is reproducible from a clean checkout:

```sh
make download
make release-server
```

This cross-builds a static `linux/amd64` server, stages validated TOML content,
runs production preflight against a disposable database, excludes source and
development files, and writes `dist/linux-server/SHA256SUMS`.

The Windows client uses Valve's proprietary Steamworks SDK. On a clean
64-bit Windows build machine with Visual Studio Build Tools, first compile the
small reviewed bridge and copy Valve's required redistributable:

```powershell
pwsh release/steambridge/build.ps1 -SteamworksSdk C:\steamworks_sdk
```

Then, from a POSIX shell (Git Bash is sufficient), build and stage the client:

```sh
STEAM_BRIDGE_DLL=dist/windows-client/spaceminer_steam_bridge.dll \
STEAM_API64_DLL=dist/windows-client/steam_api64.dll \
scripts/build-windows-client.sh dist/windows-client
scripts/verify-release.sh dist/windows-client
```

The staged client contains `spaceminer.exe`, the reviewed bridge,
`steam_api64.dll`, and loose `assets/`. It contains no publisher credential.
Launch through Steam with:

```text
spaceminer.exe -auth steam -steam-web-api-identity spaceminer-production -server wss://GAME_HOST/
```

The bridge calls `GetAuthTicketForWebApi`, waits for
`GetTicketForWebApiResponse_t`, keeps the ticket valid for the authenticated
game session, and cancels it when the client closes. Live Steam login still requires a real app,
Steam client, partner configuration, and publisher-side server credential;
the repository cannot automate or attest those external facts.

## Production server

Install the server release at `/opt/spaceminer`, copy
`release/server/spaceminer.service` to systemd, and create root-readable
`/etc/spaceminer/server.env`:

```text
STEAM_APP_ID=<real numeric app id>
STEAM_WEB_API_IDENTITY=spaceminer-production
STEAM_WEB_API_PUBLISHER_KEY=<publisher credential>
```

The unit passes `-production`, Steam auth, an absolute database path, disabled
load metrics, and disabled file watchers. Startup fails before player ingress
unless configuration, Steam settings, content, exact compatibility version,
all known migrations, and SQLite integrity validate. Keep TLS termination and
rate limiting at the host reverse proxy; only the WebSocket listener is public.

Compatible public balance changes do not require a client update. Replace the
complete `content/` tree atomically, retain the prior tree, then send SIGHUP:

```sh
sudo systemctl kill -s HUP spaceminer
```

The server loads and validates a new immutable snapshot and queues it for the
next world-tick boundary. Invalid or incompatible content is rejected while
the previous snapshot remains active. Code, protocol, or required-asset
changes require a Steam build and compatibility-version increase.

## Backup and restore

The database and backup target must be on durable storage. A consistent MVP
backup deliberately uses a short maintenance window:

```sh
sudo systemctl stop spaceminer
sudo scripts/backup-release-data.sh /var/lib/spaceminer/spaceminer.db /backups/spaceminer-$(date +%F-%H%M).tar.gz
sudo systemctl start spaceminer
scripts/verify-restore.sh /backups/FILE.tar.gz /opt/spaceminer
```

`verify-restore.sh` extracts into a disposable directory and runs the real
production preflight without opening ingress. Record the archive checksum,
off-host copy, restore output, operator, and UTC timestamp. Never overwrite the
live database as a restore test.

## Automated and manual smoke

Run the deterministic local gate:

```sh
make release-smoke
make performance-gate
make validate
```

The release smoke exercises login/initial state, expedition lifecycle, mining,
selling, durable progression across repository restart, global chat, reconnect
authority, graceful shutdown, compatible live public content, and
update-required rejection. It also cross-builds the Windows executable and
builds/preflights/scans the Linux package.

After staging to a non-production Steam branch and a disposable restored
database, a release owner must manually repeat the same journey through the
actual Steam client: login, depart, mine, return, sell, chat, disconnect,
reconnect, graceful server restart, persistence check, compatible balance
SIGHUP, and deliberately old-client rejection. Record actual logs and Steam
build IDs. Do not approve release from automated test doubles alone.

Valve requires the Windows Steamworks redistributable beside the executable,
and requires Web API tickets to be obtained with `GetAuthTicketForWebApi` and
verified only by a trusted server with the publisher key. See Valve's official
[Steamworks API overview](https://partner.steamgames.com/doc/sdk/api) and
[ISteamUserAuth reference](https://partner.steamgames.com/doc/webapi/isteamuserauth).
