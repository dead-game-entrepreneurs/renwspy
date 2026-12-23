package thug_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/catalog"
	"github.com/dead-game-entrepreneurs/renwspy/internal/games/thug"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/registry"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web/gamestats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	"github.com/dead-game-entrepreneurs/renwspy/tests/service/web/webtest"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

const challenge = "abcdefghij"

// Level checksums of THUG 2's table (thug.THUG2.Levels): ba is index 3,
// se index 8 (after st, which upstream's list left out).
const (
	ba = "-844123056"
	se = "-1726262439"
)

type fixture struct {
	store *storage.Memory
	proc  *snapstats.Processor
	url   string
	pids  map[string]int64
	now   time.Time
}

// passwords checks proofs as the server does; every password is "pw<pid>".
type passwords struct{}

func (passwords) CheckProof(_ context.Context, pid int64, challenge, proof string) (bool, error) {
	return md5hex("pw"+id(pid)+challenge) == strings.ToLower(proof), nil
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

func setup(t *testing.T, nicks ...string) *fixture {
	ctx := context.Background()
	f := &fixture{store: storage.NewMemory(), pids: map[string]int64{}, now: time.Now().UTC()}
	for i, nick := range nicks {
		u, err := f.store.CreateUser(ctx, storage.User{Email: fmt.Sprintf("synth-%d@mail", i), PasswordMD5: "aa"})
		require.NoError(t, err)
		p, err := f.store.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: nick, Uniquenick: nick, NamespaceID: 1})
		require.NoError(t, err)
		f.pids[nick] = p.ID
	}
	f.proc = snapstats.New(nil, snapstats.Deps{Snapshots: f.store, Pages: f.store, Profiles: f.store, Persist: f.store, Boards: f.store},
		snapstats.Options{Rulesets: thug.Rulesets(passwords{}), PollInterval: time.Hour, Now: func() time.Time { return f.now }})
	f.url = webtest.Serve(t, gamestats.New(servicetest.Runtime(t, "web", nil), f.store, gamestats.Options{}))
	return f
}

type player struct {
	pid          int64
	name         string
	score, combo int64
}

// round is a round-end snapshot shaped like production's THUG 2 one: game
// keys, and per player name, pid, score, combo and the proof sent the host.
func round(level string, players ...player) map[string]string {
	d := map[string]string{"hostname": "Host", "mapname": "Barcelona", "gametype": "Trick Attack", "mapcrc": level,
		"gametypecrc": "818085795", "maxplayers": "2", "timelimit": "120", "fraglimit": "1000000", "highscore": "0"}
	for i, p := range players {
		n := "_" + strconv.Itoa(i)
		d["player"+n], d["pid"+n] = p.name, id(p.pid)
		d["score"+n], d["combo"+n] = id(p.score), id(p.combo)
		d["auth"+n], d["ctime"+n] = md5hex("pw"+id(p.pid)+challenge), "0"
	}
	return d
}

// send stores and processes a THUG 2 snapshot from a session that proved host.
func (f *fixture) send(t *testing.T, host int64, data map[string]string) {
	t.Helper()
	ctx := context.Background()
	sid, err := f.store.CreateGameSnapshot(ctx, thug.THUG2.GameID, int(host), "192.0.2.40:6500", challenge)
	require.NoError(t, err)
	require.NoError(t, f.store.AppendGameSnapshot(ctx, sid, storage.GameSnapshotUpdate{ProfileID: int(host),
		GameID: thug.THUG2.GameID, Data: data, Completed: true}))
	require.NoError(t, f.proc.ProcessSnapshot(ctx, sid))
}

func (f *fixture) page(t *testing.T, pid int64) *thug.Page {
	t.Helper()
	pg, err := f.store.PlayerProgress(context.Background(), thug.THUG2.GameID, pid, thug.PageKey)
	var raw []byte
	if err == nil {
		raw = pg.Data
	} else {
		require.ErrorIs(t, err, storage.ErrNotFound)
	}
	p, err := thug.DecodePage(raw)
	require.NoError(t, err)
	return p
}

// values reads a keyed persist slot as gstats serves it to the client.
func (f *fixture) values(t *testing.T, pid int64, index int) map[string]string {
	t.Helper()
	vs, err := f.store.PersistValues(context.Background(), storage.PersistKey{ProfileID: int(pid), GameID: thug.THUG2.GameID,
		Type: storage.PersistPublicRO, Index: index}, nil, time.Time{})
	require.NoError(t, err)
	out := map[string]string{}
	for _, v := range vs {
		out[v.Key] = string(v.Value)
	}
	return out
}

func (f *fixture) get(t *testing.T, path string) string {
	t.Helper()
	res := webtest.Do(t, http.MethodGet, f.url+path, "")
	require.Equal(t, http.StatusOK, res.Status, path)
	return res.Body
}

