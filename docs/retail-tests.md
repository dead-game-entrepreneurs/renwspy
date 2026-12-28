# Retail tests

Little in renwspy has yet been checked against a retail game; what has is
labelled **observed** on its page with the game, build and date. Squad
Command's results come from an emulator, not a console, so they are labelled
**emulator** and still need a retail test. Each service
page ends with a **Retail tests** section listing its unverified claims,
labelled by evidence (read from upstream code, read from client code, or a
candidate). Record results there, with the game, disc or build, and date.

- [QR](services/qr.md#retail-tests) and [server browsing](services/sb.md#retail-tests):
  whether SvR 2006 joins work under PCSX2 with the private address listed
  as 0.0.0.0, and whether two consoles behind one router are relayed into
  a match
- [NAT negotiation](services/natneg.md#retail-tests) and the [relay](services/relay.md#retail-tests):
  most important is whether games accept a relay endpoint in CONNECT
  (observed for Black Hawk Down, PS2); then the adaptive prediction's
  symmetric-mapping check and filtering classes on real symmetric and
  carrier-grade NATs, and whether rematches after a relayed game connect
- [RT address lookup](services/rtnat.md#retail-tests) and
  [Infected](games/infectedpsp/README.md#retail-tests), observed only in
  PPSSPP so far: a match between two homes and on real PSPs; whether players
  whose routers block direct connections can play, as the relay does not cover
  the RT sockets; whether the chat nick is the console's MAC address; whether
  other games use the lookup; how often automatch players miss each other, and
  why; what the `web` value is for; a match won by kills; and the PAL disc
- [Battlefield 2142](games/bf2142/README.md#retail-tests) and
  [EA account links](services/ealink.md#retail-tests): signing in through
  Rei Nation's FESL, then to GP with renwspy's ticket (and that the ticket
  fits the client); whether the persona relink rule is ever used
- [Accounts](services/accounts.md#retail-tests), [GP](services/gp.md#retail-tests),
  [search](services/search.md#retail-tests)
- [gstats](services/gstats.md#retail-tests) (notably which games send a
  password proof in `\authp\`, SvR 2006's backslash keyed blob reads, and
  Squad Command's empty settings slot) and [CD key](services/cdkey.md#retail-tests)
- [Peerchat](services/peerchat.md#retail-tests): whether WWE SmackDown! vs.
  Raw 2006 readies sync and matches start with `-thq` nicks, and whether
  other partner-namespace games accept bare-uniquenick nicks (AND1: Streetball
  Online, namespace 19, and the unidentified games in namespaces 13
  and 17); whether SvR 2006 joins work with the host listed first (also from two
  consoles behind one IP),
  and whether its lobby list shows `numwaiting`; whether consoles accept
  the generated `X<ip>X|0` username
- [NAS](services/nas.md#retail-tests): that a DS takes the Wii-signed chain
  over SSL 3.0, the reply format, the token's length and GP's `\lc\2\`
  user ID for a DS; that a client offering TLS accepts an SSL 3.0 reply
- [UT master](services/utmaster.md#retail-tests)
- [Web services](services/web.md#retail-tests)
- [Black Hawk Down announcements](games/blkhwkdnps2/announcements.md#retail-tests):
  the list and message formats on both games; which `<lang>` each disc
  requests, and per-language lists.
- [Black Hawk Down leaderboards](games/blkhwkdnps2/leaderboards.md#retail-tests):
  the reply format and the server's merit and rank; whether its `auth_<n>` keys are the same
  password-and-challenge proof as Mortal Kombat: Armageddon's `aut_0`
  ([snapstats](services/snapstats.md#proofs))
- [Mortal Kombat: Armageddon](games/mkarmps2/README.md#retail-tests): the
  stats screens and news with the served XML (and a news body's longest
  length, set to 4096 characters by the server), and what `ft`, `dto` and Motor
  Kombat places mean; that a console's `aut_0` verifies (password plus session
  challenge, read from client code); that the PAL disc (`mkarmpalps2`) matches the US one; what
  the six-field `page_type` 2 record is for; and that `pro` names the player
  who dropped
- [Mortal Kombat: Deception](games/mkdeceptionps2/README.md#retail-tests):
  the match report keys and results read from client code (round winners,
  puzzle survivors, the chess score); that a finished match sends two
  reports with the same `unique_game_id`; which player `profile_aborted`
  names; that `fatality` is a fatality finish; whether the game publishes lobby keys only from a sign-in copy
  and the lobby shows the overlay's current stats; that every sign-in sends
  a profile snapshot; the stats screens and news; and the PAL disc
  (`mkdeceppalps2`)
- [Conflict: Global Terror](games/conflictsops2/README.md#retail-tests): whether
  a recipient shows and accepts a request with a short or empty reason now
  that GP pads it
- [Midnight Club 3: DUB Edition](games/mclub3ps2/README.md#retail-tests):
  the leaderboard screens with served values, the stat actions, every club
  task, on the original disc and on Remix
- [Sniper Elite (PC)](games/sniperelpc/README.md#retail-tests): both
  leaderboards with served rows, paging both ways and the war record; that
  snapshot mission numbers match the boards'; that `auth_0` verifies; that
  the row fetched right after a mission shows that run; the multiplayer side.
  Server candidates to confirm: a mission's best is its highest total (equal
  totals: the run completed first); the overall score is the sum of mission
  bests; rank is board position; `pid=` windows centre on the player and
  `score=` windows hold the run of equal totals with a neighbour each side;
  replies may exceed `rows` for long ties
- [Tony Hawk's Underground (PC)](games/thps5pc/README.md#retail-tests):
  that an account gets past the stats step after login now that `getpd`
  replies report the address of an empty string as their length; that the
  boards are empty straight after signing in and show served rows, without
  a crash, after hosting; that the monthly stats screens open with an empty
  board; that rounds count (`auth_<n>` verifies)
- [Tony Hawk's Underground 2 (PC)](games/thps6pc/README.md#retail-tests):
  that the served `motd.dat` is accepted and shown and the game goes on to
  GP login and the Beenox lobby; that the text shows on one line and which
  characters the font draws; that the empty `motd.asp` reply is harmless;
  the same board checks as THUG; that rounds count and the personal stats
  screen shows each level's bests on the right level, `st` included
- [TOCA Race Driver 3](games/rdriver3ps2/README.md#retail-tests): the
  empty leaderboard screens, the lobby's ratings, the rating record's header
  and tail, and the cause of "could not access this session" when hosting
- [WWE SmackDown! vs. RAW 2006](games/smackdn2ps2/README.md#retail-tests):
  the rankings boards and My Record with served values; what `RES` 3 means
  and how the two title-defense boards differ; that only the host reports a
  1v1 (the two-minute duplicate skip relies on it); that a disconnect counts
  as a played match and ends the streak; the ranking order and tie-break
- [Warhammer 40,000: Squad Command](games/whtacticspsp/README.md#retail-tests):
  checked in an emulator only (sign-in, automatch, matches ended by quitting,
  results, rankings). Real consoles and NAT negotiation first, then a match
  played to its end and matches of 4 and 8 players; whether reports opened
  within 20 seconds are always one match and the last to complete is right,
  whether a proof is ever missing (such a result is rejected), whether `-wtc` chat nicks work, the ranking order and tie-break, a player
  without matches' row, the last known totals after 2 seconds, the empty
  settings slot, and the other
  [server rules](games/whtacticspsp/README.md#results)
- [Server stats](services/registry.md#stats): the names behind games' numbered
  settings, such as Midnight Club 3's `city` and `type` (observed in a retail
  heartbeat on 2026-12-11: `gamemode` `openstaging`, `city` 3, `type` 4)
