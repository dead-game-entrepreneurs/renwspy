# What was ported

renwspy ports the server side of the [OpenSpy](https://github.com/openspy)
organization. Upstream ran each service as its own process talking through
Redis, RabbitMQ, an HTTP web backend, MySQL and MongoDB; renwspy is one
process with PostgreSQL. Redis state became in-memory state under a runtime
lock, AMQP messages became direct calls through small interfaces, and
web-backend calls became storage calls or calls into the accounts service.

| Upstream | renwspy | Notes |
| --- | --- | --- |
| openspy-core `qr`, qr.service | `internal/service/qr`, `registry` | [qr](services/qr.md#upstream) |
| openspy-core `serverbrowsing` | `internal/service/sb` | [sb](services/sb.md#upstream) |
| openspy-core `natneg`, natneg-helper | `internal/service/natneg` | [natneg](services/natneg.md#upstream); the [relay](services/relay.md) is new |
| openspy-core `GP`, `search`, `SharedTasks`; web backend users, profiles, buddies, auth | `internal/service/{accounts,gp,search}` | [accounts](services/accounts.md#upstream), [gp](services/gp.md#upstream), [search](services/search.md#upstream) |
| openspy-core `gamestats`; web backend persist | `internal/service/gstats` | [gstats](services/gstats.md#upstream) |
| openspy-core `cdkey`; web backend CD keys | `internal/service/cdkey` | [cdkey](services/cdkey.md#upstream) |
| openspy-core `peerchat`; web backend peerchat | `internal/service/peerchat` | [peerchat](services/peerchat.md#upstream) |
| openspy-core `FESL`, `core/SSL`; web backend FESL | moved to Rei Nation (`internal/games/bf2142` there); `pkg/protocol/sslv3` here, used by the NAS; `internal/service/ealink` gives Rei Nation's accounts GameSpy profiles | [ealink](services/ealink.md), [SSL 3.0](services/nas.md#ssl-30) |
| openspy-core `utmaster`, `utmaster.xml` | `internal/service/utmaster`, `internal/games/ut200{3,4}` | [utmaster](services/utmaster.md#upstream) |
| webservices, bf2142-stella_stats, bf2142-snapshot-processor, os-gamestats-web, gsa-motd-web | `internal/service/web`, `internal/games/bf2142/stats` | [web](services/web.md#upstream) |
| none: openspy-core has no RT address lookup (`code/CMakeLists.txt`, `docker-compose.yaml`) | `internal/service/rtnat` | new; its wire format is read from client code ([rtnat](services/rtnat.md#upstream)) |
| none: OpenSpy served no Nintendo consoles | `internal/service/nas`, `pkg/protocol/nas` | written from other NWC revival servers ([nas](services/nas.md#role)) |
| OpenSpy's MySQL data (GameTracker, KeyMaster, Peerchat) | `cmd/renwspy-import-openspy` | [import](import.md) |
| web backend `sql/Gamemaster.sql`, `new_games.sql`, `thps_lobbies_tmp.sql` | `internal/catalog/*.tsv` | converted by `tools/convert_catalog.py`; three corrupt rows repaired; Cold Winter (`coldwinter`), "temporarily unavailable" upstream, is served; Squad Command's automatch name (`whtacticspspam`) gets the key its dump row lacks |

## Not ported

- **Client-side projects:** RA3Proxy, bf2142_rendhook, ut3-proxy, sr2_proxy
  and samp-launcher patch or launch games; they keep pointing at whatever
  server their DNS names resolve to.
- **openspy-discord-bot, wireshark-dissectors, sbv1query, gamespy-cmake,
  gsa-chatmonitor:** tooling, not game services.
- **os-serverlist-sync:** imports server lists from other masters into the
  registry. Its engines are described in [sb](services/sb.md) and
  [utmaster](services/utmaster.md); not yet ported.
- **The web backend's admin API** (API keys, CRUD for games, groups,
  usermodes and chanprops): the catalog is code, peerchat settings are set
  by operators in IRC, and maintenance is done in SQL.
- **openspy-core pull request 27** (Sniper Elite leaderboards, closed
  unmerged): renwspy's [sniperelpc](games/sniperelpc/README.md) was written
  from the client instead, with different best-score, overall and paging
  rules.
- **E-mail verification and password reset** (SendGrid): no frontend.