func TestBestsPersistAndRatings(t *testing.T) {
	f := setup(t, "Alpha", "Bravo", "Charlie")
	a, b, c := f.pids["Alpha"], f.pids["Bravo"], f.pids["Charlie"]

	f.send(t, a, round(ba, player{a, "Al/pha", 5000, 900}, player{b, "Bravo", 3000, 1200}))
	f.send(t, a, round(ba, player{a, "Al/pha", 4000, 950}))
	pa := f.page(t, a)
	require.Equal(t, "Al\\pha", pa.Name, "the client's / back to \\ (upstream)")
	require.Equal(t, 2, pa.Games)
	require.Equal(t, int64(5000), pa.HighScore)
	require.Equal(t, int64(950), pa.Levels[ba].HighCombo)

	// Index 0 is the rating; level n is index n of the client's table.
	require.Equal(t, map[string]string{"THUG2Rating": "3500"}, f.values(t, a, 0))
	require.Equal(t, map[string]string{"THUG2HighScore": "5000", "THUG2HighCombo": "950"}, f.values(t, a, 3))
	require.Equal(t, map[string]string{"THUG2HighScore": "0", "THUG2HighCombo": "0"}, f.values(t, a, 8))
	require.Equal(t, map[string]string{"THUG2HighScore": "3000", "THUG2HighCombo": "1200"}, f.values(t, b, 3))
	// Bravo: 1 at or below, 1 higher: (1+0.5)/3 of 3500.
	require.Equal(t, map[string]string{"THUG2Rating": "1750"}, f.values(t, b, 0))

	// Charlie's round rerates the field, Bravo included.
	f.send(t, c, round(se, player{c, "Charlie", 9000, 100}))
	require.Equal(t, map[string]string{"THUG2HighScore": "9000", "THUG2HighCombo": "100"}, f.values(t, c, 8))
	require.Equal(t, 3500, f.page(t, c).Rating)
	require.Equal(t, 2187, f.page(t, a).Rating, "Alpha: (2+0.5)/4 of 3500, itself counted at or below")
	require.Equal(t, 1312, f.page(t, b).Rating, "Bravo: (1+0.5)/4 of 3500")
	require.Equal(t, map[string]string{"THUG2Rating": "1312"}, f.values(t, b, 0))

	require.Equal(t, "9000:3500:Charlie\n5000:2187:Al\\pha\n3000:1312:Bravo\n", f.get(t, "/thug2pc/ratings.txt"))
	hs := f.get(t, "/thug2pc/hs_at.txt")
	require.True(t, strings.HasPrefix(hs, "Level:1435058265\nLevel:706189655\nLevel:"+ba+"\n5000:2187:Al\\pha\n3000:1312:Bravo\n"), hs)
	require.Contains(t, hs, "Level:"+se+"\n9000:3500:Charlie\n")
	require.Contains(t, f.get(t, "/thug2pc/bc_at.txt"), "Level:"+ba+"\n1200:1312:Bravo\n950:2187:Al\\pha\n")
}

func TestRecentBoards(t *testing.T) {
	f := setup(t, "Alpha", "Bravo")
	a, b := f.pids["Alpha"], f.pids["Bravo"]
	// Alpha's best on ba is 30 days old, past the monthly window.
	old := f.now.Add(-30 * 24 * time.Hour)
	require.NoError(t, f.store.UpdatePlayerProgress(context.Background(), thug.THUG2.GameID, a, thug.PageKey,
		func(json.RawMessage) (json.RawMessage, error) {
			return json.Marshal(thug.Page{Name: "Alpha", HighScore: 5000, HighCombo: 900, Games: 1, Levels: map[string]*thug.Best{
				ba: {HighScore: 5000, HighCombo: 900, RecentScore: 5000, RecentScoreTime: old, RecentCombo: 900, RecentComboTime: old}}})
		}))

	f.send(t, b, round(ba, player{b, "Bravo", 3000, 100}))
	m := f.now
	date := strconv.Itoa(int(m.Month())-1) + "/" + strconv.Itoa(m.Day()) + "/" + strconv.Itoa(m.Year()) + "\n"
	mo := f.get(t, "/thug2pc/hs_mo.txt")
	require.True(t, strings.HasPrefix(mo, date+"Level:1435058265\n"), mo)
	require.Contains(t, mo, "Level:"+ba+"\n3000:1750:Bravo\nLevel:")
	require.Contains(t, f.get(t, "/thug2pc/bc_mo.txt"), "Level:"+ba+"\n100:1750:Bravo\nLevel:")
	require.Contains(t, f.get(t, "/thug2pc/hs_at.txt"), "Level:"+ba+"\n5000:3500:Alpha\n3000:1750:Bravo\n")

	// A worse result after the window becomes Alpha's recent best.
	f.send(t, a, round(ba, player{a, "Alpha", 1000, 50}))
	require.Equal(t, int64(1000), f.page(t, a).Levels[ba].RecentScore)
	require.Equal(t, int64(5000), f.page(t, a).Levels[ba].HighScore)
	require.Contains(t, f.get(t, "/thug2pc/hs_mo.txt"), "Level:"+ba+"\n3000:1750:Bravo\n1000:3500:Alpha\nLevel:")

	// The hourly ranking ages entries out without new rounds.
	f.now = f.now.Add(29 * 24 * time.Hour)
	require.NoError(t, f.proc.Rank(context.Background(), thug.THUG2.GameID))
	require.Contains(t, f.get(t, "/thug2pc/hs_mo.txt"), "Level:"+ba+"\nLevel:")
}

