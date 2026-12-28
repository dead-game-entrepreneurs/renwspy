# NAS (Nintendo Wi-Fi Connection)

Packages `internal/service/nas` (account server, connection test, listener),
`pkg/protocol/nas` (wire format), `pkg/protocol/sslv3` (SSL 3.0 server).
Storage domain: `nas` (`internal/storage/nas.go`, migration `0012_nas.sql`).

## Role

DS games do not talk to GameSpy first. The console's Nintendo Wi-Fi
Connection (NWC) library runs three steps, and only the last is GameSpy:

1. **Connection test.** An HTTP GET to `conntest.nintendowifi.net`. A
   console that cannot resolve or reach it stops with a 5xxxx error before
   any game code runs (a DS reported 52100 when renwspy's DNS did not answer
   the name).
2. **NAS.** HTTPS POSTs to `nas.nintendowifi.net/ac`. The first ever
   (`acctcreate`) hands the console an NWC user ID it keeps in flash; each
   game's sign-in (`login`) trades that ID, the console's password and the
   game's branch code for a GP pre-auth token and a challenge.
3. **GameSpy** on `*.gs.nintendowifi.net`: GP logs in with `\authtoken\`,
   then the usual QR, server browsing, NAT negotiation and gstats.

OpenSpy never served Nintendo consoles, so nothing here is ported from
upstream. The behavior is read from two other NWC revival servers, WiiLink's
[wfc-server](https://github.com/WiiLink24/wfc-server) ("WL" below) and
[dwc_network_server_emulator](https://github.com/barronwaffles/dwc_network_server_emulator)
("DWC"), and written independently; file names cite where each claim was read.

## Listener and transport

| Endpoint | Port | Served by |
| --- | --- | --- |
| `conntest.nintendowifi.net` | HTTP 80 | the [web](web.md) listener behind the reverse proxy (`web.Handlers.Conntest`) |
| `nas.nintendowifi.net` | TCP 443, SSL 3.0 | the `nas` service's own listener (`RENWSPY_NAS_PORT`) |

The NAS runs only with a certificate (`RENWSPY_NAS_SSL_CERT`,
`RENWSPY_NAS_SSL_KEY`); `RENWSPY_SERVICES` left empty enables it once the
certificate is set.

- **SSL 3.0.** The DS opens with an SSL 3.0 ClientHello and is answered
  with `SSL_RSA_WITH_RC4_128_MD5` (WL `nas/tls.go`: the DS hello prefix
  `16 03 00 ...` and its handshake picking suite 0x0004). That is what
  `pkg/protocol/sslv3` speaks ([SSL 3.0](#ssl-30)).
- **Duplicate Host.** DWC sends the `Host` header twice (WL
  `nas/listener.go`, `filterDuplicateHost`; DWC's Apache configuration
  aliases the merged value). Go's HTTP server refuses that, so
  `nas.NewListener` drops repeated `Host` lines from a connection's first
  request head. Keep-alives are off, so there is no second head.
- **Admission.** The listener applies the process's connection limits
  before the handshake; `acctcreate` and `login` also take the per-IP
  authentication rate limit (503 when throttled).
- **Port 443.** The compose stack runs as an unprivileged user with every
  capability dropped, so it cannot bind 443, and the host often serves
  HTTPS sites there. Two ways in:
  - **nginx stream, sharing 443.** nginx's `ssl_preread` reads the
    ClientHello's version without decrypting; a DS offers only SSL 3.0, which
    no browser does, so that version alone picks renwspy. Bind the NAS to
    loopback and take the client address from the PROXY line nginx sends
    (`RENWSPY_NAS_BIND=127.0.0.1`, `RENWSPY_NAS_PORT=18445`,
    `RENWSPY_NAS_PROXY_PROTOCOL=true`):

    ```nginx
    stream {
        map $ssl_preread_protocol $tls_backend {
            SSLv3   127.0.0.1:18445;   # Nintendo DS: renwspy NAS
            default 127.0.0.1:18444;   # the HTTPS sites
        }
        server {
            listen 443;
            ssl_preread on;
            proxy_protocol on;
            proxy_pass $tls_backend;
        }
    }
    ```

  - **A redirect,** when nothing else needs 443 on that address:

    ```sh
    iptables -t nat -A PREROUTING -d 192.0.2.10 -p tcp --dport 443 -j REDIRECT --to-ports 18445
    ```

  `RENWSPY_NAS_PROXY_PROTOCOL` makes every connection start with a PROXY
  protocol v1 line (`PROXY TCP4 <client> <server> <ports>`); without one it is
  closed. Admission and logs use the line's address, so keep the listener
  on loopback (a public one logs a warning: anyone could claim any address).

## SSL 3.0

`pkg/protocol/sslv3` was written for Battlefield 2142's FESL client (EA's
ProtoSSL; upstream `core/SSL/OpenSSL/SSL/SSLTCPDriver.cpp`: "MOHPA uses SSL2,
BF2142 uses SSL3"), whose service has since moved to Rei Nation
([ealink](ealink.md)); the NAS is now its only user here. Go's `crypto/tls`
has no SSL 3.0, so the package implements the server side of RFC 6101 with
only what these clients need:

- record layer (types 20 to 23, version 3.0, 16 KiB fragments);
- full handshake with RSA key exchange: ClientHello (SSL 3.0 form, or the
  SSL 2.0-compatible form of RFC 6101 appendix E), ServerHello with a random
  32-byte session ID, Certificate (the configured chain as given),
  ServerHelloDone; ClientKeyExchange (bare RSA block; a TLS-style 2-byte
  length prefix is tolerated), ChangeCipherSpec, Finished; then the server's
  ChangeCipherSpec and Finished;
- SSL 3.0 key derivation (master secret and key block from MD5/SHA-1), the
  SSL 3.0 record MAC (pad_1/pad_2), and the SSL 3.0 Finished hash;
- cipher suites `SSL_RSA_WITH_RC4_128_MD5` (0x0004) and
  `SSL_RSA_WITH_RC4_128_SHA` (0x0005); the first one in the client's list
  wins;
- the pre-master secret is decrypted with `rsa.DecryptPKCS1v15SessionKey`
  (a bad block continues with a random secret, so the client's Finished
  fails; Bleichenbacher countermeasure); its version bytes are not checked;
- alerts: fatal alerts are sent on errors, close_notify on Close (when the
  writer is idle); warnings other than close_notify are ignored;
- no session resumption (a full handshake every time), no renegotiation
  (a handshake record after the handshake is fatal), no compression.

`Config.TLS`: upstream later served TLS through OpenSSL's `TLS_method`, with
`OPENSPY_SSL_MIN_VER`/`MAX_VER`/`CIPHER_LIST` (read from upstream
`code/core/SSL/OpenSSL/SSL/SSLTCPDriver.cpp`; its comment: BF2142 "has been
updated to support TLS1.2 so SSL3 is dropped", which refers to a patched
client). When `Config.TLS` is set, a client whose ClientHello offers TLS 1.0
or later is handed to `crypto/tls` with that configuration (the bytes already
read are replayed, every record of a ClientHello split across up to 8); SSL
3.0 clients on the same port still get SSL 3.0. This routing is renwspy's
own, covered by tests; the NAS does not set `Config.TLS`.
Without it, such clients are answered with SSL 3.0, which TLS 1.0 clients
that still accept 3.0 negotiate down to (RFC 2246 appendix E; a candidate
with real clients). `Config.TLSCertificate()` gives the
same chain and key for the TLS configuration.

## Certificate

The DS trusts only certificates that chain to Nintendo's CA, but its SSL
library never checks that the certificate which signed the server's is
allowed to sign at all. Every Wii carries a client certificate and key
issued by that same CA, so a server certificate signed with a Wii's client
key is accepted, as long as the server sends the Wii certificate after its
own. The bug was published as "nds-constrain't"
([KaeruTeam/nds-constraint](https://github.com/KaeruTeam/nds-constraint)).

renwspy ships no Nintendo material: the operator brings it. With the Wii
certificate and key in PEM, `make nas-cert WII_CERT=<file> WII_KEY=<file>`
does steps 2 to 4 into `secrets/` (openssl in Docker; the Wii files are
copied there only while signing).

1. Extract the client certificate and its private key from your own Wii,
   and convert both to PEM.
2. Make a 1024-bit RSA key and a certificate request with the common name
   `nas.nintendowifi.net`.
3. Sign the request with the Wii certificate and key, using SHA-1.
4. Write the new certificate, then the Wii certificate, into one PEM file
   (leaf first): `RENWSPY_NAS_SSL_CERT`. The new key is
   `RENWSPY_NAS_SSL_KEY`. Keep both under the secrets directory.

`sslv3.LoadConfig` sends the chain exactly as given and checks only that
the key matches the first certificate. A chain of one certificate starts,
but logs a warning: no console will accept it.

## Connection test

Any GET or HEAD on `conntest.nintendowifi.net` answers 200 with
`Content-Type: text/html`, `X-Organization: Nintendo` and a small HTML page
reading "This is test.html page" (WL `nas/conntest.go`). DWC answered a
bare `ok` with the same header (`nas_server.py`), so consoles appear to
check only the status and the header (candidate).

## Requests

`POST /ac` and `POST /pr`, form-encoded. Every value is base64 in DWC's
alphabet: `.` and `-` for 62 and 63, `*` for padding (WL
`common/encoding.go`). `nas.DecodeValue` also takes standard base64, DWC's
`>` and `?` spellings and a `+` turned to a space by form decoding; keys
starting with `_` (another server's extensions) are dropped. Names
(`ingamesn`, `devname`, `words`) are UTF-16, little-endian from a DS
(`unitcd` 0) and big-endian from a Wii (WL `nas/auth.go`).

Replies are `text/plain`: every value encoded the same way, pairs sorted by
key and joined with `&`, then one NUL byte, since DWC reads the reply as a
C string (WL `nas/auth.go`, `writeAuthResponse`; DWC ended with CRLF
instead). Every reply carries `datetime`, UTC as `YYYYMMDDhhmmss`.

| `action` (any case) | Reply |
| --- | --- |
| `acctcreate` | `retry` 0, `returncd` 002, `userid`: a random unused ID from 1 to 2^43-1 (WL `database/user.go`). Nothing is stored yet: the console sends its password only at login |
| `login` | `retry` 0, `returncd` 001, `locator` `gamespy.com`, `challenge`, `token`. Refused fields: `returncd` 103 (below) |
| `svcloc` | `retry` 0, `returncd` 007, `statusdata` Y; `svc` 9000: `token` and `svchost` `dls1.nintendowifi.net`; 9001: `servicetoken` and that host; anything else: `servicetoken` and `svchost` `n/a` (WL `nas/account.go`). The download server itself is not served yet |
| anything else | HTTP 400 |

`POST /pr` is the name check: `words` holds tab-separated words; the reply
is `returncd` 000 and `prwords` plus `prwordsA`, `C`, `E`, `J`, `K` and `P`,
one `0` (clean) per word. renwspy filters nothing.

### Login fields

A login is refused with `returncd` 103 when (after WL `nas/account.go`):

- `userid` is not a number from 1 to 2^43-1;
- `gamecd` is not four visible characters;
- `unitcd` is missing, or it is 0 (a DS) and `devname` is missing;
- `gsbrcd`, the game's branch code, is under four visible characters, holds
  `\` or `,`, or makes the uniquenick longer than 20. A missing branch code
  is the game code's first three letters and `J` (WL);
- the account exists with another password.

Other fields (`passwd`, `ingamesn`, `macadr`, `lang`, `birth`, `sdkver`,
...) are accepted as sent; only `passwd`, `ingamesn` and `devname` are used.
Storage failures answer HTTP 500.

## Accounts

A console account is stored at its first login, whether its user ID came
from this server or another one (consoles that used other NWC servers keep
their ID):

| Record | Value |
| --- | --- |
| GameSpy user | email `<base32 userid>@nds`, a random password (consoles never sign in with one), partner `RENWSPY_NAS_PARTNER_CODE` |
| `nas_users` row | the NWC user ID, the GameSpy user, SHA-256 of the console's `passwd` |
| GameSpy profile, one per branch code | uniquenick `<base32 userid><gsbrcd>` in namespace `RENWSPY_NAS_NAMESPACE_ID` (WL and DWC build it so; base32 is `0-9a-v`, most significant first); nick: `ingamesn`, else `devname`, else the uniquenick |
| `nas_profiles` row | (user ID, branch code) to the profile |

Later logins check the password (when one was stored) and reuse the
profile, or add one for a new branch code. The nick is set once, at the
profile's creation. Profile IDs are the database's; DS friend codes are
computed by the console from the profile ID and game code, so nothing
here depends on them (WL `common/friend_code.go`; candidate).

The namespace (16) and partner code (0) are renwspy's choice, not
Nintendo's: DS GP logins name neither, and they only scope uniquenicks.

## Tokens

`login` returns `accounts.GenNASTicket`: a pre-auth token like the [EA links'](ealink.md)
and the web services' (base64 JSON with profile, user, expiry and
`"kind":"nas"`), valid for the accounts service's ticket TTL. Its challenge
is eight capital letters taken from the low bytes of the token's RSA
signature: DWC keeps an eight-character challenge (WL `common/strings.go`,
DWC `gs_database.py`) and the base64 signature other tokens use would not
fit.

Eight letters can be guessed, and a token is unsigned JSON anyone can
write, so the accounts service also remembers the NAS tokens it issued
(in memory, until they expire) and refuses any other token marked
`"kind":"nas"`. A restart forgets them; consoles sign in to NAS again before
each GP login, so only a game session spanning the restart is affected.

GP's `\authtoken\` login then works unchanged ([gp](gp.md)): the client's
response is `md5(md5(challenge) + 48 spaces + token + client challenge +
server challenge + md5(challenge))`, the proof the same with the challenges
swapped (WL `gpcm/login.go`, DWC `gs_utility.py`). gstats' `\authp\` with
the token uses the same challenge.

## Host names

[dns.md](../dns.md) lists them. Besides `conntest` and `nas`, DS games
reach GameSpy under `gs.nintendowifi.net` with the usual layout
(`gpcm.gs`, `gpsp.gs`, `natneg1-3.gs`, `<game>.available.gs`,
`<game>.master.gs`, `<game>.ms<N>.gs`, `gamestats.gs`), read from DWC's
QR server and inferred for the rest.

## Not served yet

- **`dls1.nintendowifi.net`** (downloadable content, `POST /download`).
- **gamestats web** (`<game>.gamestats2.gs.nintendowifi.net/<game>/web/...`:
  per-game keys and a SHA-1 token handshake, WL `gamestats/web.go`).
- **SAKE** under `*.sake.gs.nintendowifi.net`; the web service routes only
  `*.sake.gamespy.com`.
- **Wii** (`naswii.nintendowifi.net`): the Wii speaks TLS 1.0 with an SSL
  2.0-style hello and needs its own certificate bug.
- **Bans** (DWC's `returncd` 3913 and 3914).

## Retail tests

Not yet verified against a real console:

- That a DS completes the SSL 3.0 handshake with the Wii-signed chain
  (read from WL `nas/tls.go` and nds-constraint).
- That a client offering TLS 1.0 accepts the SSL 3.0 reply (RFC 2246
  appendix E); no DS client is known to offer TLS.
- The connection test: whether any body works (candidate: only the status
  and `X-Organization` matter), and whether the test request also repeats
  `Host` (nginx answers a repeated `Host` with 400 and logs "client sent
  duplicate host header").
- That nginx's `$ssl_preread_protocol` is `SSLv3` for a DS hello (candidate,
  from the hello's version 3.0).
- The reply format: the NUL terminator, sorted keys and DWC's alphabet
  (WL); DWC sent CRLF and standard base64's `+` and `/`.
- That DWC accepts the 80-odd-character base64 token (DWC issued 83
  characters, WL about 165) and an all-capitals challenge.
- Whether a DS needs `\userid\0\` in GP's `\lc\2\` (WL sends 0 for a DS,
  "workaround for SDK bug"; DWC and renwspy send the real user ID).
- Whether `returncd` 103 for a wrong console password is shown sensibly.
- The `gs.nintendowifi.net` host names other than those read from DWC.
- Friend codes: WL and DWC disagree on the game code's byte order in the
  checksum; if any service ever computes them, test both.
