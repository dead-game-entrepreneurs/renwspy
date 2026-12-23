# Club Penguin: EPF – Herbert's Revenge (DS)

Game code `CY9E` (USA). Nintendo DS, NitroSDK with DWC
`[SDK+NINTENDO:DWC-DL5.3.30002.20100126.1603_TWLDWC-DL_5_3_PATCH2]`,
`[SDK+NINTENDO:WiFi3.3.30001.200910291651]` and `[SDK+UBIQUITOUS:SSL]`.

Everything below is **read from client code**: the retail ROM was loaded in
Ghidra 12.1.4 with NTRGhidra (ARM9 plus all 227 overlays, SDK compression
undone) and the functions named here were decompiled. Addresses are ARM9
main memory unless prefixed `ovNNN:` (NTRGhidra's `overlay_d_NNN`). Nothing
here has been observed against a server yet; open items are listed under
[Retail tests](#retail-tests).

## Summary

The game does **not** use GameSpy. No `*.gs.nintendowifi.net` host, GP,
QR2, server browsing or NAT negotiation code is linked. It has three online
paths, all HTTPS through the SDK's NHTTP client:

| Path | Where | Server | Uses NWC for |
| --- | --- | --- | --- |
| DWC sign-in | main ARM9 | `conntest.nintendowifi.net`, `nas.nintendowifi.net` | itself |
| Club Penguin coin/progress upload | `ov000` | `https://console.clubpenguin.com/submit_uk.php` | NAS login + `SVCLOC` token |
| Disney DGamer (avatars, friends, chat, honors, gifts) | `ov001`–`ov008` | `https://home.disney.go.com/dgamer/dynamic/config?id=904839`, then hosts from that config | NAS login + `SVCLOC` token |

Local-only networking (not internet): DGamer ad-hoc/wireless modes
(`DGamer::AdhocMode`, `WirelessMode`) and a DS Download Play child,
`/multiboot/jackhammer-signed.srl`.

## DWC (main ARM9)

Standard DWC, matching what renwspy's [nas](../../services/nas.md) already
serves:

- `0200c620`: connection test, `http://conntest.nintendowifi.net/`.
- `0200b280`: NAS URL by server type: 0 `nas.test`, 1 `nas`, 2 `nas.dev`
  (`.nintendowifi.net/ac`).
- `0200b138`: form fields `action` (`acctcreate`, or `login` + `gsbrcd`),
  the common fields from `0200b490` (`userid`, `passwd`, ...,
  `User-Agent: Nitro WiFi SDK/%d.%d`), `iswfc=Y` when flagged, and
  `ingamesn` (UTF-16, sent only when non-empty).
- `0200afa0`: login reply. Reads `returncd`, then `token`, `locator`,
  `challenge`, `datetime` and the `Set-Cookie` header (kept, 0x41 bytes).
  `returncd` < 100 is success; `040` takes a second success path (state 2
  instead of 1, meaning not yet identified).
- Error codes shown to the player: NAS `returncd` + 20000 (the game has
  messages for 20101, 20108, 20110), HTTP status + 23000.
- `0200e5b4` / `0200cf48` / `0200d174`: service locator. POSTs
  `action=SVCLOC&svc=<type>` plus the common fields; an empty `type` becomes
  `"0000"`. The reply needs HTTP 200, `returncd` < 100 (else error
  -24000 - `returncd`), then `svchost` (0x40), `servicetoken` (300 bytes)
  and `statusdata` (`Y` = available). Both callers below pass an empty type,
  so they send **`svc=0000`**, which renwspy answers with `servicetoken` and
  `svchost=n/a`.

## Club Penguin upload (`ov000`)

UI: "Wi-Fi" menu → Club Penguin account (username/password), "Upload coins".
Strings `WIFI_CP_ACCOUNT`, `WIFI_COIN_UPLOAD_*`, `WIFI_SVL_SERVER_DOWN`.

1. `ov000:02171914` runs DWC sign-in, then `SVCLOC` (`svc=0000`), and hands
   `servicetoken` to the uploader. `svchost` is passed along but the upload
   URL is hard-coded.
2. Each request is an NHTTP POST of form fields
   (`ov000:02170980`, application/x-www-form-urlencoded) to
   `https://console.clubpenguin.com/submit_uk.php`, pinned to a single root
   CA, *GTE CyberTrust Global Root* (`ov000:021bd1a0`).

| `RequestID` | Builder | Extra fields |
| --- | --- | --- |
| `8` (login) | `ov000:0210fb04` | `UserName`, `Password` |
| `1` (progress) | `ov000:0210feb0` | `UserName`, `Password`, `ProgressionData` = 0x240 bytes of save data as lowercase hex |
| `2` (coins) | `ov000:02110480` | `UserName`, `Password`, `Amount` (decimal) |
| `10` (items) | `ov000:021108ec` | `UserName`, `Password`, `Length` = `12`, `Items` = 12 chars of `0`/`1` |

Every request also carries `SessionID` (six bytes printed as
`%02x%02x%02x%02x%02x%02x`, which looks like the console MAC),
`SVLToken` (the svcloc `servicetoken`) and `ProductID` (a runtime global).
`ov000:0210f88c` reads the reply body as a decimal integer status (the
values are not mapped yet).

## DGamer (`ov001`–`ov008`)

Disney's DS social layer, "DGamer v1.42.20" (`ov001`). The embedded
`/DGamer/GameData/dgamer.xml` (NitroFS) gives `gamename`, `cmsid=206620`,
`ggid=0x00400583` and:

```xml
<config LoadFromRom="false" configFile="dsconfig.xml"
        configURL="https://home.disney.go.com/dgamer/dynamic/config?id=904839"/>
```

`ov001:0207e974` maps `LoadFromRom` to a flag, `configFile` and
`configURL` to strings. With the flag false the config is always fetched.

### Connect sequence (`ov003:020e6794`, states 0x0b–0x1e)

| State | Function | Does |
| --- | --- | --- |
| 0x0b–0x0e | `020e8950`… | DWC init, NHTTP start, connect to the AP |
| 0x0f | `020e8b3c` | DWC NAS login, then `SVCLOC` (`svc=0000`) |
| 0x10 | `020e8bc4` | wait for svcloc |
| 0x11 | `020e8bfc` | GET `configURL` (or read `configFile` when `LoadFromRom`), parse `<config>` |
| 0x12 | `020e8d40` | local profile step |
| 0x13 | `020e8db4` | log in to `authServer` |
| 0x14 | `020e9154` | start REST syncs |
| 0x16 | `020e91d0` | GEM session (TCP) plus profile/DNA/quest/backpack/sync requests, each with a timeout |
| 0x1e | `020e6938` | map failures to messages (`WIFI_ERROR_*`, `WiFiError_*`) |

### Config keys (`ov003:020ef7fc`)

Read from the fetched `<config>`: `ggid`, `authServer`, `gemServer`,
`gemPort`, `gemUseSSL`, `profileURL`, `moderationURL`, `cmsInfoURL`,
`giftSendURL`, `allFriendsURL`, `dxdProfileURL`, `dxdDNameURL`,
`dxdAvatarURL`, `assetRootURL`, `lbGetTopURL`, `lbGetUserURL`, `poll`
(`generalid`, `gameid`, `requestURL`, `submitURL`), `statsSetURL`, `stage`,
`regEmailURL`, `tokenGetURL`, `tokenRedeemURL`, `profileSyncURL`,
`friendsTrueSyncURL`, `friendsSyncURL`, `friendsGetURL`, `avatarSyncURL`,
`avatarGetURL`, `avatarCreateURL`, `giftSyncURL`, `systemMessage`
(`halt`, `display`), `eventSetURL`, `secretGetURL`, `tokenStatusURL`,
`gemProfileAddData`, `honorsBadgeCountURL`, `game`/`lbid`, `quest`, the
GEM service names (`questServiceName`, `eventServiceName`,
`backpackServiceName`, `chatServiceName`, `mypageServiceName`,
`sbServiceName`, `profileServiceName`, `translatorServiceName`,
`stickerServiceName`), `misc1`–`misc3`, `SecretAdhocRegURL`,
`FriendsTrueSyncAdhocUrl`. The defaults for service names are `CQUESTS`,
`CRULES`, `BKPK`, `CHATSERV`, `CMYP`, `CSB`, `CPRF`, `CTRANS`, `CSTICKERS`.

Because every later host comes from this document, a server that answers
the config fetch can point the rest anywhere, including `http://` URLs and
`gemUseSSL` off.

### HTTP client (`ov003:020e9dbc`)

NHTTP request with a 0x2800-byte receive buffer. A URL whose fifth
character is `s` (`https`) gets a pinned-root table (`NHTTPSetRootCA`,
`0202a520`, with `ov003:020f63b4` and count 14). The table is 14 pointers to
`{name, modLen, modulus, expLen}` structs holding **raw RSA public keys**
(1024-bit modulus + 3-byte exponent) and a DN string — e.g. the first entry
is GTE CyberTrust Global Root, modulus at `020f66bc`, DN at `020f6474`
(read from code). They are public keys, not DN-only stubs and not full DER
certs, so the stack verifies the chain's signatures against these keys; it
does not merely name-match. The 14: VeriSign Class 3 and G2/G3/G5-era,
Thawte Server/Premium/Primary, Entrust.net 1999/2000/2048 and Entrust 2006,
GTE CyberTrust Global Root, RSA Secure Server. POSTs add one field, `xml`.
Cookies from `set-cookie:` are kept (`020ea32c`) and replayed as a
`Cookie: k=v; ` header (`020ea26c`).

### Auth (`ov003:020e8db4`)

GET, password in the query string:

- signed-in user: `<authServer>?username=%s&password=%s&mac=%s&svltok=%s`
  (or appended without `?` when `authServer` already has one);
- no DGamer account: `<authServer>?mac=%s&svltok=%s`.

The XML reply is read for `userId`, `token`, `error`, `dName`, `parent` and
the permissions `canCreateUseChatCode`, `canWhitelistChat`,
`canOpenChatFriends`, `canMakeFriends`, `canCreateFriends`. A non-empty
`token` is success. Otherwise `error` picks the message: `INVALID_ACCOUNT`,
`INVALID_PASSWORD`, `BANNED`, `ACCOUNT_NOT_FOUND`, anything else
login-failed (`None` is the default).

### GEM (`ov003:020e87e8`, `020e91d0`, `020ecda8`)

A TCP connection (SOC, `AF_INET`, stream) to `gemServer`:`gemPort`, with SSL
when `gemUseSSL` is set. Messages are NUL-terminated text lines.

- Client opens with `CTRL LGN <token>` and sends `CTRL HB` on a timer;
  `CTRL LOG %d|%s|` logs.
- Client → service commands are `<service> <VERB> args`, e.g.
  `%s JOIN_QUEST %d`, `%s PROCESS_EVENT GAME %d endLevel 1 %d 1000 %s`,
  `%s PROCESS_EVENT %s %d %s`, `%s XADD %d [%s]`, `%s UI %d C%s`,
  `%s UIR %d %d C%s$room%d %s`, `%s CSDM %d`, `%s TSDS %d`,
  `%s PLACED_STICKER %d 0 0`, `%s ACCEPT_STICKER %d`,
  `%s REJECT_STICKER %d`, `%s GSNFP`, chat `%s JS %s %d`, `%s QUIT C%s`,
  `C%s TMSG %d`, `%s TSWS`/`TSMS %d,%d`, `C%s OCH <%s> %s`,
  `%s CSWO`/`CSMO`/`CSWL`/`CSMW %d|<%s> %s`, `C%s WLST <%s> %s`.
- Server → client verbs: `OUTCHAN`, `CTRL`, `SERVER`, `LOGOUT`, `TMSG`,
  `TSDS`, `UIR`, `SRFU`, `SRWO`, `SRWS`, `SRMM`, `SRWL`, `SRFR`, `CDGGIFT`,
  `CDGFRIENDS`, `RTSP`, `NFPSP`, `XPRF`, `XRES`, `PCHN`, `CONT`, `CITM`,
  `ITEM`, `WLST`, `OCH`, `OCHB`. Lists are `[a|b|c]`, a message ends with
  `EOL`.

### REST request formats (`ov003`)

Base URLs come from the config:

```text
%s?action=get_dna&user_id=%d&type=ds
%s?action=update_avatar_nr&type=ds&user_id=%d&xml=%s
%s?action=create_avatar_nr&type=ds&user_id=%d&xml=%s
%s?ids=%d   %s?def=%d   %s?def=%d&pass=1&Q1=%d   %s?uid=%d&max=%d
%s?token=%s
%s?func=LBGT&count=10&contest=%d   %s?func=LBGV&contest=%d&user=%d
%s?action=get&userId=%d   %s?action=get&userId=%d&field=tagline|favorite
%s?action=set&tagline=&favorite=   %s?action=set&TAGL=%s   %s?action=set&FAVL=%s
%s?uid=%d&gid=%s&mid=%s&dname=%s
%s?uid=%d&fid=%d&seq=%d&proof=%s[&dpi=%u&mymid=%s&mygid=%s]
%s?badgecount=1&unspec=0&userId=%d
%s?id=%d   %s&gameId=%d&itemId=%d&to=%d&desc=%s   %s?itemId=%d&qty=%d&adj=%d
%s?gid=%s&mid=%s&wid=%d&dpi=%u&dpn=%s&sec=%s
%s?mid=%s&proof=%s&fdpi=%u&dpi=%u&mymid=%s&mygid=%s
```

Friend sync posts `<?xml version='1.0' ?><synch>` with
`<friend DName="%s" acd="A" rank="%d" type="%c" uid="%d">`, `acd="D"` and
`acd="C"` entries. Replies are XML. Field names the parser reads include
`results`, `success`, `result`, `errNumber`, `errNumberEX`, `errMessage`,
`code`, `friendProfileId`, `friendDxdId`, `fToken`, `displayName`,
`moderationStatus` (`pending`/`approved`/`rejected`), `scores`/`score`,
`tagline`, `favorite`, `BadgeCount`, poll `question`/`choices`/`votes`.
Error numbers 2401 (`ALREADY_FRIENDS`) and 3001 (`TOO_MANY_SERVER_FRIENDS`)
are special-cased.

## What a revival needs

1. **NWC**: already covered by renwspy's NAS (including `svcloc` with
   `svc=0000`).
2. **HTTPS to Disney and Club Penguin.** The request builder
   (`ov003:020e9dbc`, read from code) selects TLS purely by the URL scheme —
   it tests the fifth byte for `s` (`http`**`s`**) — and only then calls
   `NHTTPSetRootCA` (`0202a520`); the `http` path skips CA setup entirely.
   For `https` it verifies the chain's signatures against a table of raw
   pinned RSA public keys (see the HTTP-client section), so there is no
   "accept any certificate" mode and no name-match shortcut.

   The Nitro/TWL SSL library has the known `nds-constraint` basicConstraints
   flaw (KaeruTeam/nds-constraint) — it ignores the `CA:TRUE/FALSE` flag, so
   any leaf whose chain signature-verifies to a pinned key can itself sign
   certs for any host, and DS/DS-Lite reportedly skip date checks. But that
   flaw only gives a server-only workaround when a usable leaf **private
   key** exists under a pinned root. For NWC that is the non-console-unique
   Wii client cert (Nintendo-signed, so NAS trusts it). Disney and Club
   Penguin pin **commercial** roots (DGamer: VeriSign/Thawte/Entrust/RSA/GTE;
   CP: GTE CyberTrust Global Root only), and no leaf+key chaining to those is
   public or obtainable — so, unlike NAS, there is no server-only trick. No
   DS-side CP/DGamer revival exists to borrow one from (checked Dec 2026).

   The practical routes are therefore client-side:
   - an `http://` `configURL` in `dgamer.xml` (a NitroFS text edit): DGamer
     then skips TLS for the config fetch and, because every later host comes
     from that config, for every DGamer endpoint after it (serve `http://`
     URLs and `gemUseSSL` off);
   - *or* overwrite one entry of the pinned-key table (`ov003:020f63b4`;
     swap a `{name, modulus, exponent}` struct for renwspy's own key) so
     renwspy's chain verifies over `https` unchanged — a binary patch in the
     compressed overlay;
   - Club Penguin's upload URL and its single GTE pinned key both sit in the
     compressed `ov000`, so it needs an overlay/binary patch or a cheat code
     either way.
3. **DGamer services**: config XML, auth, GEM TCP and the REST endpoints
   above, with responses reconstructed from the parser.
4. **Club Penguin upload**: one form endpoint returning a decimal status.

[hashsploit/dgamer-server](https://github.com/hashsploit/dgamer-server)
only redirects the three hostnames to Apache with a placeholder
`home.disney.go.com` page. It has no config, auth or GEM implementation
and does not address item 2.

## Retail tests

- Confirm on hardware that an `http://` `configURL` in `dgamer.xml` makes
  DGamer skip TLS end to end, and that a renwspy key swapped into one
  pinned-key table entry verifies (and whether DS/DS-Lite really skip the
  cert date check, so an expired-root slot still works).
- NAS login `returncd` 040: what the second success state means.
- The Club Penguin reply status values.
- Whether `SessionID` is the MAC address.
- The GEM SSL call (`0202ec24`) and the exact line terminator on the wire.
