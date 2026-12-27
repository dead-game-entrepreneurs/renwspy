# Infected (PSP)

`infectedpsp` (game 1248), with `infectedpspam` (1249) for automatch. It uses
the shared services only: there is no `internal/games` package for it. Online
play is a two-player Deathmatch found by automatch, five minutes or 100 kills:
**client** (`0x0d65c4`), going online always sets the mode to `DM`.

Evidence labels: **client** = read from client code; **observed** = seen on
2026-12-26 between two copies of the US disc (ULUS-10054, version 1.02) in
PPSSPP on one computer, against renwspy with an in-memory store; **candidate**
= not confirmed. Nothing here was seen on a PSP. Both copies use UDP port
6500, so the second was patched in memory to use 6600. Addresses are virtual
in that disc's `BOOT.BIN` (file offset = address + `0x80`).

## Hosts

**Client:** the GameSpy names for `infectedpsp` (`available`, `master`,
`ms<N>`), `peerchat`, `gamestats`, `natneg1` and `natneg2`, all under
`gamespy.com`, plus two of its own:

| Name | Use |
| --- | --- |
| `nat.infected.com` | [RT address lookup](../../services/rtnat.md), UDP 10070; needed to play |
| `stats.infected.com` | the publisher's stats page, opened in a browser module; not served |

A `gamespy.com` wildcard does not cover `nat.infected.com`: it needs its own
DNS record.

## Sign-in

**Observed:** the game never connects to GP. The chat nick is 12 hex
digits (the console's MAC address, **candidate**), `_` and the officer's name,
and gstats authenticates the game without a player.

## Matchmaking

**Client:** automatch reports as `infectedpspam`, two players at most, with
the custom keys `viralid` (`0x33`), `playerid` (`0x34`) and `netverid`
(`0x35`); a host whose `netverid` is not 139 is skipped.

**Observed:** the first player hosts and waits on "Looking for victim...";
the second joins its staging room. Sometimes each leaves its own room to join
the other's; that both keep looking for hosts while they wait is a
**candidate** for the cause. They then retry, or show
"Failed to connect to matchmaking server" and the player has to search again.

## Connecting

**Client** (`0x0d67ac`): the guest connects straight to the host when the host
has a public address, or to the host's private address when both share one
public address. Otherwise the two use [NAT negotiation](../../services/natneg.md),
and then:

1. each looks up its RT socket's public address at `nat.infected.com`
   (`0x0d45d4`);
2. they swap those addresses over the negotiated socket;
3. the match runs between the RT sockets, on UDP port 6000 plus a random 0
   to 999.

**Client** (`0x0d5a08`): without an answer in step 1 the game never marks
itself ready, and the "connecting" screen has no timeout for that case.

**Observed**, with the route choice patched in memory to always negotiate,
because two copies on one computer otherwise take the direct route:

| Lookup | Result |
| --- | --- |
| no answer | both stay on "Found victim. Connecting..." |
| answered by renwspy | both reach the lobby and play the match |

**Observed:** on the direct route both copies reach the lobby without any
lookup.

The [relay](../../services/relay.md) stands in for the negotiated GameSpy
socket only, not the RT sockets, so it cannot carry a match between players
whose routers block direct connections (**candidate**).

## Infection reports

**Client** (`0x0ab9b0`): infections are reported as gstats snapshots without a
signed-in profile. **Observed:** when a match ends each player sends one, both
with the same `hostname`:

```
hostname=<host's chat nick>_<8 hex digits>  gametype=NETDM  players=2  win=<n>
player_<i>  virus_<i>  city_<i>  kills_<i>  deaths_<i>
```

**Observed:** player 0 is the sender and `win` is the winner's index: the
winner's report said 0 and the loser's 1, each listing itself first.

**Client:** no code that reads the reports back was found; the results were
shown on the stats page, which is not served. renwspy keeps the snapshots and
does nothing more with them.

**Client** (`0x0a8400`): a match tied when its time runs out goes to Sudden
Death. **Observed:** a 0-0 match kept running after the clock reached zero,
until one player surrendered. That player was infected, the other won, and
both returned to the menu.

**Client** (`0x0d57b0`): the game asks for the key `web` of profile 1's public
read-only record 0. **Observed:** it asks right after some gstats sign-ins,
not all, and plays on when that profile does not exist. What the value is for
was not traced; the stats page's address is a **candidate**.

**Observed:** without that profile, Track Your Virus starts the game's browser
module, which has no page to show, and returns to the menu.

## Retail tests

- A match between two homes, and on real PSPs.
- Whether players whose routers block direct connections can play at all.
- Whether the chat nick's hex digits are the console's MAC address.
- A match won by kills; the observed one ended by surrender.
- How often two players miss each other in matchmaking over real
  connections, and why.
- What the `web` value is for.
- The PAL disc.
