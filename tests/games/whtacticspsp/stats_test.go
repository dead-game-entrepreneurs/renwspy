package whtacticspsp_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/games/whtacticspsp"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/gstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web/gamestats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	proto "github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/gstats"
	"github.com/dead-game-entrepreneurs/renwspy/tests/service/web/webtest"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

// proofs accepts "proof-<pid>" as a player's auth.
type proofs struct{}

func (proofs) CheckProof(_ context.Context, pid int64, challenge, proof string) (bool, error) {
	return challenge == "challenge" && proof == "proof-"+strconv.FormatInt(pid, 10), nil
}

type fixture struct {
	t         *testing.T
	store     *storage.Memory
	processor *snapstats.Processor
	url       string
	a, b      string
}

func setup(t *testing.T) *fixture {
	ctx := context.Background()
	f := &fixture{t: t, store: storage.NewMemory()}
	profile := func(name string) string {
		u, err := f.store.CreateUser(ctx, storage.User{Email: name + "@mail", PasswordMD5: "aa"})
		require.NoError(t, err)
		p, err := f.store.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: name, Uniquenick: name, NamespaceID: 34})
		require.NoError(t, err)
		return strconv.FormatInt(p.ID, 10)
	}
	f.a, f.b = profile("Alpha"), profile("Bra;v=o")
	f.processor = snapstats.New(nil, snapstats.Deps{Snapshots: f.store, Pages: f.store, Profiles: f.store, Persist: f.store},
		snapstats.Options{Rulesets: whtacticspsp.Rulesets(proofs{})})
	h := whtacticspsp.NewRankings(nil, f.store, nil)
	f.url = webtest.Serve(t, gamestats.New(servicetest.Runtime(t, "web", nil), f.store, gamestats.Options{
		Pages: map[string]http.Handler{whtacticspsp.PathTop: h, whtacticspsp.PathNear: h}}))
	return f
}

// report processes the snapshot of a match a won against b, with override's
// keys replaced.
func (f *fixture) report(override map[string]string) {
	f.t.Helper()
	data := map[string]string{
		"pid_0": f.a, "auth_0": "proof-" + f.a, "sp_0": "16", "ep_0": "7500", "euk_0": "9", "oukbe_0": "4", "wins_0": "1",
		"games_0": "1", "hqs_0": "2", "ptime_0": "600",
		"pid_1": f.b, "auth_1": "proof-" + f.b, "sp_1": "-16", "ep_1": "2000", "euk_1": "4", "oukbe_1": "9", "wins_1": "0",
		"games_1": "1", "hqs_1": "0", "ptime_1": "600",
	}
	maps.Copy(data, override)
	ctx := context.Background()
	id, err := f.store.CreateGameSnapshot(ctx, whtacticspsp.GameID, 0, "192.0.2.10:6500", "challenge")
	require.NoError(f.t, err)
	require.NoError(f.t, f.store.AppendGameSnapshot(ctx, id, storage.GameSnapshotUpdate{
		GameID: whtacticspsp.GameID, Data: data, Completed: true}))
	_, err = f.processor.ProcessPending(ctx, whtacticspsp.GameID)
	require.NoError(f.t, err)
}

func (f *fixture) get(path string) string {
	f.t.Helper()
	res := webtest.Do(f.t, http.MethodGet, f.url+path, "")
	require.Equal(f.t, http.StatusOK, res.Status, path)
	return res.Body
}

