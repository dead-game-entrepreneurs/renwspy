package server

import (
	"context"
	"errors"
	"maps"
	"net/netip"
	"strings"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/catalog"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/accounts"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/gp"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/gstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/natneg"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/peerchat"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/registry"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/utmaster"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/kvreader"
)

// The adapters below fit the shared accounts service and storage to each
// consuming service's own interface (docs/architecture.md#services).

// gstatsAccounts is gstats.Accounts over the accounts service.
type gstatsAccounts struct{ a *accounts.Service }

func gstatsProfile(u storage.User, p storage.Profile) gstats.Profile {
	return gstats.Profile{ID: int(p.ID), UserID: int(u.ID), Nick: p.Nick}
}

func gstatsErr(err error) error {
	switch {
	case errors.Is(err, accounts.ErrInvalidCredentials):
		return gstats.ErrBadCredentials
	case errors.Is(err, accounts.ErrNoSuchUser), errors.Is(err, storage.ErrNotFound):
		return gstats.ErrNoSuchProfile
	}
	return err
}

func (g gstatsAccounts) Profile(ctx context.Context, id int) (gstats.Profile, error) {
	u, p, err := g.a.ProfileWithUser(ctx, int64(id))
	if err != nil {
		return gstats.Profile{}, gstatsErr(err)
	}
	return gstatsProfile(u, p), nil
}

func (g gstatsAccounts) AuthProfile(ctx context.Context, id int, challenge, response string) (gstats.Profile, error) {
	u, p, err := g.a.PersistProfileAuthChallenge(ctx, int64(id), challenge, response)
	if err != nil {
		return gstats.Profile{}, gstatsErr(err)
	}
	return gstatsProfile(u, p), nil
}

func (g gstatsAccounts) AuthToken(ctx context.Context, token, challenge, response string) (gstats.Profile, error) {
	u, p, err := g.a.PersistPreAuthChallenge(ctx, token, challenge, response)
	if err != nil {
		return gstats.Profile{}, gstatsErr(err)
	}
	return gstatsProfile(u, p), nil
}

// UserProfile finds the user's profile named nick, creating it in namespace 0
// (upstream CdKeyRepository.LookupProfileFromCDKey).
func (g gstatsAccounts) UserProfile(ctx context.Context, userID int, nick string) (gstats.Profile, error) {
	u, err := g.a.User(ctx, int64(userID))
	if err != nil {
		return gstats.Profile{}, gstatsErr(err)
	}
	profiles, err := g.a.ProfilesOfUser(ctx, u.ID, -1)
	if err != nil {
		return gstats.Profile{}, err
	}
	for _, p := range profiles {
		if p.Nick == nick {
			return gstatsProfile(u, p), nil
		}
	}
	p, err := g.a.NewProfile(ctx, u.ID, nick, "", 0)
	if err != nil {
		return gstats.Profile{}, gstatsErr(err)
	}
	return gstatsProfile(u, p), nil
}

// peerchatAccounts is peerchat.Accounts over the accounts service.
type peerchatAccounts struct{ a *accounts.Service }

func peerchatProfile(u storage.User, p storage.Profile) peerchat.Profile {
	return peerchat.Profile{UserID: int(u.ID), ProfileID: int(p.ID), NamespaceID: p.NamespaceID, Nick: p.Nick,
		Uniquenick: p.Uniquenick}
}

func (c peerchatAccounts) LoginUniquenick(ctx context.Context, uniquenick string, ns, partner int, password string) (peerchat.Profile, error) {
	u, p, err := c.a.AuthUniquenick(ctx, uniquenick, ns, partner, password)
	if err != nil {
		return peerchat.Profile{}, err
	}
	return peerchatProfile(u, p), nil
}

func (c peerchatAccounts) LoginEmail(ctx context.Context, email, nick string, ns int, password string) (peerchat.Profile, error) {
	u, p, err := c.a.AuthNickEmail(ctx, accounts.NickEmail{Nick: nick, Email: email, NamespaceID: ns}, password)
	if err != nil {
		return peerchat.Profile{}, err
	}
	return peerchatProfile(u, p), nil
}

func (c peerchatAccounts) LoginPreAuth(ctx context.Context, token, challenge string) (peerchat.Profile, error) {
	u, p, _, err := c.a.TestPreAuth(ctx, token, challenge, "peerchat")
	if err != nil {
		return peerchat.Profile{}, err
	}
	return peerchatProfile(u, p), nil
}

func (c peerchatAccounts) RegisterUniquenick(ctx context.Context, profileID, ns int, uniquenick string) error {
	p, err := c.a.Profile(ctx, int64(profileID))
	if err != nil {
		return err
	}
	p.Uniquenick, p.NamespaceID = uniquenick, ns
	return c.a.UpdateProfile(ctx, p)
}

// eaAccounts is ealink.Accounts over the accounts service.
type eaAccounts struct{ *accounts.Service }

func (e eaAccounts) GenAuthTicket(ctx context.Context, profileID int64) (string, string, error) {
	return e.Service.GenAuthTicket(ctx, profileID, 0)
}

// gpCDKeys is gp.CDKeys over the cdkeys storage domain.
type gpCDKeys struct{ s storage.CDKeys }

