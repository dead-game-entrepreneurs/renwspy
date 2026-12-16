# Sniper Elite (PC)

`sniperelpc` (game 952). Package `internal/games/sniperelpc`: a
[snapstats](../../services/snapstats.md) ruleset that keeps each player's
best run of every mission, and the `score.asp` and `mission.asp`
**leaderboards**, served by the [gamestats](../../services/web.md) web
service on `gamestats.gamespy.com`. `RENWSPY_SNIPER_STATS=false` turns both
off; `RENWSPY_SNIPER_PROOFS=false` stops checking each run's proof. OpenSpy
never served these pages: openspy-core pull request 27 (February 2026)
tried and was closed unmerged. This package was written from the client,
not from that patch, and differs from it where noted.

Evidence labels: **client** = read from client code; **candidate** = a
server-side choice nothing in the client fixes. Addresses are virtual
(image base `0x400000`) in `SniperElite2.exe`, the 2009 build (PE time
stamp `0x49a53bd7`), which keeps Asura's source file names in its asserts.
The 2005 retail build `SniperElite.exe` has the same URLs, reply headers and
snapshot keys. GP, peerchat group rooms, QR2 and server browsing go through
the shared services unchanged ([multiplayer](#multiplayer)).

## Stats

**Client** (`0x4bb6bf`-`0x4bb85c`, `Snipe_Menu_Frontend_Multiplayer.cpp`):
at the end of a single-player mission, the results screen sends one
completed gstats snapshot (`done` 1, `0x454f90`):

```
\hostname\SniperHost\mission\<m>
\twoforone_0\..\threeforone_0\..\fourforone_0\..\silentkill_0\..\covertkill_0\..
\2covertkill_0\..\3coverkill_0\..\headshot_0\..\moving_0\..\healthlost_0\..
\accuracy_0\..\longestshot_0\..\pinpull_0\..\difficulty_0\..\total_0\..
\pid_0\<profile>\auth_0\<proof>
```

- `mission` is the mission number, 0-71 (`SNIPE_NUMBER_OF_MISSIONS` is 72,
  `0x4bb532`). Every value is an integer (`%d`, variable type 1).
- Player keys get `_<n>` (`%s_%d`, `0x44cc64`); `pid_<n>` is the GP profile
  the player signed in with (`0x757048`).
- `auth_0` is `GenerateAuth(GetChallenge(), password)` (`0x44cee4`,
  `0x6729c0`): the hex MD5 of the GP password (copied at sign-in,
  `0x445cb4`) followed by the gstats session challenge. It is the proof
  Mortal Kombat: Deception sends ([proofs](../mkdeceptionps2/README.md#proofs)).
- Right after sending, the screen fetches the player's own row of that
  mission (`0x4bb918`, below).

Server rules:

- A run counts when `mission` is 0-71, player 0 has a profile and a positive
  `total`, and, when the session proved a profile with `\authp\`, that
  profile is `pid_0`. With `RENWSPY_SNIPER_PROOFS` on (the default),
  `auth_0` must verify against the profile's password; snapshots stored
  without a challenge count unchecked, as for the other games. The check
  needs the password's encrypted copy (`RENWSPY_PASSWORD_KEY_FILE`, which
  accounts get when created or imported with the key set). A run from an
  account without one is rejected for good: GP sign-in on PC proves only
  the password's MD5, so nothing stores the copy later.
- **Candidate:** each mission keeps its best run, the highest `total`; an
  equal total keeps the run completed first (snapshots are applied in ID
  order, which need not be completion order). The run's 14 stats are kept with it,
  and `runs` counts every run reported. (Pull request 27 replaced the score
  with every run, so a worse run erased a best.)
- **Candidate:** the overall score is the sum of the mission bests, the
  total of the war record below. (Pull request 27 used the latest mission's
  total.)
- The page is `sniper_missions`; no persist slots are written.

## Leaderboards

**Client:** the game fetches with `ghttpGetEx` from the base
`http://gamestats.gamespy.com/sniperelpc/` (`0x4bb90a`):

| Request | Sent by |
| --- | --- |
| `score.asp?pid=-1&rows=20` | Overall: first page, and "top" (`0x4b6d7a`) |
| `score.asp?pid=<own>&rows=20` | Overall: own score (`0x4b6e1e`, also on opening, `0x4bbbd4`) |
| `score.asp?rows=20&score=<s>` | Overall: paging (`0x4b70b8`, `0x4b711d`) |
| `mission.asp?pid=<p>&rows=<n>&mission=<m>` | One mission, the same forms (`0x4b66e5`) |
| `mission.asp?rows=<n>&score=<s>&mission=<m>` | One mission, paging (`0x4b66fa`) |
| `mission.asp?pid=<own>&mission=<m>&rows=1` | War record, one request per mission (`0x4b7517`, `0x4b79c7`) |

### Replies

Fields are separated by `|`, and every field, the last included, is
followed by one. The client reads the header up to its first `|`, then
fields of at most 29 bytes until the body ends; a longer field would shift
every later one. A wrong header shows an error dialog.

- `SnipeScore|` then per row `rank|nick|pid|score|` (`0x4b6e40`).
- `SnipeMission|` then per row 18 fields: `rank|nick|pid|`, the 13 stats
  `twoforone` to `pinpull` in snapshot order, then `difficulty|total|`
  (`0x4bb930`; the order matches the local row the game builds itself,
  `0x4ce470`).
- The client shows `rank`, the nick and the last field as given, and hides
  `pid`. A row whose `pid` is the player's is their own (`0x4b6ff4`), and its
  rank becomes the player's.

The server writes `rank` as the row's position on the board, 1 first (a
**candidate**). Rows go highest total first; equal totals put the one set
earlier first, then the lower profile ID. Nicks are the uniquenick, else the
nick, without `|` or control bytes, cut to 29 bytes. Profiles with no
positive total are not listed.

### Which rows

After a reply, the client selects the row whose rank is the one it aimed
for, else the nearest end of the list (`0x4bbc5c`):

- **Page down** from the last row asks `score=<its score>` and aims for its
  rank + 1; **page up** from the first row asks `score=<its score>` and aims
  for its rank - 1 (only when that rank is above 1 and the score positive).
  The request is the same, so one rule must put both neighbours in the reply.
- **Own score** asks `pid=<own>` and aims for the player's rank.

**Candidate** server rule:

- `pid=P` returns `rows` rows centred on P's row. `pid=-1`, no `pid`, or a
  `pid` not on the board returns the top `rows`.
- `score=S` finds the first row whose total is at most S (the last row when
  none is) and every row tied with it, then returns that run of equal totals
  with one row either side. The aimed-for rank can be anywhere in such a
  run, so the reply widens past `rows` (up to 100) when the run is longer.
  It pads to `rows` otherwise. A run of more than 98 equal totals cannot be
  paged through: the client sends only a score, so every request inside it
  gets the same first 100 rows. Totals are sums of mission points, so such
  ties are not expected.
- Windows move to stay inside the board. `rows` is capped at 100 (default
  20).
- Pull request 27 returned the rows from S downward, so page up selected the
  same first row again and never moved.

**Fresh rows:** a request naming a player (`pid=P`, P > 0) first has the
stats processor apply Sniper Elite's completed snapshots (`Flush`, waiting
up to 2 s). That covers the row the results screen asks for right after
sending its snapshot, the war record and own score. When a snapshot fails to
apply or the wait runs out, the request answers HTTP 503, a failed download
the player can retry, rather than a row that may miss the run just sent.
Board requests read what the processor has applied so far.

**War record** (`0x4b75a0`): each reply must be empty (`SnipeMission|`: no
score, shown as "-") or exactly one row; anything after the first row trips
the `iDataRead == iDataSize` assert. The row counts only when its `pid` is
the player's, and the war record shows its last field. The screen steps
through a mission table at `0x758654` (its first entries are 1, 3-9, 2, 10).
With `rows=1`, the server returns only the player's own row, or none.

An unknown or missing `mission` returns `SnipeMission|`. A storage failure,
including a failed nick lookup, answers HTTP 503, which the client treats as
a failed download. A profile that no longer exists is listed with an empty
nick.

## Multiplayer

**Client:** multiplayer runs entirely through GameSpy's SDKs, so the shared
services serve it with no game-specific code:

- **GP:** `gpInitialize` with product 952 and namespace 1 (`0x4456ce`).
- **Patch check:** product 10579 (`0x2953`), version string `Sniper Elite PC
  20050915` (the 2005 build sends `20050303`), distribution 1173-1176
  (`0x625c30`, table `0x7597b4`), on `motd.gamespy.com/motd/vercheck.asp`.
  The GameSpy Arcade web service answers `\newver\0`, so no patch is
  offered ([web](../../services/web.md)).
- **Chat:** `peerSetTitle` with `sniperelpc` and `hP58dm` for both chat and
  QR (`0x4491a1`). The connect is a plain `NICK`/`USER`. The Peer SDK's
  `CDKEY` sender (`0x66b990`) and `LOGIN`/`LOGINPREAUTH` senders
  (`0x650500`) are never called, so peerchat checks no CD key.
- **Group rooms:** the lobby lists the catalog's groups (1250-1258, eight
  rooms; the client keeps at most 16, `0x448485`). It asks for `\regionid`
  (`0x4492c5`), but the PC build's region check (`0x500450`) accepts every
  room, so these groups need no `regionid` (the PS2 game's have one). The
  list shows each room's name with waiting plus playing; the room panel
  shows games, waiting, playing and max waiting (`0x4b8e5c`-`0x4b8f19`), all
  filled by [SB](../../services/sb.md#groups).
- **Staging rooms and QR2:** a host opens a staging room and reports
  through the Peer SDK: `gamemode` (`openstaging`, `closedplaying`, ...),
  `hostname`, `gamever`, `gametype`, `mapname`, `numplayers`, `maxplayers`,
  and the custom keys `gametypeid` and `mapid` (`0x449cb5`).
- **Server list:** the client keeps only servers whose `gamever` is its own
  (`0x44aaa4`). Both builds report 3 (`0x4fffa0`), so they see each other.
- **Play:** peer to peer over GT2. The host checks password, version and
  free slots itself. Players behind NAT meet through
  [NAT negotiation](../../services/natneg.md) (`natneg1`/`natneg2`, the
  cookie arriving as a QR2 client message).

The catalog's empty key list for `sniperelpc` matters only with
`RENWSPY_SB_PUSH_KEYS`, which is off by default.

## Retail tests

- Both boards, paging both ways and own score with served rows; that the
  rank shown is the server's.
- That the snapshot's `mission` numbers are the ones the war record and
  `mission.asp` boards ask for (table at `0x758654`).
- That `auth_0` verifies against the player's GP password and the session
  challenge.
- That the row fetched right after a mission shows that run (the flush
  waits up to 2 s; the snapshot must already be stored when the request
  arrives).
- Whether the client copes with replies longer than `rows` (a `score=`
  reply across a long run of equal totals).
- Whether a field longer than 29 bytes was ever possible on GameSpy's server
  (the server cuts every field to fit).
- Multiplayer, read from client code only so far: the group room counts,
  hosting and joining a staging room, a game between the 2005 and 2009
  builds, and NAT negotiation between two players behind NAT.