func TestRankings(t *testing.T) {
	f := setup(t)
	assert.Empty(t, f.get("/whtacticspsp/toplist.asp?n=10"))
	assert.Equal(t, "pid="+f.a+";name=Alpha;sp=1000;ep=0;euk=0;oukbe=0;wins=0;games=0;hqs=0;ptime=0\n",
		f.get("/whtacticspsp/proxlist.asp?pid="+f.a+"&ab=0"), "a player without matches")
	assert.Empty(t, f.get("/whtacticspsp/proxlist.asp?pid=99999&ab=0"), "no such player")

	f.report(nil)
	f.report(nil) // the other player's report of the same match
	rowA := "pid=" + f.a + ";name=Alpha;rank=1;sp=1016;ep=7500;euk=9;oukbe=4;wins=1;games=1;hqs=2;ptime=600\n"
	rowB := "pid=" + f.b + ";name=Bravo;rank=2;sp=984;ep=2000;euk=4;oukbe=9;wins=0;games=1;hqs=0;ptime=600\n"
	assert.Equal(t, rowA+rowB, f.get("/whtacticspsp/toplist.asp?n=10"))
	assert.Equal(t, rowA, f.get("/whtacticspsp/toplist.asp?n=1"))
	assert.Equal(t, rowB, f.get("/whtacticspsp/proxlist.asp?pid="+f.b+"&ab=0"))
	assert.Equal(t, rowA+rowB, f.get("/whtacticspsp/proxlist.asp?pid="+f.b+"&ab=5"))

}

// brokenNames is a store whose profiles cannot be read.
type brokenNames struct{ *storage.Memory }

func (brokenNames) ProfileByID(context.Context, int64) (storage.Profile, error) {
	return storage.Profile{}, errors.New("storage down")
}

// Totals are served without the name when it cannot be read, and it is logged.
func TestNameNotRead(t *testing.T) {
	f := setup(t)
	f.report(nil)
	var logs bytes.Buffer
	h := whtacticspsp.NewRankings(slog.New(slog.NewTextHandler(&logs, nil)), brokenNames{f.store}, nil)
	top, err := h.Top(context.Background(), 1)
	require.NoError(t, err)
	assert.Contains(t, top, "pid="+f.a+";name=;rank=1;sp=1016;")
	assert.Contains(t, logs.String(), "level=ERROR")
}

// Totals add up over matches; of several reports of one match the last to
// complete counts, whatever order they are processed in.
func TestTotals(t *testing.T) {
	rules := whtacticspsp.Rules{}
	at := time.Unix(1_800_000_000, 0)
	round := func(started, ended time.Duration, sp, wins string) snapstats.Round {
		return snapstats.Round{Started: at.Add(started), Time: at.Add(ended), Players: []snapstats.Player{
			{Index: 0, ProfileID: 5, Keys: map[string]string{"sp": sp, "games": "1", "wins": wins, "ep": "100"}},
			{Index: 1, ProfileID: 6, Keys: map[string]string{"sp": "10", "games": "1"}}}}
	}
	total := func(rounds ...snapstats.Round) whtacticspsp.Page {
		var page json.RawMessage
		for _, r := range rounds {
			var err error
			page, err = rules.Add(page, r, r.Players[0])
			require.NoError(t, err)
		}
		got, err := whtacticspsp.DecodePage(page)
		require.NoError(t, err)
		return got
	}

	// Seen in an emulator: the host quits and reports a win, then the other player does.
	quitter := round(0, 5*time.Minute, "1813", "1")
	stayed := round(38*time.Millisecond, 5*time.Minute+56*time.Millisecond, "-2187", "0")
	for _, got := range []whtacticspsp.Page{total(quitter, stayed), total(stayed, quitter)} {
		assert.Equal(t, int64(0), got.Rating, "never below zero")
		assert.Equal(t, 1, got.Matches)
		assert.Equal(t, int64(0), got.Totals["wins"])
		assert.Equal(t, int64(100), got.Totals["ep"])
	}

	loss, win := round(0, time.Minute, "-2000", "0"), round(2*time.Minute, 3*time.Minute, "500", "1")
	again := round(time.Second, 4*time.Minute, "-2000", "0")
	assert.Equal(t, int64(500), total(loss, win, again).Rating, "a late report leaves later matches' rating alone")

	// Which report counts does not move the 20 seconds a match's reports open in.
	first, second := round(0, 100*time.Second, "-2000", "0"), round(time.Second, 101*time.Second, "-2000", "0")
	other := round(21*time.Second, 62*time.Second, "500", "1")
	for _, got := range []whtacticspsp.Page{total(first, second, other), total(second, first, other), total(first, other, second)} {
		assert.Equal(t, int64(500), got.Rating)
		assert.Equal(t, 2, got.Matches)
	}

	// Consoles open their reports together, so one near two matches is the nearest's.
	near := total(first, other, round(20*time.Second, 63*time.Second, "300", "1"))
	assert.Equal(t, int64(300), near.Rating)
	assert.Equal(t, 2, near.Matches)

	// A report opened 19 s after the first can complete 6 hours after that.
	hours := total(first, round(6*time.Hour+time.Second, 6*time.Hour+2*time.Second, "10", "1"),
		round(19*time.Second, 6*time.Hour+5*time.Second, "-2000", "0"))
	assert.Equal(t, 2, hours.Matches)

	var many []snapstats.Round
	for i := range 40 {
		many = append(many, round(time.Duration(i)*5*time.Minute, time.Duration(i)*5*time.Minute+time.Minute, "10", "1"))
	}
	long := total(append(many, many[20])...)
	assert.Equal(t, int64(1400), long.Rating)
	assert.Equal(t, 40, long.Matches)
	next := total(many[0], many[1], round(24*time.Hour, 25*time.Hour, "10", "1"))
	assert.Equal(t, int64(1030), next.Rating)
	assert.Len(t, next.Recent, 1, "matches no report can replace any more are folded in")

	assert.Equal(t, total(loss, win).Rating, total(win, loss).Rating, "matches count in the order they started")

	got := total(quitter, stayed, round(6*time.Minute, 9*time.Minute, "30", "1"))
	assert.Equal(t, int64(30), got.Rating, "a new match counts from zero")
	assert.Equal(t, 2, got.Matches)
	assert.Equal(t, int64(1), got.Totals["wins"])
	assert.Equal(t, int64(200), got.Totals["ep"])
}

