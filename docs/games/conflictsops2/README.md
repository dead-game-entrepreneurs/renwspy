# Conflict: Global Terror / Global Storm (PS2)

`conflictsops2` (game 1039, GP namespace 1; catalog name "Conflict: Special
Ops PS2"). Sold as *Conflict: Global Terror* in North America and *Conflict:
Global Storm* in Europe. Package `internal/games/conflictsops2` holds one
quirk: the reason of a [GP](../../services/gp.md) buddy request.

Evidence labels: **client** = read from client code (US disc `SLUS_211.72`,
`SYSTEM.CNF` version 1.02; addresses are virtual, file offset = address -
`0xff000`); **observed** = a production run; **candidate** = a server-side
choice nothing in the client fixes. The executable embeds GameSpy's GP SDK
(source paths `Gamelib3/Gamespy/gp/gpi*.c`), so SDK functions are named
after their asserts and strings.

## Buddy requests

A `\bm\2` buddy request whose reason is shorter than four bytes **hangs the
recipient's console**, and keeps hanging it at every login while the request
stays pending, because GP re-sends pending requests after `\lc\2`.

**Observed** (production, 2026-12-16): a Conflict player sent requests with
the reasons `aa`, `bon` and `n@@` to three Conflict players who were online.
Each recipient stopped sending anything at that moment (no further
`\status\`) and its connection was reset minutes later. One of them then
logged in seven times over the next 20 hours. Each time the login was
accepted and the client sent nothing more (no `\inviteto\`, no peerchat or
gstats connection, which every other Conflict login opens within two
seconds) until the console was reset. The sender was unaffected.

**Client.** The SDK's `gpiProcessRecvBuddyMessage` (`0x42d368`) handles
`\bm\2` as the SDK always did: it needs `|signed|` followed by exactly 32
characters, cuts the message at `|signed|`, and passes the text before it to
the game's `GP_RECV_BUDDY_REQUEST` callback (SDK slot `+0x1c8`) in a 0x401-byte
`reason` field. The game registers that callback as `0x3814f8`
(`gpSetCallback(conn, 1, 0x3814f8, ...)` at `0x37c2b8` in `0x37c1a0`). It stores
the request in one of 16 slots and copies the reason with

```c
strncpy(slot->reason, arg->reason, strlen(arg->reason) - 4);  // 0x3815f0
```

(`strlen` is `0x4c7960`, `strncpy` newlib's `0x4c7e28`). The length is
unsigned: a reason of 0 to 3 bytes asks `strncpy` to copy, and then zero-pad,
about 4 GB, which runs over the game's memory. The same copy is made for a
request from a profile already shown in a list (`0x381680`, after a
`memset` of 0x100 bytes). Both destinations are 0x100 bytes, so a reason of
more than 0x104 bytes overruns them too.

The game itself sends either the text the player typed or the empty string
(`gpSendBuddyRequest` at `0x42c098`, called from `0x380350` and `0x3804d0`
with `""` at `0x6073b0` as the default), never four extra bytes. So with any
server that relays the reason unchanged, as OpenSpy does
(`openspy-core` GP `SendBuddyRequest`), a request sent from Conflict hangs a
Conflict recipient unless the player typed at least four characters. The
callback suggests that GameSpy's own server delivered four more bytes than
the sender wrote; what they were is a **candidate** question.

**Server.** GP's `RequestReasons` hook
([GP options](../../services/gp.md#per-game-request-reasons)) passes the reason
through `conflictsops2.RequestReason` for each recipient connection logged in
as `conflictsops2`, both live and when pending requests are replayed at
login. It keeps at most 255 bytes of text (cut on a UTF-8 boundary) and
appends four spaces, which the client's copy removes again. The copy is then
at most 255 bytes, leaving the buffer's last byte as it was. Recipients in
other games, including other connections of the same profile, get the reason
unchanged.

## Retail tests

- Whether a Conflict recipient now shows the request and its text, and
  accepts it (`\authadd\`), after a request with an empty or short reason.
- Whether the four padding bytes are ever shown (they should be cut).
- The buddy-message callback (`0x381748`, `GP_RECV_BUDDY_MESSAGE`) copies
  `strlen(msg)` bytes into a 0x100-byte slot field without the `- 4` and,
  when the sender is not yet in a slot, without a length check (**client**).
  A `\bm\1` longer than 255 bytes to a Conflict player may overrun it too;
  GP does not cap message length (**candidate**).
