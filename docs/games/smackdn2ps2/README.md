# WWE SmackDown! vs. RAW 2006 (PS2)

`smackdn2ps2` (game 1196, GP namespace 7). Package `internal/games/smackdn2ps2`:
a [snapstats](../../services/snapstats.md) ruleset that sums each player's
MATCH_N_S reports into a record page, the server-written **My Record** slot,
and the **Rankings** pages served by the [gamestats](../../services/web.md)
web service. `REOPENEDSPY_SVR06_STATS=false` turns all three off.

Evidence labels: **client** = read from client code (online overlay
`OnlineMenu.bin`, decompressed from `BIN/BIN.PAC` and loaded at `0x5a3a80`,
unless marked `SLUS_212.86`) or its data (board names come from the US
English text table in `misc_menu.bin`); **observed** = a production run;
**candidate** = a server-side choice nothing in the client fixes. Chat, staging rooms and NAT
negotiation for this game are on the service pages ([peerchat login
nicks](../../services/peerchat.md#login-nicks), [member
order](../../services/peerchat.md#member-order), [natneg one public
address](../../services/natneg.md#one-public-address)).

## Match reports

**Client** (`0x5de320`, `0x5df000`, `0x5c0240`): after a match the host
first stores `\ERROR\0\PROTO\MATCH_N_S\PROC\1\` in its own public slot 61
(gstats `setpd`, type 3); only when that succeeds does it send a gstats
snapshot. The client never reads slot 61 back. The snapshot:

```
\EVENT\MATCH_N_S\PID\<pid>\BFLG\<b>\PFLG\0\PPV\0\MCNT\<n>
then per participant i: \PID<i>\..\RES<i>\..\PNT<i>\..\SID<i>\0\BNM0<i>\..\BPT0<i>\..
```

| Key | Meaning |
| --- | --- |
| `BFLG` | 1 for a title match (a championship at stake) |
| `MCNT` | participants |
| `PID<i>` | profile ID; 0 for the empty partner of a disconnect report |
| `RES<i>` | 1 win, 2 loss, 0 draw, 3 a one-point loss (taken as a DQ, **candidate**), 4 disconnect |
| `PNT<i>` | points by result (table `0x635b10`): 10 win, 2 loss, 4 draw, 1 for `RES` 3, 0 for a disconnect |
| `BNM0<i>`, `BPT0<i>` | title matches: the name and prestige of the highest-prestige championship that player staked (`0x5eeaf0`); empty and 0 otherwise |

`PFLG`, `PPV` and `SID<i>` are always 0 (**client** `0x5c0240`, `0x5b1b20`,
`0x5de320`). MATCH_N_S is the only event.

A report is counted only if its `MCNT` is 1 to 8 and every participant's
`RES` is 0 to 4, its `PNT` is the client's points for that `RES` and its
`BPT0<i>` is not negative; anything else is marked processed and not counted.
**Candidate:** the limit of 8 participants.

**Disconnect reports.** On sign-in a console whose last match ended without
a result reports it itself: `MCNT` 2, itself with `RES` 4 and a partner with
`PID` 0 and `RES` 4, once more with `BFLG` 1 if it was a title match
(**client** `0x5b1b20`). Such a pair is one match: the `BFLG` 1 copy
counts in the title record only. **Observed** on 2026-12-14: such reports, and full
reports from the host only (one per match, `PNT` 10 against 2 for a 1v1
win; `RES` 3 with `PNT` 1 against a win).

## Records

Each listed participant's page (key `svr06_record`) holds an **overall**
record and a **title-match** record (title matches count in both): matches,
points (sum of `PNT`), wins, losses, draws, DQs, disconnects, current win
streak and longest win streak. A DQ (`RES` 3) is also a loss; a draw,
loss, DQ or disconnect ends the streak. **Candidates:** all of these
mappings, and that a disconnect counts as a played match (the client shows
disconnects as a share of matches).

Title matches also keep **defenses**: a title match won while staking a
championship (`BNM0<i>` set) is a defense; the current run resets when a
staked title match is not won, the total never does. The championship in the
player's latest staked report and its prestige are kept for the prestige
ranking. **Candidate:** all of this; the client has two defense boards,
"Title Defenses" and "Total Title Defenses", and nothing says how the server
told them apart.

A report naming the same participants and results as one counted in the
last two minutes is taken as the other console's copy and skipped, unless it
is the `BFLG` 1 half of a disconnect pair. **Candidate:** only hosts have
been seen reporting.

## My Record

**Client** (`0x5f3950`, `0x5e0cf0`, `0x5e0250`): MY PROFILE → My Record
reads the player's public slot 60 (gstats `getpd`, type 3, blob) as
backslash key/value text of at most 1024 bytes, then the player's saved-slot
index (type 1, index 0). Lobby screens read other players' slot 60 for their
star rank. The client never writes slot 60: GameSpy's backend did. The
server writes it from the page:

```
\FNUM\<matches>\PNT\<points>\WNUM\<wins>\LNUM\<losses>\ENUM\<draws>\DNUM\<DQs>
\TNUM\<disconnects>\RNUM\<streak>\MRNUM\<longest streak>\WPER\<win % x10>
\TFNUM\...\TWPER\<the same for title matches>
\PFNUM\0...\PWPER\0 followed by a NUL
```

The screen shows two blocks, "Overall Online Record" and "Online Title
Match Record", each with W-L-D, DQ, Disconnect % (`TNUM`/`FNUM`), Winning
Streak, Longest Win Streak and Win % (the client computes it itself up to 20
matches). Star rank counts the win thresholds 15, 40, 70, 110 and 150. The
client also parses a `P`-prefixed block it never shows; it is sent as zeros.

**Every key, no trailing backslash.** The parser looks up each of the 30
keys with `0x5dd4a0`, which steps two bytes at a backslash and stops only
when its remaining length is exactly 0 (**client**). A key that is missing
scans to the end of the text, and if the last byte is a backslash the length
goes from 1 to -1 and the scan runs on past the buffer: the console hangs.
**Observed** on 2026-12-15: MY PROFILE froze with the `P` block left out and
a trailing backslash. Lobby star ranks use the same parser on other players'
slot 60. The tests carry a port of the lookup.

**Observed** on 2026-12-14: before the server wrote slot 60, the screen
showed nothing.

## Rankings

**Client** (`0x5de0f0`, `0x5e11b0`, `0x5dd980`): each board is one HTTP GET
to `gamestats.gamespy.com`, always with `SNO=0&CNT=100`:

| Menu | Type | Request | Board (text) | Sorted by (**candidate**) | Last row field |
| --- | --- | --- | --- | --- | --- |
| 1 | 1 | `/smackdn2ps2/web/TR_201.asp?PID=<own>&RNO=1` | Overall Ranking | points | win % x10 |
| 2 | 2 | `TR_201.asp?RNO=2` | Wins | wins | win % x10 |
| 3 | 3 | `TR_201.asp?RNO=3` | Losses | losses | win % x10 |
| 4 | 4 | `TR_201.asp?RNO=4` | Win Percentage (min. 20 matches) | win % | win % x10 (shown) |
| 5 | 8 | `TR_202.asp?RNO=1` | Winning Streak | current streak | the streak |
| 6 | 9 | `TR_202.asp?RNO=2` | Longest Win Streak | longest streak | the streak |
| 7 | 5 | `TR_201.asp?RNO=5` | DQs | DQs | win % x10 |
| 8 | 6 | `TR_201.asp?RNO=6` | Title Match Victories | title wins (title record) | title win % x10 |
| 9 | 10 | `TR_202.asp?RNO=3` | Title Defenses | current defenses (title record) | the defenses |
| 10 | 11 | `TR_202.asp?RNO=4` | Total Title Defenses | all defenses (title record) | the defenses |
| 11 | 12 | `TR_203.asp?RNO=1` | Title Value/Prestige | prestige | (tab row, below) |

Ties are broken by wins, then profile ID, and share a rank (**candidate**). Boards list
everyone with a match (title boards: a title match), the win percentage board
those with at least 20.

Reply (`text/plain`):

```
ERROR:0
CHKSUM:<n>
LENGTH:<bytes after this line>
<players listed>
<SNO>
<CNT>
<N>
<the requester's row>
<N ranked rows>
```

**Client:** `ERROR` must be 0 or the screen shows "You failed to receive a
high score."; `CHKSUM`, `LENGTH` and the first three header lines are read
but never used (their values here are **candidates**); the client parses
exactly N+1 rows and pins the first, the requester's own, to the bottom of
the list, showing "Others" for rank 0 or 100 and above. Rows for types 1-11
are `sscanf("%d %d %s %d %d %d %d %d %d %d")`: rank, a hidden field (the
profile ID here), name (no spaces, at most 31 bytes; a row equal to the
client's own name is highlighted), matches, wins, losses, draws, DQs,
disconnects, and the last field above. The prestige board's rows are
tab-separated: rank, profile ID, player name, championship name, prestige.
Names are uniquenicks; spaces become `_` in space-separated rows.

## Retail tests

- **Candidate:** each board and My Record show the served values as
  described, and the requester's own row is pinned with its rank.
- **Candidate:** `RES` 3 is a DQ or count-out loss, the sort orders above
  match what players expect, and the two defense boards mean the current run
  and the total.
- **Candidate:** a 1v1 is reported by the host only (both consoles' reports
  would be merged within two minutes).
- **Candidate:** a disconnect counts as a played match and ends the win
  streak; ties share a rank, ordered by wins then profile ID.
