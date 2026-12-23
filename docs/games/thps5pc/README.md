# Tony Hawk's Underground (PC)

`thps5pc` (game 1005). No package of its own: the game uses the shared
services and the `thugpc/` stats files of `gamestats`
([web](../../services/web.md#stats-files-os-gamestats-web)). Unlike
[THUG 2](../thps6pc/README.md), it has no `motd.dat` gate.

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

**Client** (`0x4dbc60`): the 13 reads are private (`ptype` 2) keyed reads
of profile data: index 0 `\Rating`, indexes 1 to 12
`\HighScore\HighCombo`, all answered by `0x4dbae0`. That callback splits
the data on `\` with `strtok`. An empty reply (no stored data) is
skipped safely. The reply for index 11 raises `stats_retrieved`.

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

## Open issue: crash after login

**Observed** in production (December 2026): one player's guest sessions
and their first session after `newuser` reached the lobby. Every later
game launch with the saved account was reset by the client about two
seconds after the `getpd` replies, before any HTTP request. The `getpd`
replies were the same empty replies as in the session that worked (the
profile has no stored data). The cause is not known: the timing points at
the stats screen that loads after login, and the repeat across launches
points at something the game saved with the account.

## Retail tests

- That a saved account can log in again after a restart (the crash above),
  and what the crash dialog says if not
- That the monthly stats screens open with an empty board
