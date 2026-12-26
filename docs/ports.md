# Ports

GameSpy clients dial fixed ports, so these are the defaults and rarely
change; each has a `RENWSPY_*_PORT` setting for testing or a proxy. Open them
in the host firewall (and any provider firewall) for the services you run.

| Port | Proto | Service | Setting |
| --- | --- | --- | --- |
| 27900 | UDP | QR | `RENWSPY_QR_PORT` |
| 16500 | UDP | QR prober (outbound queries; replies return here), on `RENWSPY_QR_PROBER_IP` | `RENWSPY_QR_PROBER_PORT` (0 off) |
| 28900 | TCP | server browsing v1 | `RENWSPY_SB_V1_PORT` |
| 28910 | TCP | server browsing v2 | `RENWSPY_SB_V2_PORT` |
| 27901 | UDP | NAT negotiation | `RENWSPY_NATNEG_PORT` |
| 27902 | UDP | NAT negotiation port probe | `RENWSPY_NATNEG_PORT_PROBE_PORT` (0 off) |
| 10070 | UDP | RT address lookup (Infected, PSP) | `RENWSPY_RTNAT_PORT` |
| 23000-23199 | UDP | relay pool, only with `RENWSPY_RELAY_MODE=relay` or `adaptive` | `RENWSPY_RELAY_FIRST_PORT`, `RENWSPY_RELAY_LAST_PORT` |
| 29900 | TCP | GP | `RENWSPY_GP_PORT` |
| 29901 | TCP | search | `RENWSPY_SEARCH_PORT` |
| 29920 | TCP | gstats | `RENWSPY_GSTATS_PORT` |
| 29910 | UDP | CD key | `RENWSPY_CDKEY_PORT` |
| 6667 | TCP | peerchat | `RENWSPY_PEERCHAT_PORT` |
| 18300 | TCP | FESL (Battlefield 2142) | `RENWSPY_FESL_BF2142_PORT` |
| 443 | TCP | NAS (Nintendo DS sign-in, SSL 3.0), only with its certificate; in Compose a loopback port behind nginx stream or a redirect | `RENWSPY_NAS_BIND`, `RENWSPY_NAS_PORT` ([nas](services/nas.md#listener-and-transport)) |
| 28902 | TCP | UT2003/UT2004 master | `RENWSPY_UTMASTER_PORT` |
| 80 | TCP | web services, through a reverse proxy to `RENWSPY_WEB_PORT` (18121, loopback) | [web](services/web.md) |
| 18120 | TCP | health, stats and admin API, loopback only | `RENWSPY_HTTP_PORT` |
| 55443 | TCP | bundled PostgreSQL, loopback only | `RENWSPY_PG_PORT` |

With `RENWSPY_NATNEG_SECOND_IP`, NAT negotiation also listens on UDP 27901
and 27902 at that address. Two listeners of one protocol may not share a
port; the configuration refuses overlaps, including the relay pool.

## Packet identification

Every service has its own port, so traffic is identified by port. On the
QR port, a datagram starting with `\` is QR version 1, anything else QR
version 2 ([qr](services/qr.md)).
