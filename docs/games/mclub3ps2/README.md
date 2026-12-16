# Midnight Club 3: DUB Edition (PS2)

`mclub3ps2` (game 1025, GP namespace 1). Package `internal/games/mclub3ps2`:
a [snapstats](../../services/snapstats.md) ruleset that keeps each player's
custom stats, the `customgamequery.asp` **leaderboards** and the
`clanquery.asp` **clubs**, both served by the [gamestats](../../services/web.md)
web service on `gamestats.gamespy.com`. `RENWSPY_MC3_STATS=false` turns off
the stats and leaderboards, `RENWSPY_MC3_CLUBS=false` the clubs. OpenSpy
served neither page, so clubs and online leaderboards never worked there.

Evidence labels: **client** = read from client code (US disc `SLUS_210.29`,
addresses are virtual; file offset = address - `0x19ff80`); **observed** = a
production run; **candidate** = a server-side choice nothing in the client
fixes. Friends, buddy messages and invites use [GP](../../services/gp.md)
unchanged; club invitations go player to player inside a game session
(`0x1e83a0`) and never reach the server.

Most players online run the 2006 re-release, **DUB Edition Remix** (US
disc `SLUS_213.55`), with the same gamename. Its server list asks for
`protover=18678797 or protover=18678794` while the original asks only for
`18678794` (**observed**), so original-disc players see only original-disc
hosts. Its stats, leaderboard and club code is the original's (**client**:
decompiled side by side, the functions match apart from addresses; Remix's
club code sits 0x390 higher, so its task 6 sender is `0x1e8820`). The one
change is a fourth city, Tokyo: race subids are still `race | city << 12`
(`0x1a85e8`) with cities 0-3 and up to 70 races each, and a client lists
at most 350 race boards instead of 300 (`0x1a8630`, `0x1e6d10`). Production
holds Tokyo race times (**observed**: 134 of 847 up to 2026-12-16). The
addresses below are the original's.

## Stats

**Client** (`0x1e2748`): after a race each player sends a gstats snapshot
about themselves (one player, index 0) after proving their profile with
`\authp\`. For each submitted stat code, a four-character name whose first
letter is `n` (totals) or `o` (race records):

```
\<code>_intval_0\<code packed big-endian>\<code>_subids_0\<s>,[<s>,...]
then per subid s: \<code>_action_<s>_0\<a>\<code>_fmt_<s>_0\<f>\<code>_value_<s>_0\<v>
\submitted_stats_0\<codes concatenated>\statsversion_0\2
```

`fmt` (bits 0-2 of the stat's flags) is 0 for seconds as a float, 1 or 2
for an integer; `action` is bits 3-5. The `n` codes are a fixed table
(`0x1a9318`): `nWIN n2ND n3RD nkDS nSTA nFIN nLOG nFLG nFST nTAG nHPR nHOP
nBRN nNIT nSST nm2W nmWL nmJD nsJT nsAT nWIP nOUT`. `o:TI` is a race time,
its subid the race (`0x1a8e60` splits it into city and race).

What each action means is not spelled out in the client; the server treats
them by the stats that use them (**observed**, 2,891 snapshots up to
2026-12-16):

| Action | Stats | Server rule |
| --- | --- | --- |
| 0 | every `n` code except `nmJD`, `nsAT` | added up |
| 1 | `o:TI` | lowest positive value kept (best time) |
| 2 | `nmJD`, `nsAT` | highest value kept |

**Candidate:** a stat counts only when the snapshot's sender proved that
profile (its `profileid` is the `pid`); snapshots about anyone else, or
from a sender without a profile, are skipped. Values are read with
`snapstats.Number` (non-negative, at most 10^12) and integers rounded. A page
holds at most 4096 (code, subid) entries. The page is `mc3_stats`; no persist
slots are written.

## Leaderboards

**Client** (`0x354ed0`, `0x354f20`, query objects `0x1a9260` and
`0x1a9298`): `GET http://gamestats.gamespy.com/mclub3ps2/customgamequery.asp?`
followed by one of

```
pid=<my pid>                                                  my stats
pid=0&statcode=<code>&subid=<s>&sortascending=<0|1>&pos=<n>&rows=20   one board
```

The reply (`0x1e22a8`) is whitespace-separated numbers and quoted strings
(`0x1e1da8`, `0x1e1f30`; a string is read up to the next `"`):

```
my stats:  0 1
           <code> <subid> <isint> <value> <rankA> <rankB>        per stat
one board: 0 0 <total>
           <code> <subid> <isint> <value> <rankA> <rankB> <pid> "<nick>"   per row
```