func TestRoundsThatDoNotCount(t *testing.T) {
	f := setup(t, "Alpha", "Bravo")
	a, b := f.pids["Alpha"], f.pids["Bravo"]

	long := round(ba, player{a, "Alpha", 100, 1})
	long["timelimit"] = "300"
	f.send(t, a, long)
	untimed := round(ba, player{a, "Alpha", 100, 1})
	untimed["timelimit"] = "0"
	f.send(t, a, untimed)
	f.send(t, a, round("12345", player{a, "Alpha", 100, 1})) // a created park
	f.send(t, b, round(ba, player{a, "Alpha", 100, 1}))      // a proved host not in the round
	forged := round(ba, player{a, "Alpha", 100, 1}, player{b, "Bravo", 99999, 1})
	forged["auth_1"] = md5hex("wrong")
	f.send(t, a, forged)
	require.Zero(t, f.page(t, a).Games)
	require.Zero(t, f.page(t, b).Games)

	// A player past maxplayers is not counted; the others are.
	extra := round(ba, player{a, "Alpha", 100, 1}, player{b, "Bravo", 200, 2})
	extra["maxplayers"] = "1"
	f.send(t, a, extra)
	require.Equal(t, 1, f.page(t, a).Games)
	require.Zero(t, f.page(t, b).Games)
}

func TestNameAndLevels(t *testing.T) {
	require.Equal(t, "a\\b", thug.Name("a/b\n"))
	require.Len(t, thug.Name(strings.Repeat("é", 40)), thug.NameMax)
	require.Equal(t, 1, thug.THUG.Level("-154656044"))
	require.Equal(t, 7, thug.THUG2.Level("-206867541"), "st")
	require.Equal(t, 8, thug.THUG2.Level(se))
	require.Zero(t, thug.THUG2.Level("x"))
}

func TestDefaults(t *testing.T) {
	d := thug.Defaults{}
	key := func(game, index int) storage.PersistKey {
		return storage.PersistKey{ProfileID: 1, GameID: game, Type: storage.PersistPublicRO, Index: index}
	}
	v, ok := d.PersistDefault(key(1005, 0), "Rating")
	require.True(t, ok)
	require.Equal(t, "0", string(v))
	_, ok = d.PersistDefault(key(1005, 12), "HighCombo")
	require.True(t, ok)
	_, ok = d.PersistDefault(key(1005, 13), "HighCombo")
	require.False(t, ok, "past THUG's 12 levels")
	_, ok = d.PersistDefault(key(1003, 15), "THUG2HighScore")
	require.True(t, ok)
	_, ok = d.PersistDefault(key(1003, 0), "Rating")
	require.False(t, ok, "THUG 2's key is THUG2Rating")
	_, ok = d.PersistDefault(key(1005, 0), "HighScore")
	require.False(t, ok)
	_, ok = d.PersistDefault(key(706, 0), "Rating")
	require.False(t, ok, "another game")

	// THUG 1 reads \length\ as its data pointer: an empty string in its exe.
	require.Equal(t, 0x62e1b8, d.PersistLength(key(1005, 0), 9))
	require.Equal(t, 9, d.PersistLength(key(1003, 0), 9), "THUG 2 reads the data")
	require.Equal(t, 9, d.PersistLength(key(706, 0), 9))
}

