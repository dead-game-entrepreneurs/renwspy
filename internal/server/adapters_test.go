package server

import (
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/catalog"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/service/registry"
)

type joinRecorder []string

func (j *joinRecorder) PlayerJoined(ip netip.Addr, game string) {
	*j = append(*j, ip.String()+" "+game)
}

func newPlayerJoins(got *joinRecorder, now *time.Time) *playerJoins {
	return &playerJoins{nn: got, now: func() time.Time { return *now }, players: map[string]playerCount{}}
}

func listed(version int) *registry.Server {
	return &registry.Server{Key: "gmtest:1:", Game: &catalog.Game{Name: "gmtest"}, Version: version,
		Addr: netip.MustParseAddrPort("203.0.113.2:6500"), Keys: map[string]string{}}
}

func rows(n int) []map[string]string { return make([]map[string]string, n) }

func TestPlayerJoinsOnlyOnRise(t *testing.T) {
	var got joinRecorder
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p, srv := newPlayerJoins(&got, &now), listed(2)
	update := func(kind registry.Kind) { p.event(registry.Event{Kind: kind, Server: srv}) }

	srv.Players = rows(1)
	update(registry.NewServer)
	assert.Empty(t, got, "a new server's first count is no join")
	srv.Players = rows(2)
	update(registry.UpdateServer)
	assert.Equal(t, joinRecorder{"203.0.113.2 gmtest"}, got)
	update(registry.UpdateServer)
	srv.Players = rows(1)
	update(registry.UpdateServer)
	assert.Len(t, got, 1, "no rise, no join")

	srv.Keys["numplayers"] = "1"
	srv.Players = rows(2)
	update(registry.UpdateServer)
	assert.Len(t, got, 2, "QR v2 rows are current and win over numplayers")
	srv.Players, srv.Keys["numplayers"] = nil, "3"
	update(registry.UpdateServer)
	assert.Len(t, got, 3, "numplayers counts without rows")

	update(registry.DeleteServer)
	srv.Keys["numplayers"] = "4"
	update(registry.NewServer)
	assert.Len(t, got, 3, "a re-registered server starts over")
}

// QR v1 merges rows and never drops one: numplayers is its current count.
func TestPlayerJoinsQR1UsesNumplayers(t *testing.T) {
	var got joinRecorder
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p, srv := newPlayerJoins(&got, &now), listed(1)
	srv.Players, srv.Keys["numplayers"] = rows(2), "2"
	p.event(registry.Event{Kind: registry.NewServer, Server: srv})
	srv.Keys["numplayers"] = "1"
	p.event(registry.Event{Kind: registry.UpdateServer, Server: srv})
	srv.Keys["numplayers"] = "2"
	p.event(registry.Event{Kind: registry.UpdateServer, Server: srv})
	assert.Equal(t, joinRecorder{"203.0.113.2 gmtest"}, got)
}

// A server QR drops without an event is forgotten once it stops heartbeating.
func TestPlayerJoinsForgetsSilentServers(t *testing.T) {
	var got joinRecorder
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p, srv := newPlayerJoins(&got, &now), listed(2)
	srv.Players = rows(1)
	p.event(registry.Event{Kind: registry.NewServer, Server: srv})
	now = now.Add(playerJoinsTTL)
	other := listed(2)
	other.Key = "gmtest:2:"
	p.event(registry.Event{Kind: registry.NewServer, Server: other})
	assert.NotContains(t, p.players, srv.Key)
	assert.Contains(t, p.players, other.Key)
}