// The two reports of an emulator match whose host quit: both players' consoles
// opened one at the start, and each claims the win. The one who stayed wins.
func TestHostQuits(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	open := func() int64 {
		id, err := f.store.CreateGameSnapshot(ctx, whtacticspsp.GameID, 0, "192.0.2.10:6500", "challenge")
		require.NoError(t, err)
		return id
	}
	finish := func(id int64, winner, loser, ptime string) {
		data := map[string]string{
			"auth_0": "proof-" + winner, "auth_1": "proof-" + loser, "ctime_0": "0", "ctime_1": "0", "ep_0": "7500", "ep_1": "2000",
			"euk_0": "0", "euk_1": "0", "games_0": "1", "games_1": "1", "hqs_0": "0", "hqs_1": "0", "oukbe_0": "0", "oukbe_1": "0",
			"pid_0": winner, "pid_1": loser, "player_0": "x", "player_1": "y", "ptime_0": ptime, "ptime_1": ptime,
			"sp_0": "2000", "sp_1": "-2000", "wins_0": "1", "wins_1": "0"}
		require.NoError(t, f.store.AppendGameSnapshot(ctx, id, storage.GameSnapshotUpdate{
			GameID: whtacticspsp.GameID, Data: data, Completed: true}))
	}
	other, host := open(), open()
	finish(host, f.a, f.b, "41")
	time.Sleep(5 * time.Millisecond)
	finish(other, f.b, f.a, "26")
	// Processed in the order they were opened, not completed.
	_, err := f.processor.ProcessPending(ctx, whtacticspsp.GameID)
	require.NoError(t, err)
	assert.Equal(t, "pid="+f.b+";name=Bravo;rank=1;sp=3000;ep=7500;euk=0;oukbe=0;wins=1;games=1;hqs=0;ptime=26\n"+
		"pid="+f.a+";name=Alpha;rank=2;sp=0;ep=2000;euk=0;oukbe=0;wins=0;games=1;hqs=0;ptime=26\n",
		f.get("/whtacticspsp/toplist.asp?n=10"))
}

