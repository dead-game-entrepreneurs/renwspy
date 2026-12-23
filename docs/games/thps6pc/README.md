# Tony Hawk's Underground 2 (PC)

`thps6pc` (game 1003). Package `internal/games/thps6pc`. THUG 2 will not go
online until it has downloaded and checked a **message of the day**
(`motd.dat`) from Neversoft's own server, which no longer exists. renwspy
serves one on the MOTD hosts ([served](#what-renwspy-serves));
`RENWSPY_THUG2_MOTD=false` turns it off.

Evidence labels: **client** = read from client code; **observed** = seen
in production logs; **candidate** = not yet confirmed by a retail run.
Addresses are virtual (image base `0x400000`) in `THUG2.exe` 1.0 (PE time
stamp `0x41477593`). The release-group build with SafeDisc removed has the
same code and addresses as the retail one, which only adds SafeDisc's
sections.

## Online start

**Client** (`0x545880`, the network manager's per-frame task; its state is
at `this+0x1b8`):

| State | Action |
| --- | --- |
| 4, 5 | QR availability check; on "available" sets `this+0xfe0a` |
| 6, 10 | Starts the MOTD thread (`0x545540`), which moves to state 7 |
| 7 | Waits for the download for up to 15 s (`0x3a99` ms) or until cancelled, then state `0xb` |
| 8 | MOTD accepted: requests GameSpy's `motd.asp` (product `0x2880`) and moves to 9, which shows the MOTD text |
| `0xb` | Failure: clears "got MOTD" (`this+0xfe09`), runs script event `0xd4e84c8d` and goes back to idle (2) |
| `0xf`, `0x10` | Lobby check passed or failed ([lobbies](#lobbies)) |

The script functions `DownloadMotd` (`0x535f40`, state 6),
`AlreadyGotMotd` (`0x535fa0`) and `CancelMotdDownload` (`0x535f30`) drive
it from the menus.

**Observed** (production logs, December 2026; the players' build is not
known): THUG 2 players reach the availability check and then nothing else; the only other request seen was `GET /motd.dat`, answered 404, after
which there is no GP login. That matches state `0xb`.

## motd.dat

**Client** (`0x545540`): the thread fetches
`http://www.thug2online.com/motd.dat` (or `testmotd.dat` when the byte at
`0x7ce441` is set) with `ghttpGetEx` into a zeroed 0x6400-byte buffer at
`this+0x99f4`. The reply must fit that buffer.

**Client** (`0x545490`, the completion callback). With a successful result
it:

1. XORs every byte of the reply with `0x6d`;
2. reads `crc` (u32) and `length` (i32) little-endian from the start;
3. accepts the file when `crc` equals the checksum of the `length` bytes
   after the header, with the checksum at `0x401b30`: CRC-32 (table
   `0xEDB88320`, start `0xffffffff`, no final XOR) over each byte after
   lower-casing `A`-`Z` and turning `/` into `\`, and 0 for an empty input;
4. takes a NUL-terminated MOTD string at offset 8, padded to 4 bytes, and
   the rest as a blob (`this+0xfdf8`, size at `this+0xfdfc`), then sets state 8.

Anything else, including an HTTP error, a failed lookup or a bad checksum,
sets state `0xb`.

An empty successful reply leaves the zeroed header in the buffer.
Checksum 0 over length 0 then passes, and the blob size becomes `0 - 4`. An empty `200` for `motd.dat` is therefore worse than a 404.

## Lobbies

**Client** (`0x541690`, the `peerListGroupRooms` callback): for each group
room, a non-zero `lobby_num` key must equal the checksum of the MOTD blob.
If any room has `lobby_num` and none matches, the start fails (state
`0x10`). Otherwise it continues (state `0xf`). The blob is used for nothing
else. `minrating`, `maxrating` and `neversoft` are read per room. The
catalog's only THUG 2 room (765, Beenox) has no `lobby_num`, so a file with
an empty blob passes.

## Other hosts in the client

| URL | Use | renwspy |
| --- | --- | --- |
| `http://www.thug2online.com/motd.dat` | MOTD (above) | `thps6pc` on the MOTD hosts, once the client points there |
| `http://motd.gamespy.com/motd/motd.asp?...` | GameSpy MOTD after the game's MOTD | `gsa`, empty reply (candidate: harmless) |
| `http://%s/thug2pc/%s` | stats text files | `gamestats` |
| `http://www.thugonline.com/%s/dir_list.txt`, `/cgi-bin/upload2.pl` | park and skater sharing | not served |

## What renwspy serves

`/motd.dat` and `/testmotd.dat` on the MOTD hosts (`motd.gamespy.com`, and
`motd.renwspy.com` through the [domain alias](../../services/web.md#domain-aliases)),
GET and HEAD. The file is built as above with an empty blob. Its text is the
newest post for `thps6pc` in the news table (written with `renwspy-news` or
the [admin API](../../admin-api.md), which describes it as one line of up to
500 ASCII characters), or `thps6pc.Welcome` when there is none. Line breaks
and runs of spaces become one space and other characters become `?`
(candidate: the game's font and text box were not checked). A storage error
still serves the welcome, since without a valid file the game cannot go
online.

The game asks for `www.thug2online.com`, which renwspy cannot answer for.
renwspy-client (`game_thug2.h`) rewrites the URL in memory to
`motd.renwspy.com/motd.dat`, which fits in both the `motd.dat` and
`testmotd.dat` strings. An executable patched by hand must point it at an
MOTD host the same way.

## Stats

THUG 2 uses THUG's stats rules (`internal/games/thug`,
[THUG stats](../thps5pc/README.md#stats)) with its own keys, rating and
levels:

- **Client** (`0x54ce00`): reads type 2 index 0 `\THUG2Rating`, then
  indexes 1 to 15 `\THUG2HighScore\THUG2HighCombo`. The callback
  (`0x54ccf0`) splits on `\` and raises its "retrieved" event at index 14.
  Unlike THUG's, it reads the data from the right argument
  ([THUG](../thps5pc/README.md#crash-after-login)). renwspy answers keys
  never stored with `0`.
- **Boards:** the board parsers allocate from a heap the client only makes
  when it loads a level online, so renwspy sends entries only to clients it
  has seen host since they went online
  ([board crash](../thps5pc/README.md#board-crash)).
- **Client** (`0x54ddb0`): the personal stats screen pairs value n with
  entry n of the 15-entry table at `0x67f260`: `tr`, `bo`, `ba`, `be`,
  `au`, `no`, `st`, `se`, `se2`, `sc`, `ph`, `dj`, `la`, `ca`, `ap`.
  Upstream's 14-level list left out `st` (entry 7), so from `se` on it
  wrote every level one slot early, besides its index-0 error.
- The best high score rates 3500 (upstream's), not 3000.
- **Observed**: production's one THUG 2 snapshot (December 2026) was a
  120-second Trick Attack (`gametypecrc` = checksum of `nettrickattack`)
  in `ba`, with one player in a two-player game.

## Retail tests

Candidate until a retail run: that the served file is accepted and shown,
and the game goes on to GP login and the Beenox lobby; that the text shows
on one line and which characters the game's font draws; that `gsa`'s empty
reply to GameSpy's `motd.asp` is harmless. For stats: that rounds count
(proofs verify), the personal stats screen shows each level's bests on the
right level (`st` included), and the boards show served rows after hosting
and come up empty, without a crash, straight after signing in.
