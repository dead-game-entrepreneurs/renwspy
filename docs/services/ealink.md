# EA account links

Package `internal/service/ealink`, storage domain `ea`
(`internal/storage/ea.go`, migration `0013_ea.sql`).

## Role

EA titles of the GameSpy era sign in to EA's FESL first, then present a
GameSpy pre-authentication ticket to GP. FESL is EA's service, not
GameSpy's, so it runs in [Rei Nation](https://github.com/dead-game-entrepreneurs/rei-nation),
the EA Nation revival, with EA accounts and personas shared with Rei Nation's
other titles. renwspy keeps everything GameSpy: GP, buddies, peerchat and
Battlefield 2142's stats site.

This endpoint joins the two. When a player selects a persona or asks for a
ticket, Rei Nation asks renwspy for the GameSpy user and profile linked to
its account and persona, creating them the first time, and for a ticket GP
accepts. It plays the part OpenSpy's FESL server played when it called its
web backend (read from upstream: openspy-core
`code/FESL/server/commands/basic/handle_gamespy_preauth.cpp`, through
`code/SharedTasks/src/OS/SharedTasks/Auth/AuthTasks.cpp`, to openspy-web-backend
`Controllers/Presence/AuthController.cs` `GenAuthTicket`).

| Rei Nation | GameSpy |
| --- | --- |
| account (ID, name) | user with partner code 20, e-mail `<account ID>@ea`, a random password; account profile in namespace 1 whose nick and unique nick are the account name |
| persona (ID, name) | profile of that user in namespace 2, nick and unique nick the persona name |

Partner code 20 and namespaces 1 and 2 are the ones OpenSpy's FESL used
(read from upstream: `code/core/OS/OpenSpy.h` `OS_EA_PARTNER_CODE`, used by
`commands/basic/handle_login.cpp` and `handle_add_account.cpp`; namespaces in
`FESLPeer.h`), so BF2142's GameSpy side sees the same shape as before. GP
takes only tickets for these users: no one knows their passwords. That GP
accepts these tickets is covered by tests against renwspy's own pre-auth
check (`ProofPreAuth`); no retail client has presented one
([retail tests](#retail-tests)).

## Transport

`POST /api/ea/v1/link` on the health listener (`RENWSPY_HTTP_BIND`, loopback
by default), from loopback peers only, with `Authorization: Bearer <token>`.
The token is read from `RENWSPY_EA_LINK_TOKEN_FILE` (at least 32
characters, whitespace trimmed); without it the path answers 404. Rei Nation
runs on the same host with host networking and holds the same token, in
`REI_NATION_BF2142_LINK_TOKEN_FILE` (Rei Nation `docs/games/bf2142/fesl.md`).
`make secrets` writes `secrets/ea_link_token`; Rei Nation's `make bf2142-certs
LINK_TOKEN=<path to it>` copies it.

Request (one JSON object, unknown fields refused, at most 4 KiB):

| Field | Meaning |
| --- | --- |
| `account_id`, `account` | Rei Nation account ID (positive) and name; required |
| `persona_id`, `persona` | Rei Nation persona ID and name; both or neither |
| `ticket` | `true` asks for a pre-auth ticket |

Response 200: `user_id`, `profile_id` (the persona's profile, else the
account profile), and with `ticket` also `ticket` and `challenge`
(`accounts.GenAuthTicket`, the same ticket and challenge FESL sent before).

| Status | When |
| --- | --- |
| 400 | body is not one JSON object as above (trailing data included) |
| 401 | missing or wrong token |
| 403 | peer is not loopback |
| 404 | `RENWSPY_EA_LINK_TOKEN_FILE` is not set |
| 413 | body over 4 KiB |
| 409 | a GameSpy profile renwspy did not link holds the name |
| 422 | missing IDs or names, a persona ID linked to another account, or a name GameSpy's rules refuse |
| 500 | storage or accounts failure |

## Rules

- **Find or create.** The first call for an account registers the user and
  account profile and stores the link (`ea_users`); later calls find it.
  Names are taken from the first call: Rei Nation does not rename accounts.
- **Personas.** The first call for a persona ID creates its profile and
  stores the link (`ea_personas`). Rei Nation keeps a deleted persona's name
  reserved (its `personas.name` stays unique), so a new persona ID never
  arrives with a linked name today. Should one, the link moves to the new ID
  when the account is the same (the profile and its stats stay), and
  otherwise the old profile is deleted and a new one made. This is renwspy's
  own rule, with no upstream counterpart; that Rei Nation never sends such a
  persona is a candidate. A name held by a
  profile with no link (made through GP) is refused with 409.
- **Failed writes.** When storing a link fails after its user or profile was
  made, that record is soft-deleted (within 5 seconds, as the undo holds the
  link lock), freeing the e-mail and name, so a retry starts over. A profile
  the user already had with that name is reused and never undone. Should the undo also fail (logged at error), or the process
  stop between the two writes, the record keeps the name and the retry gets
  409 until an operator deletes it.
- **One at a time.** Links are made under one lock, so two first calls for
  the same account do not create two users.
- **Deletion.** Rei Nation does not report deleted personas; their profiles
  stay until the name is reused.

## Logging

At info: `ea account linked` (account ID and name, user and profile IDs),
`ea persona linked`, `ea persona relinked`, `ea persona retired`,
`ea preauth ticket issued` (account and profile IDs), `ea link refused`
(IDs, `reason`); a wrong token at warn; `ea link failed` (IDs, `err`) and
`ea link undo failed` at error. Tickets, challenges and the token are
never logged.

## Retail tests

Candidates, not yet checked with a retail Battlefield 2142:

- That GP accepts a ticket this endpoint issued, as it did OpenSpy's.
- That Rei Nation never sends a new persona ID with a name already linked,
  so the relink rule stays unused.

## Upstream

New in renwspy. Upstream ran FESL itself (openspy-core `code/FESL`), with EA
accounts stored as GameSpy users (`handle_add_account.cpp` registers one with
`OS_EA_PARTNER_CODE`); its port moved to Rei Nation with this
endpoint, and its entitlement tables (`0005_fesl.sql`) were dropped by
`0013_ea.sql`.
