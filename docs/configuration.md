# Configuration

All settings are `RENWSPY_*` environment variables, read at start. Compose
passes them from `.env` ([.env.example](../.env.example)). Durations use Go
syntax (`90s`, `10m`, `6h`); an unset or empty optional setting keeps its
default.

## Process

| Variable | Default | Meaning |
| --- | --- | --- |
| `RENWSPY_ADVERTISE_IP` | required | IPv4 address players reach |
| `RENWSPY_BIND_IP` | `0.0.0.0` | Address the game listeners bind |
| `RENWSPY_ALLOWED_CIDRS` | `0.0.0.0/0` | IPv4 networks allowed to connect |
| `RENWSPY_MAX_CONNECTIONS`, `RENWSPY_CONNECTIONS_PER_IP` | 8192, 64 | TCP connection limits |
| `RENWSPY_SERVICES` | all (FESL and NAS only with a certificate) | Comma-separated: `qr`, `sb`, `natneg`, `rtnat`, `gp`, `search`, `gstats`, `cdkey`, `peerchat`, `fesl`, `nas`, `utmaster`, `web` |
| `RENWSPY_DATABASE_URL` | required (Compose sets the bundled one) | PostgreSQL URL; password in `PGPASSWORD` |
| `RENWSPY_HTTP_BIND`, `RENWSPY_HTTP_PORT` | `127.0.0.1`, 18120 | Health, stats and admin API listener |
| `RENWSPY_WEB_BIND`, `RENWSPY_WEB_PORT` | `127.0.0.1`, 18121 | Web services listener |
| `RENWSPY_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` ([logging](logging.md)) |

## Admin API

