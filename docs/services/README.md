# Services

| Service | Port | Runtime | Page |
| --- | --- | --- | --- |
| QR (query and reporting) | UDP 27900 (prober UDP 16500) | master | [qr.md](qr.md) |
| Server browsing v1 / v2 | TCP 28900 / 28910 | master | [sb.md](sb.md) |
| Server registry | — | master | [registry.md](registry.md) |
| NAT negotiation | UDP 27901 (probe UDP 27902) | natneg | [natneg.md](natneg.md) |
| RT address lookup | UDP 10070 | rtnat | [rtnat.md](rtnat.md) |
| Relay | UDP 23000-23199 | natneg | [relay.md](relay.md) |
| Accounts (shared) | — | own lock | [accounts.md](accounts.md) |
| GP (presence) | TCP 29900 | presence | [gp.md](gp.md) |
| Search | TCP 29901 | presence | [search.md](search.md) |
| gstats (persistent storage) | TCP 29920 | gstats | [gstats.md](gstats.md) |
| Snapshot stats | — | own goroutine | [snapstats.md](snapstats.md) |
| CD key | UDP 29910 | cdkey | [cdkey.md](cdkey.md) |
| Peerchat (IRC) | TCP 6667 | chat | [peerchat.md](peerchat.md) |
| EA account links (for Rei Nation's FESL) | the health listener | — | [ealink.md](ealink.md) |
| NAS (Nintendo Wi-Fi Connection) | TCP 443; connection test on the web listener | nas | [nas.md](nas.md) |
| UT2003/UT2004 master | TCP 28902 | utmaster | [utmaster.md](utmaster.md) |
| Web services | HTTP behind port 80 | — | [web.md](web.md) |

Each page lists the service's messages, state, collaborators, what was
ported from upstream and what differs, and the claims that still need a
retail test.
