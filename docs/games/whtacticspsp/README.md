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
choice nothing in the client fixes. Nothing here has been observed in a
retail run yet. Addresses are virtual in `BOOT.BIN` of the US disc
(ULUS-10313, version 1.01; file offset = address + `0xc0`).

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
- The ordinary room list of `whtacticspsp` is requested too, with
  `groupid is null` or a group (`0x0a2b04`). No group room is joined
  (**inferred**), so the catalog has no groups for this game.

OpenSpy's game list has no secret key for `whtacticspspam`. Every automatch
report was refused with "No such gamename" and every automatch search with
"Invalid target gamename", so two players could never meet. The catalog now
has the client's key. **Upstream:** many other automatch names lack a key
as well; whether their games use automatch has not been checked.

## Chat

**Client** (`0x0a15b4`): the game appends `-wtc` to a player's account name
and asks the Peer SDK whether that nick hosts the staging room, which
decides who hosts the match. Peerchat therefore gives `<uniquenick>-wtc` to
namespace 34 ([login nicks](../../services/peerchat.md#login-nicks)). That
the chat login uses namespace 34 is **inferred** from the parameters above.

## Accounts

**Client:** `gpInitialize` with product 10883, namespace 34, partner 0
(`0x235778`). A new account (`0x238d8c`) uses the chosen name as both nick
and uniquenick, with an e-mail address and password and no CD key. The
shared services handle this unchanged.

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

renwspy stores no settings, so the game uses its own. The slot belongs to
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
| `ep`, `wins`, `games`, `ptime` | experience, wins, games, seconds played (names **inferred**) |
| `euk`, `oukbe`, `hqs` | enemy units killed, own units killed by the enemy, headquarters (**inferred**) |

The reporter sends its own session challenge to the other players, who
answer with the hex MD5 of their password and that challenge (`0x257008`,
`0x2572a0`).

Server rules:

- A result counts when it names 2 to 8 different profiles, every value is a
  whole number within a million, only `sp` is negative, and the session's
  proved profile, if any, is among them.
- With `RENWSPY_SQUADCMD_PROOFS` on, one wrong `auth_<n>`, or none at all,
  rejects the result. A player whose proof is missing (their console never
  answered) is left out and the others count (**candidate**).
- Ratings start at 1000, the client's default, and add every `sp`.
- It is not settled whether only one player reports. A second result for the
  same players within a minute is taken as the same match (**candidate**).

## Ranking pages

**Client:** `toplist.asp?n=10` is the top list. `proxlist.asp?pid=<p>&ab=<a>`
is a player with `a` players above and below (**inferred**; the client sends
0 or 5). The reply is one line per player, ended by `\n` alone:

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
totals and no `rank`, and is not on the top list.

## Retail tests

All unconfirmed:

- Two consoles find each other through automatch and start a match, directly
  and through NAT negotiation.
- The staging room's host check works with `-wtc` nicks.
- Creating an account and signing in with it.
- Which players send the final snapshot, what is sent when a player leaves,
  and that the proofs verify.
- Both ranking pages, and what an unranked player's screen shows.
- That the game's own settings load from the empty slot.
