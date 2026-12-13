package server

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/catalog"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/service/registry"
)

type joinRecorder []string

func (j *joinRecorder) PlayerJoined(ip netip.Addr, game string) {
	*j = append(*j, ip.String()+" "+game)
}

func TestPlayerJoinsOnlyOnRise(t *testing.T) {
	var got joinRecorder
	p := &playerJoins{nn: &got, players: map[string]int{}}
	srv := &registry.Server{Key: "gmtest:1:", Game: &catalog.Game{Name: "gmtest"},
		Addr: netip.MustParseAddrPort("203.0.113.2:6500"), Keys: map[string]string{}}
	rows := func(n int) []map[string]string { return make([]map[string]string, n) }

	srv.Players = rows(1)
	p.event(registry.Event{Kind: registry.NewServer, Server: srv})
	assert.Empty(t, got, "a new server's first count is no join")
	srv.Players = rows(2)
	p.event(registry.Event{Kind: registry.UpdateServer, Server: srv})
	assert.Equal(t, joinRecorder{"203.0.113.2 gmtest"}, got)
	p.event(registry.Event{Kind: registry.UpdateServer, Server: srv})
	srv.Players = rows(1)
	p.event(registry.Event{Kind: registry.UpdateServer, Server: srv})
	assert.Len(t, got, 1, "no rise, no join")

	srv.Players, srv.Keys["numplayers"] = nil, "2"
	p.event(registry.Event{Kind: registry.UpdateServer, Server: srv})
	assert.Len(t, got, 2, "numplayers counts too")

	p.event(registry.Event{Kind: registry.DeleteServer, Server: srv})
	srv.Keys["numplayers"] = "3"
	p.event(registry.Event{Kind: registry.NewServer, Server: srv})
	assert.Len(t, got, 2, "a re-registered server starts over")
}