func (g gpCDKeys) AssociateCDKey(ctx context.Context, gameID int, profileID int64, key string) error {
	err := g.s.AssociateCDKey(ctx, gameID, key, int(profileID))
	switch {
	case errors.Is(err, storage.ErrBadCDKey):
		return gp.ErrCDKeyInvalid
	case errors.Is(err, storage.ErrCDKeyAlreadySet):
		return gp.ErrCDKeyAlreadySet
	case errors.Is(err, storage.ErrConflict):
		return gp.ErrCDKeyTaken
	}
	return err
}

// utPublisher mirrors UT master servers into the QR registry so GameSpy
// server browsing lists them, as upstream's shared Redis did. Lock order is
// utmaster then master; the master runtime never calls into utmaster.
type utPublisher struct {
	master *service.Runtime
	reg    *registry.Registry
	cat    *catalog.Catalog
}

func (u utPublisher) key(l utmaster.Listing) string { return "utms:" + l.Key }

func (u utPublisher) ServerUpdated(l utmaster.Listing, created bool) {
	game, ok := u.cat.ByID(l.GameID)
	if !ok {
		return
	}
	u.master.Mu.Lock()
	defer u.master.Mu.Unlock()
	srv := u.reg.Get(u.key(l))
	kind := registry.UpdateServer
	if srv == nil || srv.Deleted {
		kind = registry.NewServer
		id := u.reg.ServerID(l.Addr)
		srv = u.reg.Ensure(u.key(l))
		srv.ID = id
	}
	srv.Game, srv.Addr, srv.From, srv.Deleted = game, l.Addr, l.Addr, false
	srv.Keys = maps.Clone(l.Keys)
	srv.Keys["gamename"] = strings.ToLower(game.Name)
	srv.AllowUnsolicitedUDP = true
	srv.LastHeartbeat = u.master.Now()
	u.reg.SetAddr(l.Addr, srv.Key)
	u.reg.Publish(kind, srv)
}

func (u utPublisher) ServerRemoved(l utmaster.Listing) {
	u.master.Mu.Lock()
	defer u.master.Mu.Unlock()
	if srv := u.reg.Get(u.key(l)); srv != nil && !srv.Deleted {
		srv.Deleted = true
		u.reg.Publish(registry.DeleteServer, srv)
	}
}

// mkProofs checks GenerateAuth report proofs (Mortal Kombat aut_0/auth_0,
// Sniper Elite auth_0) as gstats' \authp\ by profile ID (docs/games/mkarmps2/README.md#proofs).
type mkProofs struct{ a *accounts.Service }

func (m mkProofs) CheckProof(ctx context.Context, profileID int64, challenge, proof string) (bool, error) {
	_, _, err := m.a.PersistProfileAuthChallenge(ctx, profileID, challenge, proof)
	if errors.Is(err, accounts.ErrInvalidCredentials) || errors.Is(err, accounts.ErrNoSuchUser) || errors.Is(err, storage.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// snapshotProcessors hands each completed snapshot to every processor.
type snapshotProcessors []gstats.SnapshotProcessor

func (ps snapshotProcessors) SnapshotCompleted(ctx context.Context, s storage.GameSnapshot) {
	for _, p := range ps {
		p.SnapshotCompleted(ctx, s)
	}
}

// playerJoins reports a listed server gaining a player to natneg (registry
// listener; lock order master, then natneg). docs/services/natneg.md#adaptive-signals
type playerJoins struct {
	nn interface {
		PlayerJoined(ip netip.Addr, game string)
	}
	now     func() time.Time
	players map[string]playerCount
	swept   time.Time
}

type playerCount struct {
	n  int
	at time.Time
}

// playerJoinsTTL drops a server's count once it stops sending heartbeats
// (QR forgets it after 600 s, at times without an event).
const playerJoinsTTL = 10 * time.Minute

func (p *playerJoins) event(ev registry.Event) {
	now := p.now()
	if now.Sub(p.swept) >= time.Minute {
		p.swept = now
		maps.DeleteFunc(p.players, func(_ string, c playerCount) bool { return now.Sub(c.at) >= playerJoinsTTL })
	}
	s := ev.Server
	if ev.Kind == registry.DeleteServer || s.Deleted || s.Game == nil {
		delete(p.players, s.Key)
		return
	}
	n := len(s.Players)
	// QR v1 merges player rows and never drops one, so its numplayers is current.
	if v, ok := s.Keys["numplayers"]; ok && (s.Version == 1 || n == 0) {
		n = kvreader.Atoi(v)
	}
	prev, seen := p.players[s.Key]
	p.players[s.Key] = playerCount{n, now}
	if seen && n > prev.n {
		p.nn.PlayerJoined(s.Addr.Addr(), s.Game.Name)
	}
}

// matchReports tells NAT negotiation that a snapshot's sender played a game,
// so its direct introductions worked (natneg.Service.MatchReported). Stats
// rules may say a snapshot is no match (a profile update sent at sign-in).
type matchReports struct {
	nn      *natneg.Service
	catalog *catalog.Catalog
	stats   *snapstats.Processor // nil: every snapshot counts
}

func (m matchReports) SnapshotCompleted(_ context.Context, s storage.GameSnapshot) {
	g, ok := m.catalog.ByID(s.GameID)
	addr, err := netip.ParseAddrPort(s.IP)
	if !ok || err != nil || (m.stats != nil && !m.stats.IsMatch(s)) {
		return
	}
	m.nn.MatchReported(addr.Addr(), g.Name)
}

// groupWaiting fills server lists' numwaiting from peerchat's group rooms.
type groupWaiting struct{ w *peerchat.Waiting }

func (g groupWaiting) Waiting(_, groupID int) (int, bool) { return g.w.Count(groupID), true }
