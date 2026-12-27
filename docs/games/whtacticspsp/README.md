# Warhammer 40,000: Squad Command (PSP)

`whtacticspsp` (game 1506), with `whtacticspspam` (1507) for automatch.
Package `internal/games/whtacticspsp`: a
[snapstats](../../services/snapstats.md) ruleset that adds up match
results, the two **ranking pages** served by the
[gamestats](../../services/web.md) web service, and the slot the game reads
its **match settings** from. `RENWSPY_SQUADCMD_STATS=false` turns results
and ranking pages off; `RENWSPY_SQUADCMD_PROOFS=false` stops checking
proofs. The game never worked on OpenSpy.

Evidence labels: **client** = read from client code; **inferred** = a
reading of the client that no code settles; **candidate** = a server-side
choice nothing in the client fixes. **Emulator** = seen on 2026-12-25 and 26
in three ranked two-player matches between two copies of the US disc
(ULUS-10313, version 1.01) in PPSSPP v1.20.4 on one computer, against
renwspy with an in-memory store. Both copies use UDP port 6500, so the
second was patched in memory to use 6600. Nothing has been **observed** on
a real PSP yet. Addresses are virtual in that
disc's `BOOT.BIN` (file offset = address + `0xc0`).

## Matchmaking

**Client:**

- Parameters (`0x148e20`): title and server browsing name `whtacticspsp`,
  key `KcKyRP` for both reporting and browsing, `gamever` 1, product 10883,
  namespace 34, `natneg` on.
- Automatch appends `am` to the title and reports as `whtacticspspam`,
  still signing with `KcKyRP` (`0x0fad70`). It lists `whtacticspspam` from
  `whtacticspsp` (`0x0fc75c`) with the filter `maxplayers=<n>` (2, 4 or 8 by
  default), no field list and pushed updates.
- For each listed host it asks the master for the full keys (or the host
  itself, when listed as directly reachable), and drops hosts without
  `numplayers` below `maxplayers` (`0x0fbc88`, `0x0fbb70`).
- It rates a host by how close the host's `sp` key is to the player's own
  rating; a host without one is accepted when `maxplayers` fits (`0x14b680`).
- **Emulator:** a player who searches lists nobody, hosts, and is found by the
  next one, who joins its staging room; team setup counts down and the match
  starts. Two players who start searching within seconds of each other join
  and leave each other's rooms for about a second before one stays. The two
  emulators, on one computer, connected directly without NAT negotiation.
- The ordinary room list of `whtacticspsp` is requested too, with
  `groupid is null` or a group (`0x0a2b04`). No group room is joined
  (**inferred**), so the catalog has no groups for this game.

**Upstream:** OpenSpy's game list (`sql/Gamemaster.sql`) has no secret key
for `whtacticspspam`. Without one, renwspy refused every automatch report
with "No such gamename" and every automatch search with "Invalid target
gamename" (reproduced in a test), so two players could never meet. The
catalog now has the client's key. **Upstream:** many other automatch names lack a key
as well; whether their games use automatch has not been checked.

## Chat