// Board entries wait for a level load online, which only hosting shows
// (docs/games/thps5pc/README.md#board-crash).
func TestBoards(t *testing.T) {
	now := time.Date(2026, 12, 23, 21, 50, 0, 0, time.UTC)
	b := thug.NewBoards(func() time.Time { return now })
	ip := netip.MustParseAddr("203.0.113.7")
	thug2 := &catalog.Game{ID: 1003}
	host := func(game *catalog.Game, kind registry.Kind) {
		b.Event(registry.Event{Kind: kind, Server: &registry.Server{Game: game, From: netip.AddrPortFrom(ip, 6500)}})
	}

	require.False(t, b.Entries(1003, ip), "an unknown client may not have made its heap")
	require.True(t, b.Entries(706, ip), "other games are not gated")
	b.Online(thug2, ip)
	require.False(t, b.Entries(1003, ip))
	host(thug2, registry.NewServer)
	require.True(t, b.Entries(1003, ip))
	require.True(t, b.Entries(1003, netip.MustParseAddr("::ffff:203.0.113.7")), "a mapped address is the same client")
	require.False(t, b.Entries(1005, ip), "per title")
	b.Online(&catalog.Game{ID: 1005}, ip)
	require.False(t, b.Entries(1005, ip))
	require.False(t, b.Entries(1003, netip.MustParseAddr("203.0.113.8")))
	host(thug2, registry.DeleteServer)
	require.True(t, b.Entries(1003, ip), "the heap outlives the game")

	b.Online(thug2, ip)
	require.False(t, b.Entries(1003, ip), "going online again starts without the heap")
	host(&catalog.Game{ID: 706}, registry.NewServer)
	require.False(t, b.Entries(1003, ip))
	host(thug2, registry.UpdateServer)
	now = now.Add(thug.BoardsTTL)
	require.False(t, b.Entries(1003, ip), "forgotten after a day")

	// The site sends a client without the heap no entries.
	store := storage.NewMemory()
	doc := `{"high_scores_alltime":{"Level1":[{"score":1000,"rating":5,"nick":"Synth"}]},"high_scores_recent":{}}`
	require.NoError(t, store.PutLeaderboard(context.Background(), storage.Leaderboard{GameID: 1003, Data: json.RawMessage(doc), Modified: now}))
	url := webtest.Serve(t, gamestats.New(servicetest.Runtime(t, "web", nil), store, gamestats.Options{Boards: b}))
	from := "X-Real-IP: " + ip.String()
	b.Online(thug2, ip)
	require.Empty(t, webtest.Do(t, http.MethodGet, url+"/thug2pc/hs_at.txt", "", from).Body)
	host(thug2, registry.NewServer)
	require.Equal(t, "Level:Level1\n1000:5:Synth\n", webtest.Do(t, http.MethodGet, url+"/thug2pc/hs_at.txt", "", from).Body)
}

// failOnce fails the first rating slot write of one profile.
type failOnce struct {
	*storage.Memory
	pid    int64
	failed bool
}

func (f *failOnce) SetPersistValues(ctx context.Context, k storage.PersistKey, values []storage.PersistValue) (time.Time, error) {
	if !f.failed && int64(k.ProfileID) == f.pid && k.Index == 0 {
		f.failed = true
		return time.Time{}, errors.New("slot write failed")
	}
	return f.Memory.SetPersistValues(ctx, k, values)
}

func TestRerankedSlotWriteRetried(t *testing.T) {
	f := setup(t, "Alpha", "Bravo", "Charlie")
	a, b, c := f.pids["Alpha"], f.pids["Bravo"], f.pids["Charlie"]
	f.send(t, a, round(ba, player{a, "Alpha", 5000, 900}, player{b, "Bravo", 3000, 1200}))
	require.Equal(t, map[string]string{"THUG2Rating": "1750"}, f.values(t, b, 0))

	persist := &failOnce{Memory: f.store, pid: b}
	f.proc = snapstats.New(nil, snapstats.Deps{Snapshots: f.store, Pages: f.store, Profiles: f.store, Persist: persist, Boards: f.store},
		snapstats.Options{Rulesets: thug.Rulesets(passwords{}), PollInterval: time.Hour, Now: func() time.Time { return f.now }})
	ctx := context.Background()
	sid, err := f.store.CreateGameSnapshot(ctx, thug.THUG2.GameID, int(c), "192.0.2.40:6500", challenge)
	require.NoError(t, err)
	require.NoError(t, f.store.AppendGameSnapshot(ctx, sid, storage.GameSnapshotUpdate{ProfileID: int(c),
		GameID: thug.THUG2.GameID, Data: round(se, player{c, "Charlie", 9000, 100}), Completed: true}))

	// Charlie's round rerates Bravo, whose page commits before the slot fails.
	require.Error(t, f.proc.ProcessSnapshot(ctx, sid))
	require.Equal(t, 1312, f.page(t, b).Rating)
	require.Equal(t, map[string]string{"THUG2Rating": "1750"}, f.values(t, b, 0))

	// The retry finds Bravo's page already rated and still rewrites the slot.
	require.NoError(t, f.proc.ProcessSnapshot(ctx, sid))
	require.Equal(t, map[string]string{"THUG2Rating": "1312"}, f.values(t, b, 0))
}