| Variable | Default | Meaning |
| --- | --- | --- |
| `RENWSPY_ADMIN_TOKEN_FILE` | unset (API off: every `/api/admin/v1` path answers 404) | File holding the bearer token for the [admin API](admin-api.md) on the health listener: at least 32 characters, surrounding whitespace trimmed. A shorter or unreadable file stops the server at start ([deployment](deployment.md#admin-api)) |

The API lists a game only while its news is served: Black Hawk Down's with
`RENWSPY_BHD_NEWS`, each Mortal Kombat game's with its `_STATS` switch,
and none without the `web` service.

## Accounts

| Variable | Default | Meaning |
| --- | --- | --- |
| `RENWSPY_PREAUTH_KEY_FILE` | generated per run | RSA key signing pre-auth tickets (PEM PKCS#1/PKCS#8, or base64 DER as upstream) |
| `RENWSPY_PASSWORD_KEY_FILE` | unset (MD5 only) | 32-byte key (raw, hex or base64) encrypting passwords for proofs that need them ([accounts](services/accounts.md#passwords)) |
| `RENWSPY_SESSION_TTL` | `6h` | Auth session lifetime |

## Master server, NAT negotiation and relay

| Variable | Default | Meaning |
| --- | --- | --- |
| `RENWSPY_SB_PREFER_NATNEG` | `true` when natneg is enabled here, else `false` | List servers that report `natneg=1` for NAT negotiation even when probed reachable ([sb.md](services/sb.md#reachability)); `false` is upstream's behavior |
| `RENWSPY_QR_PROBER_IP` | `RENWSPY_NATNEG_SECOND_IP`, else `RENWSPY_BIND_IP` | Address the QR prober sends from; must differ from the master's ([qr.md](services/qr.md#prober)) |
| `RENWSPY_QR_EXPIRE_SCAN`, `RENWSPY_QR_EXPIRE_IDLE`, `RENWSPY_QR_TTL` | `60s`, `420s`, `600s` | How often idle servers are checked, when one is delisted, when it is forgotten |
| `RENWSPY_SB_PUSH_KEYS` | `false` | Send the catalog's default keys after the first list (upstream never did) |
| `RENWSPY_NATNEG_SECOND_IP` | unset | Second local IPv4 for full NAT type detection |
| `RENWSPY_NATNEG_SKIP_ERT` | `false` | Skip the reachability tests |
| `RENWSPY_RELAY_MODE` | `direct` (relay off, as OpenSpy) | `relay`, `adaptive` or `direct` ([relay](services/relay.md)) |
| `RENWSPY_RELAY_ADVERTISE_IP`, `RENWSPY_RELAY_BIND_IP` | the advertise and bind addresses | Relay addresses |
| `RENWSPY_RELAY_FIRST_PORT`, `RENWSPY_RELAY_LAST_PORT` | 23000, 23199 | Relay pool |
| `RENWSPY_RELAY_IDLE_TIMEOUT` | `60s` | Releases an idle relayed pair |

## Presence, stats and chat

| Variable | Default | Meaning |
| --- | --- | --- |
| `RENWSPY_GP_IDLE_TIMEOUT` | `6h` | Closes a silent GP connection |
| `RENWSPY_GP_OFFLINE_MESSAGES` | 50 | Offline messages kept per profile (-1 off) |
| `RENWSPY_GSTATS_KEEPALIVE`, `RENWSPY_GSTATS_IDLE_TIMEOUT` | `600s`, `1h` | gstats keep-alive and idle limit |
| `RENWSPY_GSTATS_CDKEY_FALLBACK_PROFILE` | 0 (off) | Profile a failed CD key login signs in as |
| `RENWSPY_CDKEY_ENFORCE` | `false` | Refuse unknown keys for games whose rule says so |
| `RENWSPY_PEERCHAT_SERVER_NAME` | `Matrix` | Name in peerchat's welcome lines |

## FESL, NAS and the UT master

| Variable | Default | Meaning |
| --- | --- | --- |
| `RENWSPY_FESL_SSL_CERT`, `RENWSPY_FESL_SSL_KEY` | unset | PEM certificate chain and RSA key for FESL ([fesl](services/fesl.md)) |
| `RENWSPY_FESL_TLS` | `false` | Hand clients offering TLS to Go's TLS server |
| `RENWSPY_FESL_STRCRYPT_KEY` | unset | RSA key for saved-login strings |
| `RENWSPY_FESL_BF2142_TOS_PATH` | unset | Terms-of-service text |
| `RENWSPY_FESL_BF2142_MESSAGING_HOST`/`_PORT`, `RENWSPY_FESL_BF2142_THEATER_HOST`/`_PORT` | unset | Hello reply fields |
| `RENWSPY_NAS_SSL_CERT`, `RENWSPY_NAS_SSL_KEY` | unset | PEM chain (leaf, then the Wii certificate that signed it) and RSA key for the DS account server ([nas](services/nas.md#certificate)) |
| `RENWSPY_NAS_BIND`, `RENWSPY_NAS_PORT` | `RENWSPY_BIND_IP`, 443 | NAS listener; an unprivileged container needs a high port behind nginx stream or a redirect ([nas](services/nas.md#listener-and-transport)) |
| `RENWSPY_NAS_PROXY_PROTOCOL` | `false` | Read the client address from a PROXY protocol v1 line (nginx stream with `proxy_protocol on`); keep the NAS on loopback then |
| `RENWSPY_NAS_NAMESPACE_ID`, `RENWSPY_NAS_PARTNER_CODE` | 16, 0 | Namespace and partner code of console profiles |
| `RENWSPY_UTMASTER_MOTD`, `RENWSPY_UTMASTER_COMMUNITY_MOTD` | built-in | UT news text |

## Web services

| Variable | Default | Meaning |
| --- | --- | --- |
| `RENWSPY_WEB_AUTH_KEY_FILE` | generated per run | RSA key signing AuthService certificates and decrypting passwords |
| `RENWSPY_WEB_PEER_KEY_FILE` | generated per run | Peer key pair given to clients in certificates |
| `RENWSPY_WEB_AUTH_TOKEN_EXPIRY` | `1h` | `LoginPs3Cert` token lifetime |
| `RENWSPY_WEB_PS3_PROFILE_ID` | 0 (refuse) | Profile `LoginPs3Cert` signs in |
| `RENWSPY_WEB_SAKE_MAX_FILE` | 16 MiB | SAKE upload limit |
| `RENWSPY_WEB_GSA_PRODUCT_ID`, `RENWSPY_WEB_GSA_STATIC_DIR` | 60, unset | GameSpy Arcade product and download files |
| `RENWSPY_WEB_DOMAIN_ALIASES` | `renwspy.com=gamespy.com` | Domains routed as other domains, `from=to` pairs separated by commas, `off` for none ([domain aliases](services/web.md#domain-aliases)) |
| `RENWSPY_THUG2_MOTD` | `true` | Tony Hawk's Underground 2's `motd.dat`, which the game needs to go online: the newest post stored with `renwspy-news` or the [admin API](admin-api.md), or a built-in welcome ([thps6pc](games/thps6pc/README.md)) |
| `RENWSPY_BF2142_STATS`, `RENWSPY_BF2142_STATS_POLL` | `true`, `30s` | BF2142 stats site and snapshot processing |
| `RENWSPY_BHD_NEWS` | `true` | Black Hawk Down ANNOUNCEMENTS, from messages stored with `renwspy-news` or the [admin API](admin-api.md) (a built-in welcome when a game has none; [announcements.md](games/blkhwkdnps2/announcements.md)) |
| `RENWSPY_BHD_STATS` | `true` | Black Hawk Down leaderboards, rank slots and snapshot processing ([leaderboards.md](games/blkhwkdnps2/leaderboards.md)) |
| `RENWSPY_MKA_STATS` | `true` | Mortal Kombat: Armageddon match stats and its stats site (rankings, player stats, news from `renwspy-news` or the admin API); `false` serves OpenSpy's stub pages ([mkarmps2](games/mkarmps2/README.md)) |
| `RENWSPY_MKA_PROOFS` | `true` | Count a Mortal Kombat: Armageddon report only when its `aut_0` proves its sender (needs `RENWSPY_PASSWORD_KEY_FILE`; [proofs](games/mkarmps2/README.md#proofs)) |
| `RENWSPY_MKD_STATS` | `true` | Mortal Kombat: Deception match stats and its stats site; `false` serves OpenSpy's stub pages ([mkdeceptionps2](games/mkdeceptionps2/README.md)) |
| `RENWSPY_MKD_PROOFS` | `true` | Count a Mortal Kombat: Deception report only when its `auth_0` proves its sender (needs `RENWSPY_PASSWORD_KEY_FILE`) |
| `RENWSPY_SVR06_STATS` | `true` | WWE SmackDown! vs. RAW 2006 match records, its My Record slot and rankings pages ([smackdn2ps2](games/smackdn2ps2/README.md)) |
| `RENWSPY_MC3_STATS` | `true` | Midnight Club 3: DUB Edition stats from gstats snapshots and its `customgamequery.asp` leaderboards ([mclub3ps2](games/mclub3ps2/README.md)) |
| `RENWSPY_MC3_CLUBS` | `true` | Midnight Club 3: DUB Edition clubs on `clanquery.asp` ([clubs](games/mclub3ps2/README.md#clubs)) |
| `RENWSPY_SNIPER_STATS` | `true` | Sniper Elite (PC) mission bests from gstats snapshots and its `score.asp` and `mission.asp` leaderboards ([sniperelpc](games/sniperelpc/README.md)) |
| `RENWSPY_SNIPER_PROOFS` | `true` | Count a Sniper Elite run only when its `auth_0` proves its sender (needs `RENWSPY_PASSWORD_KEY_FILE`) |
| `RENWSPY_THUG_STATS` | `true` | Tony Hawk's Underground 1 and 2 (PC) level bests, ratings and the `thugpc/` and `thug2pc/` leaderboards ([stats](games/thps5pc/README.md#stats)) |
| `RENWSPY_THUG_PROOFS` | `true` | Count a THUG round only when every signed-in player's `auth_<n>` proves them (needs `RENWSPY_PASSWORD_KEY_FILE`) |
| `RENWSPY_SQUADCMD_STATS` | `true` | Warhammer 40,000: Squad Command (PSP) match stats and its `toplist.asp` and `proxlist.asp` ranking pages ([whtacticspsp](games/whtacticspsp/README.md)) |
| `RENWSPY_SQUADCMD_PROOFS` | `true` | Count a Squad Command result only when every named player's `auth_<n>` proves them (needs `RENWSPY_PASSWORD_KEY_FILE`) |
| `RENWSPY_SNAPSTATS_POLL` | `30s` (else `RENWSPY_BHD_STATS_POLL`) | Sweep for gstats snapshots the [stats processor](services/snapstats.md) was not pushed |

Ports are listed in [ports.md](ports.md).
