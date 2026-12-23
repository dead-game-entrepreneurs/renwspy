# Tony Hawk's Underground (PC)

`thps5pc` (game 1005). The game uses the shared services, the `thugpc/`
stats files of `gamestats`
([web](../../services/web.md#stats-files-os-gamestats-web)) and the stats
rules of `internal/games/thug`, shared with THUG 2 ([stats](#stats)).
Unlike [THUG 2](../thps6pc/README.md), it has no `motd.dat` gate.

Evidence labels: **client** = read from client code; **observed** = seen
in production logs; **candidate** = not yet confirmed by a retail run.
Addresses are virtual (image base `0x400000`) in a `THUG.exe` with PE time
stamp `0x46dda2fd`, whose GameSpy names were already rewritten to
`*.openspy.net`. Players' renwspy builds put `renwspy.com` in their place
(the same length).

## Hosts

**Client.** GP (`gpcm`, `gpsp`), peerchat, NAT negotiation, the
`%s.available`, `%s.master` and `%s.ms%d` QR and master names, `gamestats`
for both the TCP stats server and the stats files, and GameSpy's
`motd/motd.asp`. Two URLs are third-party: the community MOTD
`http://www.thpsx.com/motd.txt` and Neversoft's
`www.thugonline.com` (`dir_list.txt`, `uploads.txt`, `cgi-bin/upload2.pl`:
the park and skater sharing site).

## Online start

**Observed.** Without an account the game checks QR availability, joins
peerchat and the `#GPG!764` lobby, and fetches `thugpc/hs_at.txt`. With an
account it logs in to GP, authenticates to gstats and sends 13 `getpd`
requests at once, then fetches `hs_at.txt` about two seconds later.

**Client** (`0x4dbc60`): the 13 reads are public read-only (`ptype` 2)
keyed reads of profile data: index 0 `\Rating`, indexes 1 to 12
`\HighScore\HighCombo`, all answered by `0x4dbae0`. That callback splits
what it takes for the data on `\` with `strtok`, but it reads the wrong
argument ([below](#crash-after-login)). The reply for index 11 raises
`stats_retrieved`.

## Stats files

**Client.** `0x4dcb80` (a script function) builds
`http://gamestats.<domain>/thugpc/<file>` from a table at `0x685358`:
`hs_at.txt`, `bc_at.txt`, `hs_mo.txt`, `bc_mo.txt`, `ratings.txt` (index 0
to 4; its script argument picks the index, else it adds one). The
download callback `0x4dc9d0` sends any failure to an error path and parses
a success with:

- `0x4dc780` for the four level files. All-time files are `strtok`'d on
  `:` and are safe when empty. **Monthly files are read as a date line
  first, `strtok(body, "\n")` copied without a NULL check, so an empty
  200 reply crashes the game.** renwspy therefore always writes the date
  line (today's date when no leaderboard document exists).
- `0x4dc640` for `ratings.txt` (`score:rating:name` lines), which is safe
  when empty.

## Stats

Both THUG titles report rounds as gstats snapshots and read back keyed
persist values and the stats files. `internal/games/thug` turns the
snapshots into those ([snapstats](../../services/snapstats.md)). Upstream
had the same design in `openspy/deprecated-snapshot-processor`
(`Processor/THPS/`), with the faults against these clients described
below. THUG 2's differences are in its [page](../thps6pc/README.md#stats).

### Snapshot

**Client** (`0x4dbd30`, round start): `NewGame` with buckets, then game
keys `hostname`, `mapname`, `gametype`, `mapcrc`, `gametypecrc`,
`maxplayers`, `timelimit` and `fraglimit`, and per player `player` (name)
and `pid`. At round end (`0x4dc060`) it adds each player's `score` and
`combo` and the game's `highscore`, and calls `SendGameSnapShot`.
**Observed**: production's one THUG 2 snapshot has these keys, plus
`auth_0` and `ctime_0`.

**Client** (`0x4c0c90`, `0x5d0190`): each player computes the SDK's
`GenerateAuth`, the hex MD5 of their password followed by the challenge
the host sends them, and returns it to the host. The host stores it as
that player's `auth` key (`0x4c2760`, `0x4db830`). renwspy checks every
counted player's `auth_<n>` against the snapshot's session challenge
(`RENWSPY_THUG_PROOFS`, [proofs](../../services/snapstats.md#proofs)). That
the host sends its own `GetChallenge` is a **candidate**.

### What counts

As upstream (`Processor/THPS/index.js`), a round counts its players with a
`pid` in the first `maxplayers` slots, and only when `timelimit` is at
most 120 seconds. renwspy also requires:

- a `timelimit` above 0, because an untimed round has no score limit;
- a level in the client's table, so created parks do not count;
- the proved host among the players, when the session proved one.

Each player's page (`thug_stats`) keeps the best score and combo, all time
and recent, per level (`map_scores`, keyed by level checksum), plus the
overall bests, the number of games, the rating and the name. A recent best
is replaced by a better result, or by any result once it is 28 days old.
The name is the snapshot's `player` with `/` turned back into `\`
(upstream's), without control characters and cut to 32 bytes.

### Ratings

**Upstream** (`PlayerRecordProcessor.js`): a player's rating comes from
where their all-time high score falls among every player of the game. With
`n` players at or below it (themselves included) and `h` above it, the
rating is `RatingMax × (n + 0.5) / (n + h + 1)`, truncated. The best score
rates `RatingMax`: 3000 for THUG, 3500 for THUG 2. Upstream rated every
player after each batch. renwspy does the same after each round, at
startup and hourly (`snapstats.Ranker`).

### Persist slots

Type 2 (public read-only), keyed values, as the clients read them:

| Index | Keys |
| --- | --- |
| 0 | `Rating` |
| n (1 to 12) | `HighScore`, `HighCombo` of level n |

**Client** (`0x4dda52`, `0x4dcc70`): the personal stats screen pairs value
n with entry n of the level checksum table at `0x685328`: `nj`, `ny`,
`fl`, `sd`, `hi`, `vc`, `sj`, `ru`, `se`, `vn`, `hn`, `sc2` (each the
checksum of `load_<id>`). Upstream wrote level n at index n−1, so level 1
overwrote the rating slot's keys and the last level was never read.

**Client**: the callback splits replies on `\`. Upstream's keyed reads
answered with `\x01` separators, and a stored rating sent that way reaches
`atol(NULL)` in `0x4dbae0`. renwspy answers keyed reads with `\`
([gstats](../../services/gstats.md#persist-types-and-slots)).

### Leaderboards

After each ranking, the processor stores the game's leaderboard document,
which `gamestats` prints as `hs_at.txt`, `bc_at.txt`, `hs_mo.txt` and
`bc_mo.txt`. For each level, in table order, it holds the top 20 scores
and combos, all time and of the last 28 days, each with the player's
current rating. `ratings.txt` reads the pages.

**Client** (`0x4dc780`): `Level:` is followed by the level checksum in
signed decimal (`atol`), matched against the level table. Names are copied
into a 40-byte field without a bound (`0x4dc780`, `0x4dc640`), so the
server caps them. Upstream's sort compared with `<`, which JavaScript's
sort does not handle, so its boards were not in order.

## Crash after login

**Observed** in production (December 2026): guest sessions reached the
lobby, but launches with an account were reset by the client about two
seconds after the `getpd` replies, before any HTTP request. Before renwspy
answered keys never stored with `0`, a few launches survived; after, none
did. A player's crash report (Windows Error Reporting) put the fault in
`THUG.exe` (timestamp `0x46dda2fd`) at offset `0x1fb6e6`: an access
violation inside the C library's `strtok` (`0x5fb686`), reading the string
it was given.

**Client.** The callback reads its arguments one slot late:

- The SDK's `getpdr` handler (`0x5d1300`) finds the data by searching for
  `\data\` (`0x5d13c1`) and passes `\length\` through as a number. Its
  dispatcher (`0x5d0620`) calls the callback with the standard persist
  arguments: `localid, profileid, type, index, success, modified, data,
  len, instance`, with a 32-bit `modified`.
- The callback (`0x4dbae0`) gives argument 8, which is `len`, to `strtok`
  as the data string, and prints argument 9 as the length. That is the
  layout of a 64-bit `modified`, so the game was probably built with a
  64-bit `time_t` against an SDK built with a 32-bit one (a **candidate**
  explanation; the effect is read from the code).
- So the game tokenizes address `len`. An empty reply (`\length\0`) is
  `strtok(NULL)`, which continues whatever string that thread last split
  and only sometimes survives. A `\Rating\0` reply is `strtok(9)`, which
  always faults.

**renwspy** answers every successful THUG 1 `getpd` with `\length\6480312`
(`thug.THUG.DataLength`, through gstats' `DataLengths`). That is
`0x62e1b8`, the empty string the SDK itself uses as a default. The game
reads it as empty data:

- index 0 finds no token and returns;
- indexes 1 to 12 find none either, and index 11 raises `stats_retrieved`,
  so the stats step ends normally.

The cost is that the personal stats screen shows nothing from the server;
the web boards are unaffected. The address is only valid for this exe
build. A build without the bug would only print the number. That this ends
the crash is a **candidate** until a retail run.

THUG 2 (`0x54ccf0`) reads its data from argument 7, as the SDK passes it,
so it keeps the true length.

## Board crash

**Observed.** THUG 2 crashed 2.4 s after fetching `thug2pc/hs_at.txt`
straight after signing in, but fetched all five files without trouble
after hosting a game in the same launch. A player's crash report put the
fault in `THUG2.exe` (timestamp `0x41477593`) at offset `0x1bafd4`.

**Client** (THUG 2; THUG has the same code at `0x57bdb0`):

- `0x1bafd4` is in the allocator (`0x5bafc0`), loading the current heap
  through a NULL pointer.
- Both board parsers (`0x54d910` levels, `0x54d7b0` ratings) switch to the
  heap at offset `0x13c` without a check. They allocate one node per
  `Level` line and per entry.
- That heap is `InternetTopDown`. Only `0x5bb660` creates it, called from
  the `Cleanup` script function (`0x59fe50`), which runs on every level
  change and creates it only in online mode. Leaving online mode deletes
  it (`0x5bb560`).
- So a board with entries crashes a client that has not loaded a level
  since going online. Before renwspy had stats, the boards were empty and
  nothing was allocated.

**renwspy** sends board entries only to a client it has seen host since it
last went online (`thug.Boards`, through gamestats' `Boards`):

- going online is the QR2 availability check, which both titles send each
  time (qr's `OnAvailable`);
- hosting is a heartbeat from that address for that title (a registry
  event);
- everyone else gets the files without entries: monthly files keep their
  date line, and `ratings.txt` is empty.

Players who only join a game stay without entries, as the server cannot see
a join, and two players behind one address share a state. That this ends
the crash is a **candidate** until a retail run.

## Retail tests

- That an account now gets past the stats step after login with
  `\length\6480312` (the crash above), and the stats screen opens empty
- That the boards are empty right after signing in, and show entries,
  without a crash, after hosting a game
- That the monthly stats screens open with an empty board
- That rounds count: the `auth_<n>` proofs verify against the stored
  challenge (the personal stats screen stays empty while the reply length
  stands in for the data)
- That the four level boards and `ratings.txt` show served rows under the
  right levels
