# TOCA Race Driver 3 (PS2)

TOCA Race Driver 3 on PlayStation 2 (`rdriver3ps2`, game 1280; the demo is
`rdriver3ps2d`, 1281) uses GameSpy for GP sign-in and account creation, the
master server (QR2 hosting and server browsing), NAT negotiation, and gstats
persistent storage. ReOpenedSpy serves it with the shared services and
catalog data only: there is no `internal/games` package for it.

Evidence labels:
- **client:** read from client code, `SLUS_211.82` (US) addresses.
- **observed:** seen on production on 2026-12-15: two test profiles signed
  in, one hosted a rated lobby, the other joined through the relay, and
  they raced.
- **candidate:** not yet confirmed.

## Sign-in and accounts

**Client:** the GP SDK keeps a refused `\newuser\` connection in the
negotiating state unless the error is fatal, and the next attempt then fails
locally with a stale "username is in use". ReOpenedSpy makes the newuser
errors fatal for that reason ([GP differences](../../services/gp.md#upstream)).

## Ratings

The game rates its players itself and keeps each player's ratings in their
own gstats persistent record. Nothing else about a race reaches the server:
the game never sends `\newgame\` or `\updgame\`, so there are no match
reports.

**Client:**
- The storage wrapper (`OnlineStorage.cpp`, `0x00433e18` get and
  `0x00433ec8` set) only reads and writes the signed-in player's own profile,
  with `ptype` 1 (private read-write) and `dindex` 1.
- A new record (`0x003431f8`) holds one 12-bit rating per championship
  board, bit-packed two to three bytes, each set to 1500. The count is
  `NumChampBoards` from `Leaderboards.ini` (115).
- After a race (`0x00342dd8`, then `0x00346e28`) the game reads the record,
  updates the ratings and writes the record back.

**Observed:** each player's record is 252 bytes. The rating table starts
at offset 64, after a 64-byte header, and a 12-byte tail follows it. After
one rated race on championship board 57 (`gtlif`, the Global GT Lights
lobby) the loser's rating there was 1490 and the winner's 1510; every other
board stayed at 1500. The header and the tail are not decoded
(**candidate**).

## Leaderboards

**Client:** the disc carries `Leaderboards.ini` with 847 boards: boards 0
to 3 (not decoded), 9 "spoke" boards (car classes such as `OPEN_WHEEL` and
`HONDA`, from `FirstSpokeBoard` 4), 115 championship boards (from 13) and
720 lap-time boards, one per championship and track (from 128). The code that shows
downloaded results is present (`0x003457a0`, `0x003445d8`, `0x00344870`),
but the function the leaderboard screen calls to download them
(`0x00436b00`, from `0x00345510`) is empty: it returns 0 without sending
anything. The download is stubbed out in the retail build, so no server
reply can fill the leaderboards.

## Hosting

**Client** (QR2 SDK, `0x0043cda0`): after a host's first heartbeat the game
waits 10 seconds for the master's challenge, resends the heartbeat up to
three times, and then reports error 5 ("No challenge value was received
from the master server"). The game shows this as "The GameSpy master server
could not access this session. Please check your Proxy or Router settings."
The master answers every heartbeat from an unlisted server with a challenge
([QR registration](../../services/qr.md#registration)), so the message means
about 40 seconds with no heartbeat reaching the master or no challenge
reaching the host: a restart of the game service, or the host's network.

**Observed:** a host on production was listed, and a second console joined
it through NAT negotiation and the relay.

## Retail tests

- **Candidate:** the leaderboard screens show an empty or "unavailable"
  state rather than hanging.
- **Candidate:** the lobby's R and CR columns show the ratings from the
  record, and a rating changes only on the championship board raced.
- **Candidate:** what the record's header and tail hold.
- **Candidate:** a host that sees "could not access this session" was
  cut off by a restart or its own network; record the time and check
  the QR log for its heartbeats.