**Client** (`0x0a15b4`): the game appends `-wtc` to a player's account name
and asks the Peer SDK whether that nick hosts the staging room, which
decides who hosts the match. Peerchat therefore gives `<uniquenick>-wtc` to
namespace 34 ([login nicks](../../services/peerchat.md#login-nicks)).
**Emulator:** the chat login gives namespace 34, and staging rooms work with
these nicks.

## Accounts

**Client:** `gpInitialize` with product 10883, namespace 34, partner 0
(`0x235778`). A new account (`0x238d8c`) uses the chosen name as both nick
and uniquenick, with an e-mail address and password and no CD key. The
shared services handle this unchanged (**emulator:** creating an account in
the game and signing in again).

## Match settings

**Client** (`0x14ecf4`): before online play the game reads gstats profile 1,
public read-only, index 0 with an empty key list, and looks up its settings
by name. A missing or non-numeric value takes the client's default:

| Settings | Defaults |
| --- | --- |
| `turnlength`, `numreinf`, `reinffreq` | 90, 4, 4 |
| `mintboxlen`, `maxtboxlen` | 2, 15 |
| `hmpingthreshold`, `lowestrank` | 5000, 1000 |
| `eloexpdiv`, `eloinitscore`, `pntsdiv` | 600, 1000, 100 |
| `scoreunit`, `scorevehicle`, `scorehq`, `scoremission` | 2, 1, 1500, 4000 |
| `expdmgdealtsld`, `expdmgdealtvhc`, `expdmgsust`, `expdmgfnddealt` | 2, 1, 0, -3 |
| `exphqcapt`, `expwon`, `explost` | 2000, 7500, 2000 |
| `explvl0` to `explvl11` | 0, 500, 2000, 5000, 10000, 15000, 25000, 40000, 60000, 85000, 125000, 200000 |
| `smlnumplrs`, `mdmnumplrs`, `lrgnumplrs` | 2, 4, 8 |
| `smlsearchto`, `mdmsearchto`, `lrgsearchto` | 0, 30000, 60000 |
| `gmjointo`, `gmmeshto`, `hmconfirmto`, `rnkupdateto`, `settingselto` | 7000, 4000, 15000, 7000, 30000 |

renwspy stores no settings, so the game uses its own (**emulator:** it reads
the empty slot at each sign-in and goes on to ranked play). The slot belongs to
the game, not to a player: it answers success with no data even when no
profile 1 exists ([game slots](../../services/gstats.md#persist-types-and-slots)).
Clients cannot write it (type 2). An operator can change a setting by
storing keyed values in that slot.

## Results

**Client:** a gstats snapshot is sent at the start (`done` 0) and at the end
(`done` 1) of a match (`0x146ecc`). It holds every player: `pid_<n>`,
`auth_<n>`, and the match's change of each value.

| Key | Value |
| --- | --- |
| `sp` | rating change from the client's Elo formula (`0x0e2c6c`), may be negative |
| `ep`, `wins`, `games`, `ptime` | experience, wins, games, seconds played |
| `euk`, `oukbe`, `hqs` | "Units killed", "Units lost" and "HQs captured" on the rankings screen |

The reporter sends its own session challenge to the other players, who
answer with the hex MD5 of their password and that challenge (`0x257008`,
`0x2572a0`).

The screens show `sp` and `ep` divided by 100 (`pntsdiv`).

**Emulator:**

- Every console opens its own snapshot when the match is launched, within
  40 ms of the others, with every player's `auth_<n>` already in it; the
  proofs verify. The session is not signed in (`\authp\` is never sent).
- Player 0 is the reporter itself.
- A player who quits is told the match counts as lost. When the guest quits,
  only the host reports. When the host quits, **both** report, each with
  itself as the winner, the host first and the other player 50 to 100 ms
  later; `ptime` differs too (41 and 26).
- A new player's first win or loss moves `sp` by 2000 to 3912, so a rating of
  1000 can drop below zero. The client shows a negative rating as 0 and
  counts its next result from 0.

Server rules (**candidate**: nothing in the client fixes them):

- A result counts when it names 2 to 8 different profiles, every value is a
  whole number within a million, only `sp` is negative, and the session's
  proved profile, if any, is among them.
- With `RENWSPY_SQUADCMD_PROOFS` on, one wrong `auth_<n>`, or none at all,
  rejects the result, as does a result stored without its session's challenge.
  The game makes its proofs from the password itself, so they only verify for
  accounts with an encrypted copy of it (`RENWSPY_PASSWORD_KEY_FILE`). The
  shared check also accepts a proof made from the password's MD5
  ([accounts](../../services/accounts.md#passwords)), which this game never
  sends.
- A player whose proof is missing (their console never answered) is left out
  and the others count; an earlier report that credited that player then
  stands for them.
- Ratings start at 1000, the client's default, add every `sp`, and never go
  below 0.
- A player's reports opened within 20 seconds of the first are one match (the
  nearest, when two matches are that close: consoles open theirs together),
  and the last to complete replaces the others: a host who quits always
  reports before the players it left, so it does not keep the win. If the remaining player's report never arrives, the host's counts.
  A report can replace one for 6 hours, after which snapstats drops an
  unfinished report anyway. Ratings follow the order matches started in.

## Ranking pages

**Client:** `toplist.asp?n=10` is the top list (`0x255a6c`).
`proxlist.asp?pid=<p>&ab=<a>` (`0x255b58`) is a player with `a` players above and below (**inferred**; the client sends
0 or 5). The reply, parsed from `0x28f808`, is one line per player, ended by
`\n` alone:

```
pid=<p>;name=<uniquenick>;rank=<r>;sp=<rating>;ep=..;euk=..;oukbe=..;wins=..;games=..;hqs=..;ptime=..
```

Lines without `pid` are skipped and an empty reply is accepted. An HTTP error
or 30 seconds of silence on the player's own row stops ranked play, so
renwspy serves the last known totals when new results cannot be applied
within 2 seconds. The parser also knows a `passwd` key, which renwspy never
sends.

**Candidate:** rank is the position by rating, then wins, then lower profile
ID. A player without a counted match gets one line with `sp` 1000, zero
totals and no `rank`, and is not on the top list. **Emulator:** its screen
shows Neophyte, 10 skill points and zeros; after a match the screen shows the
new totals and rank.

## Retail tests

Unconfirmed:

- Anything on real consoles, and two consoles meeting through NAT
  negotiation.
- A match played to its end: whether the guest reports too, and the values of
  `euk`, `oukbe` and `hqs`.
- Matches of 4 and 8 players, and what is reported when one of several leaves.
- The top 10 and nearest 10 screens (their pages are fetched; only the
  personal statistics were looked at).
