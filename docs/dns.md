# DNS

Games find GameSpy by name, so a player's resolver (or the console's DNS
setting) must answer these names with `RENWSPY_ADVERTISE_IP`. renwspy does not
serve DNS; use the operator's resolver
([revive-dns](https://github.com/dead-game-entrepreneurs/revive-dns)).

The simplest rule is a wildcard: **`gamespy.com`, `*.gamespy.com`,
`gamespy.net` and `*.gamespy.net`**, plus **`*.nintendowifi.net`** for DS
games. A DS that cannot resolve `conntest.nintendowifi.net` stops with a
52xxx error before the game starts. The names below are the GameSpy SDK's
defaults (`<gamename>` is the game's catalog name); the source is the SDK
and upstream configuration, and individual games may differ (candidate until
a retail test).

| Name | Service |
| --- | --- |
| `<gamename>.master.gamespy.com`, `<gamename>.ms<N>.gamespy.com`, `master.gamespy.com` | QR (UDP 27900), server browsing (TCP 28900, 28910) |
| `<gamename>.available.gamespy.com` | QR availability check (UDP 27900) |
| `natneg1.gamespy.com`, `natneg2.gamespy.com`, `natneg3.gamespy.com` | NAT negotiation (UDP 27901). With `RENWSPY_NATNEG_SECOND_IP`, point `natneg2` at the second address so symmetric NATs can be detected ([natneg](services/natneg.md#adaptive-signals)) |
| `nat.infected.com` | RT address lookup for Infected on PSP (UDP 10070, [rtnat](services/rtnat.md)); not under `gamespy.com`, so a wildcard misses it |
| `gpcm.gamespy.com` | GP (TCP 29900) |
| `gpsp.gamespy.com` | search (TCP 29901) |
| `<gamename>.gamestats.gamespy.com`, `gamestats.gamespy.com` | gstats (TCP 29920) |
| `<gamename>.key.gamespy.com`, `key.gamespy.com` | CD key (UDP 29910) |
| `peerchat.gamespy.com` | peerchat (TCP 6667) |
| `<gamename>.auth.pubsvs.gamespy.com`, `<gamename>.comp.pubsvs.gamespy.com`, `<gamename>.sake.gamespy.com`, `motd.gamespy.com`, `stella.prod.gamespy.com` | web services (HTTP 80 via the reverse proxy, [web](services/web.md)) |
| `www.novalogic.com`, `novalogic.com` | Black Hawk Down (PS2) and Team Sabre ANNOUNCEMENTS (HTTP 80 via the reverse proxy, [announcements](games/blkhwkdnps2/announcements.md)) |
| `conntest.nintendowifi.net` | Nintendo Wi-Fi Connection test (HTTP 80 via the reverse proxy, [nas](services/nas.md#connection-test)) |
| `nas.nintendowifi.net` | NAS, DS sign-in (TCP 443, SSL 3.0, [nas](services/nas.md)) |
| `*.gs.nintendowifi.net` (`gpcm.gs`, `gpsp.gs`, `natneg1.gs` to `natneg3.gs`, `<gamename>.available.gs`, `<gamename>.master.gs`, `<gamename>.ms<N>.gs`, `gamestats.gs`) | GameSpy for DS games, the same services as the `gamespy.com` names (candidate beyond the QR names, [nas](services/nas.md#host-names)) |
| `bf2142-pc.fesl.ea.com` | FESL for Battlefield 2142 (TCP 18300) |
| `ut2004master1.epicgames.com`, `ut2004master2.epicgames.com` (UT2004), `ut2003master1.epicgames.com` (UT2003) | UT master (TCP 28902) |

PC players using renwspy-client, or an executable patched for renwspy, need
no DNS change: the client puts `renwspy.com` in place of `gamespy.com`, and
`*.renwspy.com` already points at the server. Their web requests then name
`*.renwspy.com`, which the web services route as the `gamespy.com` names
([domain aliases](services/web.md#domain-aliases)). Public `*.renwspy.com`
points at the public server only: a self-hosted server needs its players'
DNS (or hosts file) to send `*.renwspy.com` to its `RENWSPY_ADVERTISE_IP`.

Platform checks that come before GameSpy (the PS2's DNAS, for example) are
not part of renwspy.
