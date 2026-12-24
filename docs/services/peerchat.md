# Peerchat

Package `internal/service/peerchat`, wire helpers in
`pkg/protocol/peerchat`, storage domain `peerchat`
(`internal/storage/peerchat.go`, migration `0004_peerchat.sql`).

## Role

GameSpy's IRC server ("peerchat"): the title lobbies (`#GSP!<gamename>`),
group rooms (`#GPG!<groupid>`), staging rooms (`#GSP!<gamename>!<host>`) and
in-game chat of the GameSpy Peer and Chat SDKs, with GameSpy's extensions:
the `CRYPT` stream cipher, profile logins, per-user, per-channel and
per-channel-user key/value stores with broadcast keys, and operator tools
for persistent bans and channel settings.

Upstream ran several peerchat processes sharing Redis and fanning events out
over RabbitMQ; renwspy runs one in-memory server in the `chat` runtime. All
channel and user state is guarded by `Runtime.Mu`; only usermodes,
chanprops and global operators are persistent.

| Listener | Port | Protocol |
| --- | --- | --- |
| `peerchat` | 6667 | TCP, CRLF-terminated lines; encrypted after `CRYPT` |

## Wire format

- Lines end in `\n`; every whitespace character except the space (`\r`,
  tabs) is removed (`OS::strip_whitespace`). Fields are split on spaces and
  empty fields dropped. There is no generic IRC trailing parameter: each
  command rejoins a field starting with `:` and the fields after it itself
  (noted per command below).
- Numerics are `:s NNN <nick> [<target>] [:]<text>` — the prefix is always
  `s` (upstream `Server::getServerName`), `<nick>` is `*` before `NICK`.
- Messages are `:<from> TYPE [<dest>] [<target>] [:<text>]`. `<from>` is
  `nick!username@<addr>` where `<addr>` is the client's IP only for viewers
  allowed to see it (global owners, and half-ops and above of a channel the
  sender is in); everyone else sees `*`. `SERVER!SERVER@*` (or `@0.0.0.0` for
  global owners) is the server pseudo-user; a bare `s` is the server itself.
  `MODE` text never has a colon ("without this, GameSpy Arcade doesn't
  process mode events", upstream `Driver.cpp`).
- Users in quiet user mode (`+q`) receive no messages at all, numerics only.
- Channel names are lowercased when a channel is created and every reply
  uses the lowercase name (upstream `CreateChannel`).
- Nicks: at most 32 bytes, not `*`, not starting with `# + : @`, first
  character in `A-}`, digits, `-` or `$%&()*,-./;` (only the leading run is
  checked, upstream `is_nick_valid`). Channels: at most 32 bytes, `#` then a
  letter or digit (`is_chan_valid`).

### Encryption (`CRYPT`)

`CRYPT des 1 <gamename>` (sent in clear). The server answers in clear
`:s 705 * <client challenge> <server challenge>`, two strings of 16
characters `[0-9A-Za-z]`, then encrypts everything it sends with the server
challenge and decrypts everything it receives with the client challenge,
each keyed with the game's secret key from the catalog (Luigi Auriemma's
`gs_peerchat`, an RC4 variant: the 16-byte challenge XORed with the
repeating secret key schedules the table). An unknown gamename closes the
connection with `ERROR: Closing Link: s (Invalid gamename)`. The game also
becomes the user's `gameid` and the game in the stats document.

### Registration

`NICK` and `USER` in either order; when both have arrived the server checks
the global usermodes for the channel name `x` (a matching ban closes the
connection with `KILLED - KLINE`, a matching gag sets user mode `+g`) and
sends:

```
:s 001 <nick> :Welcome to the <ServerName> <nick>
:s 002 <nick> :Your host is <ServerName>, running version 1.0
:s 003 <nick> :This server was created Fri Oct 19 1979 at 21:50:00 PDT
:s 004 <nick> s 1.0 iq biklmnopqustvhe
:s 375 <nick> :- (M) Message of the day - 
:s 372 <nick> :- Welcome to GameSpy
:s 376 <nick> :End of MOTD command
:s 377 <nick> :Your backend ID is <id>
```

