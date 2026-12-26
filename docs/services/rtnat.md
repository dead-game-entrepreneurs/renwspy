# RT address lookup

Package `internal/service/rtnat`. Index: [services](README.md).

## Role

Some games run their matches over the RT network library (it names itself
`rt_comm` and `dme`) instead of the GameSpy socket. Before two players
connect, each asks a lookup server for the public address and port of its RT
socket, then sends the answer to the other. A game that gets no reply never
connects. OpenSpy had no such server.

The only game known to need it is [Infected](../games/infectedpsp/README.md)
(PSP), which asks `nat.infected.com`. Other games with the library may use
the same request under other host names (**candidate**).

- **Listener:** UDP 10070 (`rtnat.Port`), `RENWSPY_RTNAT_PORT`.
- **Runtime:** its own; no state and no storage.

## Wire format

**Client:** read from Infected, US disc (ULUS-10054), `BOOT.BIN` addresses.

| Datagram | Direction | Bytes |
| --- | --- | --- |
| Lookup (`0x21e04c`) | client to us | 4 bytes; the third is `e4`, the others are not set |
| Answer (`0x21e31c`) | us to client | 6 bytes: the sender's IPv4 address, then its port, both big-endian |
| Keepalive (`0x21e290`) | client to us | 4 bytes; the fourth is `d4`, the others are not set; no answer is read |

The client takes an answer only from the address and port it asked and only
at exactly 6 bytes. It asks up to five times, 800 ms apart, then reports a
failure. Keepalives follow a successful lookup every 5 seconds.

**Observed** (2026-12-26): lookups such as `c0 e6 e4 08`, five per player
without an answer, one with it, then keepalives every 5 seconds.

**Server behavior:** the request carries no game name, so any datagram of this
form is answered. The answer is two bytes longer than the request and goes
only to its sender. Keepalives get no answer, and anything else is dropped
(logged at debug).

## Deployment

The answer is the datagram's source address, so the service must see
players' real addresses: a proxy or NAT that rewrites them breaks matches.
Point the game's lookup host at the server ([DNS](../dns.md)) and open UDP
10070 ([ports](../ports.md)).

## Logging

Debug: `address lookup answered` (ip, port).

## Retail tests

- That players behind two different routers connect; the observed match ran
  between two emulators on one computer.
- Whether other games use this lookup.
