# Logging

renwspy writes structured JSON logs (`log/slog`) to stdout. The default
level is meant to be left on in production and still be enough to investigate
a player's report: who connected, from where, which game, what they did and
why it ended. Packet-level detail is one setting away.

`RENWSPY_LOG_LEVEL` selects `debug`, `info` (default), `warn` or `error`.

Logs contain client IP addresses and account names (nicks, unique nicks,
profile IDs). Treat them like the database: keep them private (a deployed host
keeps old game service logs for 14 days: [deployment](deployment.md#logs)). Passwords,
password hashes, encrypted passwords and login proofs, players' e-mail addresses, message text, CD keys,
keys, auth tokens (the admin token included) and tickets are never logged at any level. The one
e-mail address logged is an admin's: the admin API's `actor`, which the
[contract](admin-api.md#transport) requires on every change.

## Levels

| Level | Use it for |
| --- | --- |
| `error` | A service failed or stopped: a listener died, the database was unreachable, a migration or startup step failed, a storage call failed. |
| `warn` | Something an operator should look at: a client disconnected for not reading its replies, an IP throttled, refused connections, relay capacity exhausted, a key generated for one run only, a configuration problem found at runtime. |
| `info` | One line per meaningful event (below). Never one per packet. |
| `debug` | Packet flows: GP, search and gstats message names, QR heartbeats and keep-alives, server-browsing list and info requests, NAT negotiation packets, peerchat commands (never their text), UT master packets, web requests, NAS connection tests, service lookups and word checks, relay forwarding and every relay drop with its `reason`. |

Events logged at `info`:

- Startup: each runtime with its listeners; NAT negotiation's `connectivity` (mode, probes, relay address and pool).
- Connections: opened (`conn`, `ip`, `port`, `listener`, `local_port`) and closed (`reason`, `duration_ms`).
- Admission: `connection refused` at `warn` (`ip`, `listener`, `reason`: `address not allowed`, `connection limit`, `per-address connection limit` or `connection attempt rate`), at most once per IP per minute.
- Accounts: users and profiles created or refused (`reason`); GP, search, peerchat, gstats, web and NAS logins accepted or rejected (`reason`); NAS user IDs issued (`nas_userid`); EA accounts and personas linked and pre-auth tickets issued for Rei Nation ([ealink](services/ealink.md#logging)). Throttling is logged at `warn`.
- Buddies: requests, authorizations, removals, blocks; messages sent (`to`, not text); offline messages delivered.
- Master server: servers registered, probed, expired, exited and forgotten; server-browsing list requests (`game`) and refusals.
- NAT negotiation: sessions started, connected, reported and timed out; relay leases opened and released.
- gstats and CD key: game and profile authentication, persistent data stored, snapshots recorded.
- Peerchat: registrations, nick changes, joins, parts, kicks, kills, modes, bans, usermodes and chanprops set or deleted, operator actions.
- UT master: clients identified, servers registered and removed, stats updates (by size).
- Web services: SAKE records created, updated, rated and deleted; files uploaded; ATLAS reports; GameSpy Arcade chat clubs.
- Admin API: `admin change` for every write that succeeded, with `actor` (the hub account, as `X-Revival-Actor` names it), `game` (slug), `feature`, `action` (`create`, `update`, `delete`) and `id`. Never the message text. Refused calls and reads log nothing; a storage failure is `admin call failed` at `error`. At start, `admin api off` when no token is set.

The public stats document (`/api/v1/stats`) logs nothing above `debug`: each
request is a `stats served` line at `debug`.

## Fields

Use these keys consistently, so one player's session can be filtered end to end.

| Key | Meaning |
| --- | --- |
| `runtime` | service group (`master`, `natneg`, `rtnat`, `presence`, `gstats`, `cdkey`, `chat`, `nas`, `utmaster`, `web`, `admin`; `ealink` on its lines), on every runtime line |
| `game`, `game_id` | the catalog gamename and ID a message concerns |
| `conn` | short ID of a TCP connection; every line from that session carries it |
| `ip`, `port` | client address (other ports get their own keys: `local_port`, `query_port`, `relay_port`) |
| `user` | the nick or unique nick the client logged in as; attached to the session's logger at login |
| `profile_id`, `user_id` | GameSpy profile and user numbers |
| `nas_userid`, `gamecd`, `gsbrcd` | a console's NWC user ID, game code and branch code ([nas](services/nas.md)) |
| `nick`, `uniquenick`, `to`, `target` | the other profile in buddy, message and peerchat events |
| `channel` | peerchat channel |
| `server` | registry key of a game server (`<gamename>:<id>:`) |
| `listener` | protocol (`qr`, `sb1`, `sb2`, `natneg`, `rtnat`, `gp`, `search`, `gstats`, `cdkey`, `peerchat`, `utmaster`) |
| `reason` | why something was refused, released or closed |
| `duration_ms` | how long a connection lasted |
| `err` | an error value |

The message (`msg`) is a short event name in lower case, such as `gp login
accepted` or `server expired`; details go in fields, not in the message text.

Services log through the session's logger (`Session.Log`), which already
carries `runtime`, `conn`, `ip` and `port` (and `user` after login), or
through the runtime's logger for events without a session.