A logged-in profile without a uniquenick gets `709` for `NICK *`. GameSpy
Arcade then sends `REGISTERNICK <ns> <uniquenick>` and waits for `001`; the
Peer SDK only marks the connection up in its `001` handler, and has failure
handlers for `708`, `710` and `711` (read from client code: GameSpy Arcade's
`Aphex.exe`, `0x5f2b60`, `0x5f31b0`, `0x5f3210` and `0x5f3240`). Upstream sent
nothing on success (upstream `server/commands/handle_registernick.cpp`), so
the first chat login never finished (**observed**: GameSpy Arcade 2.0.5,
build 5228, stayed on "Connecting" against OpenSpy, 2026-10-23, and failed
with "Registration Timeout" after 60 s against renwspy, 2026-12-12). When
the last `NICK` was a `NICK *` answered `709` and the connection has no nick,
a successful `REGISTERNICK` therefore takes the [login nick](#login-nicks) as
`NICK *` does, and registration completes once `USER` has arrived; if that
nick would fail the nick rules, the answer is `711` and nothing is stored
(a renwspy rule, still a [candidate](#retail-tests)). Otherwise a success
only sets the uniquenick. With this, Arcade's first chat login completes:
`001` follows the `REGISTERNICK` and Arcade joins its channels about 30 ms
later
(**observed**: GameSpy Arcade 2.0.5, build 5228, 2026-12-13).

`USER` may omit its username and realname. GameSpy's plain `chatConnect`
(no gamename, so no `CRYPT` or `USRIP`) sends them empty, and sends `USER`
before `NICK`:

```
USER  127.0.0.1 <server> :
NICK <nick>
```

**Client:** WWE SmackDown! vs. Raw (`SLUS_210.60`, US) opens such a
connection from its online overlay (`OnlineMenu.bin` in `BIN/BIN.PAC`, the
call at `0x51a5b4`), and the chat SDK in `SLUS_210.60` builds the two lines
above (`0x309e20`, `0x309d50`). Its callbacks react only to the welcome or a
nick error, so a refused `USER` leaves the game waiting. **Observed** on
2026-12-14: a console reconnecting right after a match logged only that
`NICK` and timed out after 60 s (`Registration Timeout`). The `USER` line
itself was not logged, because a `461` was not logged then; that it was this
line is read from the client code. **Upstream:** `USER` needs four
arguments (`server/Peer.cpp`, the `USER` command entry; `461` from its
dispatcher), and `server/commands/handle_user.cpp` keeps a lone `:` as the
realname, which fails the nick rule (`468`).

Empty fields are dropped when the line is split, so `USER` with three
fields whose last starts with `:` has no username. The server then uses the
username the Peer SDK would have built from the client's address
([Peer SDK usernames](#peer-sdk-usernames)) with profile ID 0, and accepts
an empty realname.

### Peer SDK usernames

The Peer SDK names its user `X<ip>X|<profileid>`. `<ip>` is the IPv4
address as `inet_addr` stores it on the little-endian EE (first octet in the
low byte), XORed with `0xc3801dc7`, printed as eight hex digits and mapped
through `aFl4uOD9sfWq1vGp` (digit `0` is `a`, `f` is `p`). **Client:** the
SvR 2005 overlay at `0x533670` (`%08x`, the key, and the table), and
`X%sX|%d` at `0x5339b0`. Its fallback string `14saFv19` is what this
encoding gives for address 0 (computed from the encoder, not traced to where
the fallback is used).
`peerchat.PeerUsername` builds it.

Commands marked "registered" below answer `421 <CMD> :Unknown Command`
before that, as do operator commands for users without the privilege.
Missing arguments answer `461 <CMD> :Not enough parameters`. Disconnects send
`ERROR: Closing Link: s (<reason>)` and a `QUIT :<reason>` to everyone
sharing a channel.

## Commands

Client to server unless noted; "min" is the minimum argument count.

| Command | Min | Behavior and replies |
| --- | --- | --- |
| `CRYPT des 1 <game>` | 3 | See above |
| `NICK <nick>` | 1 | `432 <nick> :Erroneous nickname`; `433 <nick> :Nickname is already in use`. `NICK *` takes the login's nick ([login nicks](#login-nicks)), else `709 :No uniquenick registered`. A logged-in user taking its own uniquenick (or its login nick) from someone else disconnects that user (`Duplicate Login`). After registration a change is announced as `:old!user@* NICK :new` to the user and everyone sharing a channel |
| `USER <user> <host> <server> :<realname>` | 3 | Only the first word of the realname is kept; either failing the nick rule answers `468 <value> :Erroneous User` / `:Erroneous Realname`. An empty realname is accepted; a missing username is generated ([above](#registration)) |
| `PING [:x]` | 0 | `:s PONG s :x` |
| `PONG` | 0 | Nothing |
| `CDKEY <key>` | 1 | `706 1 Success` (keys are not checked, as upstream) |
| `LOGIN <ns> <uniquenick> <password>` | 3 | Uniquenick login (any partner). `LOGIN <ns> * <password> :<nick>@<email>` logs in by account email and profile nick. The password is the plain password or its MD5 hex (chat clients send the hash). `707 <userid> <profileid>` then the operator check; failure `708 :Invalid login information (0)` |
| `LOGINPREAUTH <token> <challenge>` | 2 | GP pre-authentication; replies as `LOGIN` |
| `OPER <uniquenick> <unused> <password>` | 3 | Namespace 1, partner 0. Success: `NOTICE :Authenticated` from SERVER, then the operator check; failure is silent |
| `REGISTERNICK <ns> <uniquenick> [cdkey]` | 2 | Gives the logged-in profile a uniquenick. After a `NICK *` answered `709` it then takes the [login nick](#login-nicks), completing registration once `USER` has arrived ([Registration](#registration)). Failure, a namespace below 1, or, when it would take the login nick, one that fails the nick rules: `711 :0 \` |
| `USRIP` / `USERHOST [<nick>]` | 0 | Without a nick: `:s 302  :<nick>=+<user>@<ip>` with an empty name field (the SDK asks before `NICK` to learn its address). With a nick: `302 :<nick>=+<user>@<addr>` or `401` |
| `QUIT [:reason]` | 1 | Disconnect with the reason |
| `PRIVMSG`/`NOTICE`/`UTM`/`ATM <targets> :<text>` | 2 | Comma-separated targets. Channels: `401` if missing, `404 :Cannot send to channel` when moderated (`+m`) without voice, `+n` and outside, or gagged; members except the sender receive it. Users: delivered as `:from PRIVMSG <them> :text`, address shown to global owners only. User-gagged (`+g`) senders' PRIVMSG/NOTICE are dropped; a PRIVMSG starting with `\x01` other than `ACTION` is dropped without the CTCP privilege. Registered |
| `JOIN <chans> [<key>] [<flags>]` | 1 | Comma-separated; `476 :Bad channel name`. Refusals: `405` more than 32 channels, `473 (+i)`, `471 (+l)` (half-ops pass unless `+e`), `475 (+k)`, `474 (+b)`. On success `:<you> JOIN #chan` to all members including you, then to you the topic (`331`/`332`+`333`), names (`353 = #chan :@op +voice nick ` with a trailing space, `366`), automatic modes from SERVER (`+o`/`+v`), and the channel's entry message as a NOTICE from SERVER. Invisible operators may pass usermode letters as `<flags>`. Registered |
| `PART <chan> [:reason]` | 1 | `401`, `403 :You're not on that channel`; `:<you> PART #chan :<reason>` (default `Parted`) |
| `KICK <chan> <nick> [:reason]` | 2 | Half-op or above and not on a higher rank (`482 ... (Does not meet minimum rank)` / `(Target user ranked higher)`), `401` unknown nick; `:<op> KICK #chan <nick> :reason` |
| `TOPIC <chan> [:topic]` | 1 | Query: `331 :No topic set` or `332 :topic` and `333 <setter nick> <unix time>`. Set: half-op or above (regardless of `+t`, as upstream), announced as `TOPIC #chan :topic`; an empty topic clears silently |
| `NAMES <chan>` | 1 | `353`/`366` for members (only `366` otherwise); `+u` (auditorium) hides everyone else, `+q` everyone but voiced and ranked users |
| `MODE <chan>` | 1 | `324 #chan +<modes>[k][l][ key][ limit]` and `329 #chan <created>` |
| `MODE <chan> <modes> [args]` | 2 | Half-op or above. Channel modes `n t m p s i z r e u q`, `k <key>`, `l <limit>`, `v h o O <nick>` (needs the rank given), `b <mask>` (temporary ban by the host after the last `@`, announced from SERVER as `+b *@host` and kicking matching members with `Banned`), `b` alone lists bans (`367 #chan *@host <setter> <time>`, `368 :End of Channel Ban List`). The change is announced exactly as upstream builds it, e.g. `+v nick ` with a trailing space and `k`/`l` letters after the nicks |
| `MODE <nick> [+q-i]` | 1 | Query `221 +<modes>`; setting changes the sender's own modes (`q` quiet, `i` invisible); removing `+q` resends the names of every channel |
| `LIST [<mask>] [k]` | 0 | `321 Channel :Users Name`, `322 #chan <users> :<topic>` (or `\topic\..\limit\..\key\1` with `k`), `323 :End of /LIST`. The mask matches channel names or the channel's `groupname` key; stay-open chanprops whose channel does not exist are listed too. `+p`/`+s` channels are hidden from non-members, empty channels unless `+z` |
| `LISTLIMIT <n> <mask>` | 2 | `LIST` capped at n live channels |
| `WHO <chan|nick>` | 1 | `352 #chan <user> <addr> s <nick> H[@|+] :0 <realname>` per member then `315 :End of /WHO list.`; for a nick `352 <nick> ...` and `315 <nick>` |
| `WHOIS <nick>` | 1 | `311 <nick> <user> <addr> * :<realname>`, `319 <nick> :<channels>`, `313 :Is an IRC Operator (<flags>)` to operators with the list privilege, `318 :End of WHOIS list` |
| `INVITE <nick> <chan>` | 2 | Not in upstream (see differences): a half-op admits one user to a `+i` channel; `341 <nick> #chan` and `:<op> INVITE <nick> :#chan` |
| `SETKEY :\k\v...` | 1 | Sets the sender's user keys |
| `GETKEY <nick> <id> <x> :\k1\k2` | 4 | `700 <nick> <nick> <id> :\v1\v2` (the nick appears twice, as upstream sends it) or `401`. User keys always include `username nick realname gameid hostname profileid userid backendid` |
| `SETCKEY <chan> <nick> :\k\v...` | 3 | Another user's keys need op; keys starting `b_` are broadcast to the channel as `:s 702 #chan #chan <nick> BCAST :\b_k\v` (sorted by key) |
| `GETCKEY <chan> <nick|*> <id> <x> :\k1\k2` | 5 | `702 #chan <nick> <id> :\v1\v2[\wk\wv...]` per user (wildcard keys answer name/value pairs), `703 #chan <id> :End of GETCKEY` after the last. A channel-user's keys start with the standard user keys at join |
| `SETCHANKEY <chan> :\k\v...` | 2 | Op and member; `topic`, `limit` and `key` are refused silently; `b_` keys broadcast as `:s 704 #chan #chan BCAST :\b_k\v` |
| `GETCHANKEY <chan> <id> <x> :\k1\k2` | 4 | `704 #chan <id> :\v1\v2`; `topic`, `limit` and `key` (1 when a key is set) are computed; a wildcard key returns every channel key by name plus matching computed keys |
| `SETGROUP <chan> <group>` | 2 | `SETCHANKEY \groupname\<group>` |
| `LUSERS` | 0 | List-operators privilege: `251 :There are <n> users` |
| `KILL <nick> :reason` | 2 | Kill privilege: disconnects with `KILLED by <op>: reason` |
| `SETUSERMODE <chanmask> :\k\v...` | 2 | Global owner. Keys `modeflags` or `mode` (letters `q i g I v h o O b p`), `hostmask`, `machineid`, `profileid`, `gameid`, `comment`, `isGlobal` (default 1; 0 is temporary and needs an exact channel), `expiressec`. Replies PRIVMSG from SERVER `SETUSERMODE \usermodeid\..\chanmask\..\modeflags\..[...]\isGlobal\..` (or `Failed to set usermode`, and `No modeflags specified` as a warning) and applies the record to matching members (MODE `+o`/`+v`, ban kicks) |
| `LISTUSERMODES <channel>` | 1 | Global owner. Records whose mask matches the given name (temporary ones too when it has no `*`), one `LISTUSERMODE \...` PRIVMSG each, then `LISTUSERMODE \final\1` |
| `DELUSERMODE <id>` | 1 | Global owner. `Usermode deleted` (and the flags it gave are taken back) or `Failed to delete usermode` |
| `SETCHANPROPS <chanmask> \k\v...` | 1 | Global owner. Keys `password entrymsg comment topic groupname limit mode kickexisting expiresinsec`. Replies `SETCHANPROPS \id\N\final\1` after applying the effective chanprops to every live matching channel (or resetting it with `kickexisting`) |
| `LISTCHANPROPS <chanmask>` | 1 | Global owner. The record with that exact mask: `LISTCHANPROPS \id\..\chanmask\..\password\..\entrymsg\..\comment\..\groupname\..\limit\..\modeflags\<n>\onlyOwner\..\topic\..\setByNick\..\setByHost\..\setByPid\..\setAt\..[\expiresAt\..]`, then `\final\1` |
| `DELCHANPROPS <chanmask>` | 1 | Global owner. Silent unless storage fails |

Server to client: `PING  :<8 characters>` every 120 s (two spaces, as
upstream), `PRIVMSG <nick> :Excess Flood: <weight>` from SERVER while the
flood weight is at or above 5500.

## Flags

Channel modes (`EChannelBasicModes`): `n`=1 no outside messages, `t`=2,
`m`=4 moderated, `p`=8 private, `s`=16 secret, `i`=32 invite only, `z`=64
stay open, `r`=128 staging room (the creator gets op by host and profile), `e`=256 ops
obey the limit, `u`=512 auditorium, `q`=1024 auditorium showing voiced.

Channel-user and usermode flags (`EUserChannelFlag`): in channel 1, `v`=2,
`h`=4, `o`=8, `O`=16 owner, `i`=32 invisible, `g`=64 gagged, `I`=128
invited, `q`=256, `b`=512 banned, `p`=1024 game permitted.

Operator privileges (`EOperPrivileges`, the `oper_flags` of
`peerchat_opers`): 1 invisible, 2 ban exempt, 4 get ops, 8 global owner
(owner on every join, sees every address, the admin commands), 16 get voice,
32 override (ignores channel restrictions and ranks), 64 wallops, 128 kill,
256 flood exempt, 512 list operators, 1024 CTCP, 2048 hidden, 4096 see
hidden, 8192 manipulate, 16384 server manage, 32768 web panel. Only those
upstream uses have an effect.

## State

- Users: backend ID (a counter, reported in `377`), nick, user, realname,
  IP, game, profile, user and channel modes, operator flags, user keys.
- Channels: ID, name, modes, key, limit, topic (time and setter), entry
  message, channel keys, members with flags and channel-user keys. A channel
  is deleted when its last member leaves, unless it is `+z`; an empty `+z`
  channel expires after `ChannelExpiry` (upstream's Redis TTL).
- Usermodes: persistent ones (`peerchat_usermodes`, positive IDs, cached and
  reloaded every `RefreshInterval`) and temporary ones in memory (negative
  IDs: `MODE +b`, staging rooms, `isGlobal\0`), which last
  `TemporaryUsermodeLifetime` (upstream's 300 s Redis TTL) or until their
  channel is deleted. A user's flags on joining are the OR of every live
  usermode whose channel mask matches the channel and whose profile ID,
  host mask (against the IP), machine ID (against the realname) and game ID
  match the user. Game ID `-2` matches clients without `CRYPT`, `-3` anyone,
  `-4` clients with `CRYPT`, other values that game.
- Chanprops (`peerchat_chanprops`, cached): the longest mask matching a new
  channel gives it topic (set by `SERVER`), key, limit, modes, entry message
  and `groupname`.
- Group rooms `#GPG!<id>` of the creator's game take the catalog group's
  name as their `groupname` key when no chanprops set one.

Limits (upstream `Peer.h`): flood weight per command (`NICK` 150, `JOIN` and
`MODE` and `TOPIC` and `WHOIS` and `SETGROUP` 100, `LIST` 300, `KICK` 200,
`OPER`/`LOGIN` 250, key commands 10, others 50), decaying by 25 per 250 ms;
10000 disconnects (`Excess flood`) unless flood exempt. An unterminated line
over 1024 bytes when no more input is buffered also disconnects. Registration
timeout 60 s, ping timeout 300 s.

### Staging rooms

A new staging room (`#GSP!<gamename>!<name>`, at least two `!`) is `+r`
unless chanprops set its modes. Under `+r` the creator's join adds the
temporary "Staging room - Creator record" usermode, which makes users from
the creator's IP op (`MODE #room +o <creator>` from `SERVER`, `@` in
`NAMES`); a logged-in creator's record also names its profile, so only that
profile qualifies. Chanprops for a matching mask replace the modes, so a
record for `#GSP!*` must include `r` to keep this.

The Peer SDK treats the staging room's op as the host. **Client:** the SvR
2005 overlay accepts a launch (`GML` as a UTM, or `@@@GML ...` as a
`PRIVMSG`, at `0x52fb10`) only from a player whose Peer flag `0x20` is set
(`0x52f690` calling `0x536b30`), and sets that flag from chat op status
(`0x536360`). **Observed** on 2026-12-14, before rooms were `+r`: hosts
sent the launch (their `b_flags` became `srhg`), then left chat for the
match, while joiners stayed in the room and went back to the room list. The
hosts gave up after 25 to 85 s and signed in again. **Upstream:** a channel
starts with no modes (`tasks/Channel.cpp`, `CreateChannel`) and only a
chanprops record makes it `+r` (`tasks/Perform_UserJoinChannel.cpp`).

A joiner behind the creator's IP no longer becomes a second op; SvR 2006's
join failure behind one IP came from [member order](#member-order), not
from the op.

### Member order

`NAMES`, `GETCKEY` replies and the other per-member lists go in join order,
so a staging room's creator comes first. **Client** (SvR 2006
`OnlineMenu.bin`): the staging screen (`0x5cbb70`) takes the first player
of the room's list (`0x5c2c80`, built in reply order by the player-info
callback `0x5a7d40`) as the host and fetches its record into slot 0; if
that player is the joiner itself, slot 0 stays empty and the screen shows
"Join Failed : game room no longer available" (text `0x1333`). **Observed**
on 2026-12-14 in the PCSX2 debugger: the joiner's slot table was empty at
that check, and with upstream's order the joiner (a later, string-smaller
user ID) was listed before the host. With the host first, the joiner then
fetches the host's record from [persistent storage](gstats.md#persist-types-and-slots),
which failed next. **Upstream:** members are a Redis
sorted set with equal scores, so user IDs compare as strings and user 10
precedes user 9.

### Group rooms

A group room (`#GPG!<groupid>`) is a game's lobby. Its user count, kept
outside the runtime lock, fills the group's `numwaiting` in
[server lists](sb.md#groups). **Client:** Peer SDK games request
`\hostname\numwaiting\maxwaiting\numservers\numplayers` for groups
(SvR 2006 `OnlineMenu.bin`, string at `0x63ef1a`). **Observed** on
2026-12-14: SvR 2006's lobby list showed "Lobby 1 0/20" while a player sat
in `#GPG!1390`; that the screen shows `numwaiting/maxwaiting` is a
**candidate**.

### Login nicks

After `LOGIN`, `NICK *` takes `<uniquenick>-gs` for a profile in namespace
0 or 1 (GameSpy's own), `<uniquenick>-thq` in THQ's namespace 7, and the
bare `<uniquenick>` in other partner namespaces. `REGISTERNICK` moves the
session to its new namespace, and a resolved nick that fails the nick
rules gets `432`. **Upstream:** always `-gs`, without checking the result
(`server/commands/handle_nick.cpp`).

**Client** (WWE SmackDown! vs. Raw 2006 `OnlineMenu.bin`, decompressed from
`BIN/BIN.PAC`, loaded at `0x5a3a80`): the game's namespace (`0x39b020` in
`SLUS_212.86`, initialised to 7) goes to the Peer SDK's login
(`0x5a98e0`), and while it is non-zero every player name gets `-thq`
appended before the game asks the SDK about that player (`0x5bbb40`), for
example whether they are ready (`0x5aa5e0` calling `peerGetReady`);
incoming nicks have `-thq` stripped for display (`0x5bbc30`). **Observed**
on 2026-12-14: with bare nicks, each console saw only its own ready
although both `b_flags` broadcasts were delivered. **Observed** in
production logs on 2026-12-14: Black Hawk Down (`blkhwkdnps2`) and Team
Sabre (`blkhwkdntsps2`) sign in with namespace 1 and play with `-gs` nicks.

## Collaborators

- **Accounts** (`Deps.Accounts`): `LoginUniquenick`, `LoginEmail`,
  `LoginPreAuth`, `RegisterUniquenick`, called through `Session.Storage`
  and the per-IP authentication limit.
- **Storage** (`Deps.Store`, default the runtime's store): the `peerchat`
  domain.
- **Stats**: `Report` counts registered users with a `CRYPT` game as online
  (`pid:<profileid>` once logged in, else `peerchat:<conn>`). Chat rooms are
  not listed: a player in a group or staging room is only online, and a game
  someone hosts appears through its QR server ([registry](registry.md#stats)).
  Channel names, topics and keys never appear.

### Key overlay

`Deps.KeyOverlay` (`ChannelKeys(gameID, profileID) map[string]string`) lets
a game supply current values for a member's channel keys. **renwspy
addition**; upstream has no equivalent.
- **`SETCKEY`:** pairs the overlay supplies are stored and broadcast
  (`702 … BCAST`) with the overlay's value, not the client's.
- **`GETCKEY`:** they are answered with the overlay's value, for plain and
  wildcard keys.
- **Other keys** pass through unchanged.
- **The member's profile** is its logged-in profile. A client that never
  sends `LOGIN` uses the ID GameSpy's Peer SDK puts at the end of the
  username (`X<encoded ip>X|<profileid>`). That ID is not proved, so an
  overlay should serve only public values.
- **Locking:** the overlay runs with the runtime lock held and must answer
  from memory.

Mortal Kombat: Armageddon uses it for lobby stats
([lobby keys](../games/mkarmps2/README.md#lobby-keys)).

## Logging

At info: `peerchat crypt` (gamename), `peerchat registered`, `peerchat
login`, `peerchat operator`, `peerchat nick changed`, `peerchat kick`,
`peerchat kill`, ban, usermode and chanprops changes, `peerchat disconnect`
(server reasons only; QUIT and KILL text is logged as `quit`/`killed`).
Commands are logged at debug by name only, and so are known commands refused
with `421` or `461` (`peerchat command rejected`); message text, passwords,
keys and cipher challenges are never logged.

## Upstream

Ported from `openspy-core/code/peerchat` (all of `server/`, `server/commands/`,
`tasks/`, `match.cpp`) and from `openspy-web-backend`: `IRCMatch.cs`,
`Repository/UsermodeRepository.cs`, `ChanpropsRepository.cs`,
`GlobalOpersRepository.cs`, `Controllers/Peerchat/*`,
`Database/PeerchatCacheDatabase.cs`, `sql/Peerchat.sql`. Shared pieces read:
`SharedTasks/.../Auth` (login requests), `core/OS/KVReader.cpp`,
`OpenSpy.cpp` (`KeyStringToVector`, `gen_random`, `strip_whitespace`).

Intentional differences (each fixes an upstream bug or replaces the
Redis/AMQP plumbing; wire formats are otherwise kept):

- One process: Redis keys and AMQP events became in-memory state and direct
  calls; channels and users are deleted at once instead of expiring.
- Usermode matching: upstream's `UsermodeMatchesUser` rejected exact host
  and machine ID matches and never loaded host masks from its cache
  (`hostname` vs `hostmask`), so bans by host never applied on join; here an
  empty mask matches anyone and a mask matches with `match()`.
- Effective usermodes are computed from every live record at join time;
  upstream only consulted records associated with the channel when it was
  created.
- Applying a new usermode adds its flags to matching members and deleting
  one removes only its flags; upstream replaced the member's flags with the
  effective usermode (dropping manual ops) and announced `-b` after a global
  ban.
- `MODE -b` removes only the channel's temporary bans for that host;
  upstream deleted every temporary usermode of the channel (staging room
  ops included) and matching persistent records.
- `MODE +b` needs the same rank as other mode changes; upstream created the
  ban without any permission check.
- `+v/+h/+o/+O` need the rank being given (`GetMinimumModeFlagsFromUpdateSet`
  of the change); upstream used the target's current flags, so only owners
  could voice unranked users.
- `+i` admits users with the invited flag (usermode `I` or `INVITE`);
  upstream inverted the test, refusing exactly those, and had no `INVITE`.
- `KICK` removes the target; upstream deleted the kicker's channel record
  and channel list entry instead. The reason is kept when it is one word
  (upstream required five fields).
- `NICK`: a user may change the case of its own nick; upstream answered 433.
  Taking a nick by force needs the nick to be the user's uniquenick (or
  `-gs`); upstream let any logged-in user disconnect anyone.
- `401` for an unknown user in `PRIVMSG`/`MODE <nick>` names the target;
  upstream sent an empty target field.
- `SETCKEY` keeps values with spaces (upstream appended fields from the
  seventh, dropping the fifth and sixth); a wildcard `GETCKEY` key returns
  matching keys (upstream scanned a misspelled Redis key and returned none).
- The ban list (`MODE #chan b`) lists the bans that apply to the channel;
  upstream scanned every usermode and printed none (host masks were not
  loaded).
- Users cannot change their own `+g` gag.
- Usermode `expiressec` and chanprops `expiresinsec` take effect; upstream
  sent them in fields its web backend ignored. `SETUSERMODE` replies without
  the `\final\1` line upstream sent depending on uninitialized memory.
- Chanprops resyncs no longer announce an empty `MODE` when the key did not
  change, and `kickexisting` kicks every member from SERVER with
  `Channel Reset` and deletes the channel (upstream's messages referenced a
  channel it had already deleted).
- A `TOPIC` set by chanprops comes from `s` (upstream: undecodable sender,
  normally shown as the server name).
- `REGISTERNICK` with one argument answers 461 (upstream crashed) and a
  success sets the uniquenick used by `NICK *`. After a `NICK *`
  answered `709` a success also takes the login nick and completes
  registration once `USER` has arrived (upstream sent nothing, so GameSpy
  Arcade's first chat login never finished).
- `REGISTERNICK` in a namespace below 1 answers 711: namespace 0 has no
  uniquenicks, and storing one there would clear the profile's own (read from
  renwspy code, `internal/service/accounts/rules.go`). Upstream passed any
  namespace on unchecked (`server/commands/handle_registernick.cpp`).
- `REGISTERNICK` answers 711 and stores nothing when it would take a login
  nick that fails the nick rules; upstream took no nick there and had no such
  check (`server/commands/handle_registernick.cpp`).
- `LISTLIMIT <n> <mask>` uses the mask (upstream ignored it unless a fourth
  field followed) and caps live channels at exactly n.
- Global operators are one row per profile (upstream ORed several rows).
- Nick lookups for user commands use the live nick; user keys always hold
  current standard details.
- `USER` without a username or realname registers, for GameSpy's plain
  `chatConnect`. Upstream answered `461` (`server/Peer.cpp`) or `468`
  (`server/commands/handle_user.cpp`).
- Staging rooms are `+r` by default, so their creator is op
  ([staging rooms](#staging-rooms)). Upstream needed a chanprops record.
- Members are listed in join order ([member order](#member-order));
  upstream compared user IDs as strings.
- The staging creator record names a logged-in creator's profile; upstream
  matched the host alone (`tasks/Perform_UserJoinChannel.cpp`), so a joiner
  behind the creator's IP became op too.
- Group rooms' user counts fill server lists' `numwaiting`
  ([group rooms](#group-rooms)); upstream never filled it.
- `NICK *` adds `-gs` only for GameSpy's namespaces and `-thq` for THQ's
  ([login nicks](#login-nicks)); upstream added `-gs` for every namespace.

## Retail tests

Candidates read from upstream code, not yet confirmed with a retail game:

- `GETKEY` replies with the target nick twice (`700 me nick nick id :...`).
- Clients accept lowercase channel names in every reply, including staging
  rooms named after encoded addresses.
- `MODE` lines with trailing spaces (`+v nick `) are parsed by the Peer SDK
  and GameSpy Arcade.
- `NAMES` with a trailing space after the last nick.
- The standard `401 <me> <target>` form for unknown users.
- `USRIP` before `NICK` answering `:s 302  :=+@<ip>`.
- Group room `groupname` from the catalog matches what clients expect.

Candidates read from client code (WWE SmackDown! vs. Raw, `SLUS_210.60`):

- **Observed** on 2026-12-14: once welcomed, the plain `chatConnect`
  continues. A host opens it right after launching a match, sends nothing
  on it, and quits it when the match ends. Matches with an op host are not
  yet observed.
- **Observed** on 2026-12-14: once the host is op, the joiner follows the
  launch into the match ([staging rooms](#staging-rooms)).
- **Candidate:** SvR 2006 joins work once the host is listed first
  ([member order](#member-order)), including two consoles behind one IP.
- **Candidate:** the SvR 2006 lobby list shows each group room's
  `numwaiting` ([group rooms](#group-rooms)).
- **Candidate:** consoles accept the generated `X<ip>X|0` username of such a
  user, for example when it hosts a staging room.

Candidates from retail runs and reports:

- **Candidate:** GameSpy Arcade recovers from the `711` renwspy adds to
  `REGISTERNICK`, for a namespace below 1 or a login nick that fails the nick
  rules ([registration](#registration)), for example by asking for another
  name.
- **Observed** on 2026-12-14 under PCSX2: SvR 2006 (`smackdn2ps2`,
  namespace 7) joiners stay in a staging room once they compute the host's
  room name ([server browsing private addresses](sb.md#private-addresses)),
  see the host first ([member order](#member-order)) and load its record
  ([gstats](gstats.md#persist-types-and-slots)). **Candidate:** readies
  sync and matches start with `-thq` nicks ([login nicks](#login-nicks)).
- Other partner-namespace games accept the bare uniquenick from `NICK *`
  (their suffixes, if any, are unknown).
  Production profiles on 2026-12-14 also use namespaces 13, 17, 19 and 34;
  19 is AND1: Streetball Online (`and1sballps2`, by its saved data), and the
  games behind 13, 17 and 34 are not yet known (a sign-in logs its game).