`isint` 0 makes the client read the value as seconds with a fraction. The
client shows `rankA` for stats it sorts ascending and `rankB` otherwise
(`0x1a8e78`); the server sends the same rank in both. `total` sets the page
count (20 rows a page, `0x3544a8`); `pos` is 0-based. Nicks fill a 21-byte
field. The first number is not read.

**Candidate:** boards rank every page's positive values, lowest first for
action 1 (and for `sortascending=1` on a board), highest first otherwise;
equal values share a rank and the lower profile ID is listed first. At most
100 rows are sent. Nicks are uniquenicks, else nicks, without `"`.

## Clubs

**Client** (`0x1e7620`, `0x1e7be8`, parser `0x1e7778`): clubs (`CLAN_*`)
are read and changed through
`http://gamestats.gamespy.com/mclub3ps2/clanquery.asp`:

| Request | Meaning |
| --- | --- |
| `?event=0&pid=<my pid>` | my club |
| `?event=2&clanid=<id>` | a club's members |
| `?event=5&pid=<my pid>` | run the task I just wrote (below) |

Every reply starts with `C`, then a number the client skips, then the event
or task. A club's ID is its creator's profile ID: after a successful create
the client sets it to its own (`0x1e7f88`, `0x1e0d40`).

```
event 0: C 0 0 <id> "<32>" <status> "<name>" <sponsor> <tag> <members> "<motto>" "<url>"
         C 0 0 -1                                 not in a club
event 2: C 0 2 {<pid> "<nick>" <status> "<36>" <sponsor>} ... "<motto>" "<url>"
tasks:   C 0 <task> <result>
```

Statuses are `CLAN_NONE` 0, `CLAN_PLEDGE` 1, `CLAN_INVITED` 2, `CLAN_MEMBER`
3, `CLAN_OFFICER` 4, `CLAN_OWNER` 5; the roster entry with status 5 names
the owner, and a roster without the requester clears its club. `tag` is the
four-character short name packed little-endian into a number (`0x1e7708`,
`0x1e7740`). Name, motto and URL fill 0x36-byte fields, nicks 0x20. The
first event 0 string is the owner's nick (**candidate**: the client fills it
with its own nick when it creates a club, `0x1e81a0`); the event 2 string
is not read and sent empty. Replies of `-1` for the event are ignored.

**Tasks.** Changes are not HTTP requests: the client writes a task into its
own public persist slot (`SetPersistDataValues`, `0x382ae8`: type 3, index
0, keyed) and, when the write succeeds, asks `?event=5` (`0x1e7be8`):

| Task | Written keys | Sent by |
| --- | --- | --- |
| 3 create | `task version clanname clanuniq clanmotto clanurl` | `0x1e81a0` |
| 4 motto and URL | `clanmotto clanurl` (no `task`, no `?event=5`) | `0x1e80b8` |
| 6 accept an invitation | `task version clan sponsor` | `0x1e8490` |
| 7 delete the club | `task version` (after a task 8 for each member) | `0x1e7c80` |
| 8 remove a member, or leave | `task version clan targetpid` | `0x1e85f0` |
| 9 set a member's status | `task version clan targetpid newstatus` | `0x1e8840`, `0x1e8980` |

`version` is 3. Results (`0x364e44`): 0 success; 4 on create shows
`MB_DuplicateClanName`; 5 on accepting shows `MB_ClanFull`; anything else
a generic error. A club holds 300 members (`0x36ecb0`).

**Candidate** server rules:

- Task 3 needs the requester outside any club and a name no club has
  (case-insensitive; 4 otherwise).
- Task 6 needs the sponsor in that club with status 3 or more; the joiner
  becomes a member when the sponsor is an officer or the owner, else a
  pledge (as the client assumes, `0x1e8490`). A full club answers 5.
- Task 7 is the owner's; it removes every member.
- Task 8: anyone may leave except the owner; an officer or the owner may
  remove a lower-status member.
- Task 9 sets status 1, 3 or 4: the owner for anyone else, an officer only
  below officer.
- **Repeats.** The server remembers each profile's last task (its time
  and keys); asking again answers the stored result without redoing it, so
  a replayed `?event=5` cannot undo a removal.
- **Motto and URL.** Task 4 never reaches the server, so reading a club
  takes up the latest `clanmotto` and `clanurl` an officer or the owner
  wrote since the club last changed and since they joined.
- Deleting a club sends several tasks in a row into one slot; the server
  runs whichever is there when asked, as GameSpy's must have, and task 7
  removes everyone in any case.

## Retail tests

- The leaderboard screens with served values: that `isint` 0 shows a time,
  which rank field each screen shows, paging past 20 rows
- That action 1 means best time and 2 means highest value
- Creating, joining, promoting, removing and deleting a club, and the
  motto edit; the first string of event 0 and what the 36-byte roster string is
- All of the above on Remix as well, including a Tokyo race board
