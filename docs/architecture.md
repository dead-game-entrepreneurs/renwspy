# Architecture

renwspy revives GameSpy's online services (and the Unreal Tournament
master server, which OpenSpy also ran) for unmodified game clients. It is a Go port of [OpenSpy](https://github.com/openspy)
([what was ported](upstream.md)), laid out like the operator's other revival
servers (Tubisoft, Sol, Quetzal, AngelWare, Rei Nation): one process, shared
services that depend on each other through small interfaces, and per-game
code only where a game needs it.

## Why it differs from Tubisoft and Sol

Those servers run one runtime per title, each on its own block of ports.
GameSpy games share well-known ports (27900, 28910, 29900, ...) and name
themselves inside the protocol with their *gamename*. So renwspy runs one set
of listeners for every game, groups services into runtimes by the state they
share, and keeps the games themselves as data: the embedded
[catalog](../internal/catalog) of 2,816 games and 1,766 lobby groups,
converted from OpenSpy's Gamemaster database ([list by platform](games.md)). Code under
`internal/games/<slug>` exists only for games with their own listeners or
quirks: Battlefield 2142 (stats site), UT2003/UT2004 (master server clients), and
the stats and news of Black Hawk Down and Mortal Kombat: Armageddon (PS2).

## Process

`cmd/renwspy` loads the configuration (`internal/app`, `RENWSPY_*` variables),
the catalog and PostgreSQL (`internal/storage`, migrations applied at start)
and runs `internal/server`, which:

1. creates the one **accounts** service (`internal/service/accounts`) that
   every sign-in path shares: users, profiles, password checks, GP proofs,
   pre-auth tickets and sessions;
2. builds each enabled runtime (below), its services and their adapters
   (`internal/server/adapters.go` fits accounts and storage to each
   service's own interface);
3. binds every listener, then serves them all, plus a loopback HTTP listener
   for `GET /healthz`, `GET /api/v1/stats` ([stats API](stats-api.md)) and,
   with a token, the admin API under `/api/admin/v1` ([admin API](admin-api.md)).

## Runtimes

A runtime (`service.Runtime`) is one group of services sharing one state
lock, `Runtime.Mu`.

| Runtime | Services | Shared state |
| --- | --- | --- |
| `master` | [QR](services/qr.md), [server browsing](services/sb.md) | the [registry](services/registry.md) of game servers |
| `natneg` | [NAT negotiation](services/natneg.md), [relay](services/relay.md) | sessions and relay leases |
| `rtnat` | [RT address lookup](services/rtnat.md) | none |
| `presence` | [GP](services/gp.md), [search](services/search.md) | online profiles, status, buddy notifications |
| `gstats` | [gstats](services/gstats.md) | sessions (data is in PostgreSQL) |
| `cdkey` | [CD key](services/cdkey.md) | none |
| `chat` | [peerchat](services/peerchat.md) | users, channels, keys |
| `nas` (HTTP) | [NAS](services/nas.md) | none (storage and the accounts service only) |
| `utmaster` | [UT master](services/utmaster.md) | UT servers, mirrored into the registry |
| (HTTP) | [web services](services/web.md) | none (storage only) |
| (goroutine) | [snapshot stats](services/snapstats.md) | a queue of completed snapshot IDs (pushed by gstats without its lock) |

- **When the lock is held.** Handlers, UDP handlers, background loops and
  close hooks run with their runtime's lock held.
- **When it is released.** Only around storage calls (`Session.Storage`,
  `Session.Unlocked`) and socket writes. Handlers re-check state after one.
- **Across runtimes.** The accounts service has its own mutex and never
  takes a runtime lock. The UT master publishes into the master registry
  (lock order utmaster then master; master never calls back).
- **Bounded output.** Each TCP connection has a bounded outbox (256 KiB,
  8 MiB for server browsing), so a handler never blocks on a slow client.

## Framework

`internal/service` gives each TCP service a `Protocol` (`Open`, `Read`
without the lock, `Handle` with it, `Close`), sessions with typed per-service
state (`service.State`), the outbox, and `ServeUDP` for datagram services.
`pkg/protocol/<name>` holds wire formats and GameSpy's crypto
(`gsmsalg`, `enctype1`, `enctype2`, `enctypex`, `qr2`, `natneg`, `gp`,
`gstats`, `gsxor`, `peerchat`, `sslv3`, `nas`, `unreal`, `kv`). It is the
module's only public package tree: game clients and tools in other modules
import it, so it never imports `internal/`.

**A shared service never checks a gamename.** Game differences are catalog
data (secret keys, backend flags, availability, default keys, groups),
options, or hooks implemented under `internal/games/<slug>`.

## Admin API

`internal/admin` serves the [admin API](admin-api.md) on the health
listener, only to loopback clients and only with `RENWSPY_ADMIN_TOKEN_FILE`
set. It checks the bearer token and the `X-Revival-Actor` of writes, routes
`/games/{slug}/{feature}` to the feature a game module registered in its
`Registry`, maps errors to the contract's bodies and logs each change. It
knows nothing about any game.

Features belong to the games. `internal/admin/news` is the news feature for
games whose news is a list of posts in the `news` table (`news.Posts`): it
lists, adds, replaces and deletes items and applies a game's `news.Module`,
its descriptor and any extra rules. Each game family supplies its module
and reads the items its own way:

| Module | Games | Read by |
| --- | --- | --- |
| `kombat.NewsModule` | `mkarmps2`, `mkarmpalps2`, `mkdeceptionps2`, `mkdeceppalps2` | the engine's stats site ([news](games/mkarmps2/README.md#news)) |
| `blkhwkdnps2.NewsModule` | `blkhwkdnps2`, `blkhwkdntsps2` | ANNOUNCEMENTS, per language ([announcements](games/blkhwkdnps2/announcements.md#languages)) |

`internal/server/wire.go` registers a game's features where it wires the
game's routes, so `GET /capabilities` lists exactly the games whose news is
served.

## Storage

One PostgreSQL database, one domain per area, each with its interface, its
PostgreSQL and memory implementations and one migration:

| Domain | Migration | Tables |
| --- | --- | --- |
| accounts | `0001_accounts.sql` | users, profiles, buddies, blocks, buddy requests, offline messages |
| persist | `0002_persist.sql`, `0009_snapshot_challenge.sql` | gstats persistent data, keyed data, game snapshots (with their session challenge) |
| cdkeys | `0003_cdkeys.sql` | CD keys, their profiles, per-game rules |
| peerchat | `0004_peerchat.sql` | usermodes, chanprops, operators |
| sake | `0006_sake.sql` | web services: SAKE records, competition, stats sites |
| news | `0008_news.sql`, `0010_news_admin.sql` | operator messages games fetch (announcements, MOTDs) with their language and last change, managed with `renwspy-news` or the admin API |
| clubs | `0011_clubs.sql` | games' player clubs, their members and each profile's last club request ([Midnight Club 3](games/mclub3ps2/README.md#clubs)) |
| nas | `0012_nas.sql` | Nintendo Wi-Fi Connection console accounts and their profile per game ([nas](services/nas.md#accounts)) |
| ea | `0013_ea.sql` (drops `0005_fesl.sql`'s tables) | Rei Nation EA accounts' and personas' GameSpy users and profiles ([ealink](services/ealink.md)) |

Profile and user IDs can be set on insert so an import of OpenSpy's
database keeps the IDs games stored. Passwords are kept as their hex MD5,
which GP's login proof requires ([accounts](services/accounts.md)).

## Adding a game

Most GameSpy games need only a catalog row: add it to
`internal/catalog/games.tsv` (gamename, secret key, query port, backend
flags) and, if it lists lobbies, its groups to `groups.tsv`. A game that
needs its own listener or behavior gets `internal/games/<slug>` with its
options or hook implementations, wired in `internal/server/wire.go`, with
notes in `docs/games/<slug>/`. A game whose news admins should edit
registers its feature there too ([admin API](#admin-api)). Peer-to-peer games that connect through NAT
negotiation connect directly, as with OpenSpy; the optional
[relay](services/relay.md) stays off until a game is confirmed to work through it.