// A player whose proof never reached the reporter is left out; the others count.
func TestMissingProof(t *testing.T) {
	f := setup(t)
	f.report(map[string]string{"auth_1": ""})
	top := f.get("/whtacticspsp/toplist.asp?n=10")
	assert.Contains(t, top, "name=Alpha;rank=1;sp=1016;")
	assert.NotContains(t, top, "Bravo")
}

func TestReportsThatDoNotCount(t *testing.T) {
	f := setup(t)
	for name, override := range map[string]map[string]string{
		"wrong proof":      {"auth_1": "proof-" + f.a},
		"no proofs":        {"auth_0": "", "auth_1": ""},
		"one player":       {"pid_1": "0"},
		"negative total":   {"ep_0": "-1"},
		"absurd rating":    {"sp_0": "99999999"},
		"malformed value":  {"wins_1": "x"},
		"one player twice": {"pid_1": f.a, "auth_1": "proof-" + f.a},
	} {
		f.report(override)
		assert.Empty(t, f.get("/whtacticspsp/toplist.asp?n=10"), name)
	}
}

// With proofs on, a report without a session challenge cannot be checked.
func TestNoChallenge(t *testing.T) {
	r := snapstats.Round{Players: []snapstats.Player{
		{Index: 0, ProfileID: 5, Keys: map[string]string{"games": "1", "auth": "proof-5"}},
		{Index: 1, ProfileID: 6, Keys: map[string]string{"games": "1", "auth": "proof-6"}}}}
	for rules, want := range map[whtacticspsp.Rules]snapstats.Verdict{
		{Proofs: proofs{}}: snapstats.Rejected,
		{}:                 snapstats.Unchecked,
	} {
		got, err := rules.Verify(context.Background(), r)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
}

type noProfiles struct{ gstats.Accounts }

func (noProfiles) Profile(context.Context, int) (gstats.Profile, error) {
	return gstats.Profile{}, gstats.ErrNoSuchProfile
}

// The client reads its match settings from profile 1's slot and keeps its own
// defaults on an empty reply, so the slot answers without that profile.
func TestSettingsSlot(t *testing.T) {
	store := storage.NewMemory()
	rt := servicetest.Runtime(t, "gstats", store)
	svc := gstats.New(rt, gstats.Deps{Accounts: noProfiles{}, Store: store}, gstats.Options{GameSlots: whtacticspsp.SettingsSlot})
	conn := servicetest.Dial(t, "tcp", servicetest.ServeTCP(t, rt, svc))
	r := bufio.NewReader(conn)
	ask := func(msg string) string {
		if msg != "" {
			_, err := conn.Write(proto.Encode([]byte(msg)))
			require.NoError(t, err)
		}
		b, err := proto.ReadMessage(r, proto.MaxMessage)
		require.NoError(t, err)
		return string(b)
	}
	challenge := proto.Parse([]byte(ask(""))).Value("challenge")
	require.Contains(t, ask(`\auth\\gamename\`+title+`\response\`+proto.Response(challenge, secret)+`\port\0\id\1`), `\sesskey\`)
	assert.Contains(t, ask(`\getpd\\pid\1\ptype\2\dindex\0\keys\\lid\3`), `\getpdr\1\lid\3\pid\1\length\0\data\`)
	assert.Contains(t, ask(`\getpd\\pid\2\ptype\2\dindex\0\keys\\lid\4`), `\getpdr\0\`, "other profiles must exist")

	// An operator's stored settings are served as the client reads them.
	_, err := store.SetPersistValues(context.Background(), storage.PersistKey{ProfileID: 1, GameID: whtacticspsp.GameID,
		Type: storage.PersistPublicRO}, []storage.PersistValue{{Key: "turnlength", Value: []byte("60")}})
	require.NoError(t, err)
	assert.Contains(t, ask(`\getpd\\pid\1\ptype\2\dindex\0\keys\\lid\5`), `\data\\turnlength\60`)
}
