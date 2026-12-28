# Battlefield 2142

| Part | Where |
| --- | --- |
| FESL sign-in (`bf2142-pc.fesl.ea.com`, TCP 18300): EA accounts, soldiers, entitlements | [Rei Nation](https://github.com/dead-game-entrepreneurs/rei-nation) (`internal/games/bf2142`, its `docs/games/bf2142/`) |
| GameSpy pre-auth tickets and the soldiers' GameSpy profiles | [EA account links](../../services/ealink.md), asked by Rei Nation |
| GP, server lists (`bf2142`, ID 1477), peerchat | the shared services |
| Stats: snapshot processor and the stella site (`stella`, ID 1324) | [stats](stats.md) |

The game signs in to FESL, selects a soldier, and asks FESL for a GameSpy
ticket (`GameSpyPreAuth`). Rei Nation gets the ticket from renwspy for the
soldier's linked GameSpy profile, and the game logs in to GP with it (read
from upstream openspy-core `code/FESL/server/commands/basic/handle_gamespy_preauth.cpp`
and openspy-web-backend `Controllers/Presence/AuthController.cs`, covered by
tests; no retail client has signed in this way yet: [retail tests](#retail-tests)). Until
December 2026 renwspy ran the FESL port of OpenSpy itself; it never ran on the
public server, and no BF2142 accounts existed when it moved.

## Retail tests

- A retail client signing in through Rei Nation's FESL and then to GP with
  the ticket renwspy issued for the soldier's profile (candidate).
- That tickets from the 512-bit pre-auth key fit the client's 255-byte auth
  token field (read from upstream's `PresencePreAuthPrivateKey` sizing;
  [accounts](../../services/accounts.md)).
