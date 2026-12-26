# RT address lookup

Package `internal/service/rtnat`. Index: [services](README.md).

## Role

**Client** (Infected): the game runs its matches over the RT network library
(it names itself `rt_comm` and `dme`) instead of the GameSpy socket. When two
players connect through NAT negotiation, each asks a lookup server for the
public address and port of its RT socket, then sends the answer to the other.
**Observed:** without a reply both were still waiting over a minute later.

[Infected](../games/infectedpsp/README.md) (PSP) asks `nat.infected.com`. No
other game has been checked; others with the library may send the same request
to other host names (**candidate**).

- **Listener:** UDP 10070 (`rtnat.Port`), `RENWSPY_RTNAT_PORT`.
- **Runtime:** its own; no state and no storage.

## Wire format

**Client:** read from Infected, US disc (ULUS-10054), `BOOT.BIN` addresses.

| Datagram | Direction | Bytes |
| --- | --- | --- |
| Lookup (`0x21e04c`) | client to us | 4 bytes; the third is `e4`, the client never writes the others, so they hold any value |
| Answer (`0x21e31c`) | us to client | 6 bytes: the sender's IPv4 address, then its port, both big-endian |
| Keepalive (`0x21e290`) | client to us | 4 bytes; the fourth is `d4`, the others hold any value; no answer is read |

The client takes an answer only from the address and port it asked and only
at exactly 6 bytes. It asks up to five times, 800 ms apart, then reports a
failure. Keepalives follow a successful lookup every 5 seconds.

**Observed** (2026-12-26): lookups such as `c0 e6 e4 08`, five per player
without an answer, one with it, then keepalives every 5 seconds.

**Server** (`rtnat.go`, not read from a client): only the length and
the third and fourth bytes are checked, and the request carries no game name,
so any datagram of this form is answered. The answer is two bytes longer than
the request and goes only to its sender. Keepalives get no answer, and
anything else is dropped (logged at debug).

## Deployment

The answer is the datagram's source address, so the service must see
players' real addresses: behind a proxy or NAT that rewrites them it would
answer with the proxy's address.
Point the game's lookup host at the server ([DNS](../dns.md)) and open UDP
10070 ([ports](../ports.md)).

## Logging

Debug: `address lookup answered` (ip, port).

## Upstream

New in renwspy. **Upstream:** openspy-core builds no such service
(`code/CMakeLists.txt`) and publishes no such port (`docker-compose.yaml`).

## Retail tests

- That players behind two different routers connect; the observed match ran
  between two emulators on one computer.
- Whether other games use this lookup.
