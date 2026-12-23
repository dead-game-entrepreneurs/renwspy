package thug

import (
	"maps"
	"net/netip"
	"sync"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/catalog"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/registry"
)

// BoardsTTL is how long a client's online session is remembered.
const BoardsTTL = 24 * time.Hour

// Boards decides which clients may be sent board entries. Both titles parse
// them into a heap made by an online level load (docs/games/thps5pc/README.md#board-crash).
type Boards struct {
	mu      sync.Mutex
	now     func() time.Time
	clients map[boardClient]boardState
	swept   time.Time
}

type boardClient struct {
	game int
	ip   netip.Addr
}

type boardState struct {
	loaded bool
	at     time.Time
}

// NewBoards returns a tracker that knows no clients.
func NewBoards(now func() time.Time) *Boards {
	return &Boards{now: now, clients: map[boardClient]boardState{}}
}

func title(gameID int) bool {
	for _, g := range Games {
		if g.GameID == gameID {
			return true
		}
	}
	return false
}

func (b *Boards) set(gameID int, ip netip.Addr, loaded bool) {
	if !title(gameID) {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if now.Sub(b.swept) >= time.Minute {
		b.swept = now
		maps.DeleteFunc(b.clients, func(_ boardClient, s boardState) bool { return now.Sub(s.at) >= BoardsTTL })
	}
	b.clients[boardClient{gameID, ip.Unmap()}] = boardState{loaded: loaded, at: now}
}

// Online records a client going online (its QR2 availability check): its
// heap is gone until its next level load.
func (b *Boards) Online(g *catalog.Game, ip netip.Addr) { b.set(g.ID, ip, false) }

// Event records a server heartbeat: hosting loaded a level online.
func (b *Boards) Event(ev registry.Event) {
	s := ev.Server
	if ev.Kind == registry.DeleteServer || s.Game == nil {
		return
	}
	b.set(s.Game.ID, s.From.Addr(), true)
}

// Entries is false for a THUG client not seen hosting since it went online.
// Players who only join stay without entries: the server cannot see that.
func (b *Boards) Entries(gameID int, ip netip.Addr) bool {
	if !title(gameID) {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.clients[boardClient{gameID, ip.Unmap()}]
	return ok && s.loaded && b.now().Sub(s.at) < BoardsTTL
}
