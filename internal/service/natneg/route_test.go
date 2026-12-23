package natneg

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestAdaptiveMemory(t *testing.T) {
	m := newAdaptiveMemory()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	key := newPairKey(netip.MustParseAddr("203.0.113.2"), netip.MustParseAddr("198.51.100.1"))
	assert.Equal(t, key, newPairKey(netip.MustParseAddr("198.51.100.1"), netip.MustParseAddr("203.0.113.2")))
	assert.Empty(t, m.signal(key))

	m.attempt(now, key, 10)
	assert.Equal(t, signalRetry, m.signal(key))
	m.report(now, 10, 0)
	m.report(now, 10, 1)
	assert.Equal(t, signalRetry, m.signal(key), "only nr_pingtimeout counts as a failure")
	m.report(now, 99, reportPingTimeout)
	assert.Equal(t, signalRetry, m.signal(key), "unknown cookie")
	m.report(now, 10, reportPingTimeout)
	assert.Equal(t, signalReport, m.signal(key))

	m.expire(now.Add(9*time.Minute), 10*time.Minute)
	assert.Equal(t, signalReport, m.signal(key))
	m.expire(now.Add(10*time.Minute), 10*time.Minute)
	assert.Empty(t, m.signal(key))
	assert.Empty(t, m.cookies)
}

// TestRelayedTraffic: a lease's traffic keeps its pair relayed for the memory
// window after the last datagram, not after the handoff.
func TestRelayedTraffic(t *testing.T) {
	m := newAdaptiveMemory()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	keep := 10 * time.Minute
	key := newPairKey(netip.MustParseAddr("203.0.113.2"), netip.MustParseAddr("198.51.100.1"))
	m.attempt(now, key, 10)
	m.leases["natneg:10"] = key
	var last time.Time
	open := true
	active := func(id string) (time.Time, bool) { return last, open && id == "natneg:10" }

	m.relayedTraffic(now, keep, active)
	assert.Equal(t, signalRetry, m.signal(key), "no traffic yet")
	last = now.Add(11 * time.Minute) // a long game
	m.relayedTraffic(last, keep, active)
	m.expire(last, keep)
	assert.Equal(t, signalRelayed, m.signal(key), "the handoff aged out, the traffic did not")

	open = false
	m.relayedTraffic(last.Add(time.Minute), keep, active)
	assert.Empty(t, m.leases, "an ended lease is forgotten")
	m.expire(last.Add(9*time.Minute), keep)
	assert.Equal(t, signalRelayed, m.signal(key))
	m.expire(last.Add(10*time.Minute), keep)
	assert.Empty(t, m.signal(key))

	// An open lease idle past the window does not bring the pair back.
	m.leases["natneg:10"], open = key, true
	m.relayedTraffic(last.Add(10*time.Minute), keep, active)
	assert.Empty(t, m.signal(key))
	m.attempt(now, key, 11)
	m.report(now, 11, reportPingTimeout)
	m.relayed[key] = now
	assert.Equal(t, signalReport, m.signal(key), "a reported failure still names itself")
}

func TestSymmetricMappingNeedsTwoServerSockets(t *testing.T) {
	d1, d2 := &driver{}, &driver{}
	c := &client{inits: []addrInfo{
		{typ: serverNN1, addr: netip.MustParseAddrPort("198.51.100.1:5000"), drv: d1},
		{typ: serverNN2, addr: netip.MustParseAddrPort("198.51.100.1:5001"), drv: d1},
	}}
	assert.False(t, symmetricMapping(c), "one server socket: ports say nothing")
	c.inits[1].drv = d2
	assert.True(t, symmetricMapping(c))
	c.inits[1].addr = netip.MustParseAddrPort("198.51.100.1:5000")
	assert.False(t, symmetricMapping(c))
}

func TestPlayedWindow(t *testing.T) {
	m := newAdaptiveMemory()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	host, peer := netip.MustParseAddr("203.0.113.2"), netip.MustParseAddr("198.51.100.1")
	key := newPairKey(host, peer)
	m.introduced(now, key, "gmtest")
	m.attempt(now, key, 1)
	assert.Empty(t, m.played(now.Add(31*time.Second), host, "gmtest", 30*time.Second), "joined too late to be this pair")
	assert.Equal(t, signalRetry, m.signal(key))
	assert.Empty(t, m.played(now.Add(time.Second), host, "other", 30*time.Second))
	assert.Equal(t, []pairKey{key}, m.played(now.Add(time.Second), host, "gmtest", 30*time.Second))
	assert.Empty(t, m.signal(key))
}

// A game-socket INIT arriving after ERT probed the NN1 mapping: the old
// answers say nothing about the endpoint CONNECT names.
func TestFilteringNeedsTheProbedEndpoint(t *testing.T) {
	s := &Service{opts: Options{PortProbe: &net.UDPConn{}}}
	main, ipProbe := &driver{}, &driver{role: roleIPProbe}
	nn1 := netip.MustParseAddrPort("198.51.100.1:5000")
	c := &client{inits: []addrInfo{
		{typ: serverNN1, addr: nn1, drv: main},
		{typ: serverNN2, addr: nn1, drv: ipProbe},
	}, probedAt: nn1, ertDone: true, proofs: []ertProof{{serverIPPortProbe, nn1}}}
	assert.Equal(t, filterOpen, s.filtering(c))

	game := netip.MustParseAddrPort("198.51.100.1:6000")
	c.inits = append(c.inits, addrInfo{typ: serverGP, addr: game, drv: main})
	assert.Equal(t, filterUnknown, s.filtering(c), "probes went to the NN1 port")
	c.probedAt = game
	assert.Equal(t, filterPort, s.filtering(c), "probed the game port, none got through")
	c.proofs = append(c.proofs, ertProof{serverIPPortProbe, game})
	assert.Equal(t, filterOpen, s.filtering(c))
}

// A game-socket INIT with use_game_port 0: the probes reach the game socket,
// but CONNECT names NN1, so the game socket's openness keeps no retry direct.
func TestDirectWorksNeedsTheAdvertisedEndpoint(t *testing.T) {
	s := &Service{opts: Options{PortProbe: &net.UDPConn{}}}
	main := &driver{}
	game, nn1 := netip.MustParseAddrPort("198.51.100.1:6000"), netip.MustParseAddrPort("198.51.100.1:5000")
	c0 := &client{publicIP: game.Addr(), probedAt: game, ertDone: true,
		inits:  []addrInfo{{typ: serverGP, addr: game, drv: main}, {typ: serverNN1, addr: nn1, drv: main}},
		proofs: []ertProof{{serverIPPortProbe, game}}}
	c1 := &client{publicIP: netip.MustParseAddr("203.0.113.5")}
	assert.Equal(t, filterOpen, s.filtering(c0))
	assert.False(t, s.directWorks(c0, c1), "CONNECT names the unprobed NN1 port")
	c0.useGamePort = true
	assert.True(t, s.directWorks(c0, c1), "CONNECT names the probed game socket")
}
