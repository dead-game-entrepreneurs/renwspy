package whtacticspsp_test

import (
	"bufio"
	"context"
	"encoding/json"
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
	f.report(map[string]string{"ptime_0": "601"}) // the other player's report of the same match
	rowA := "pid=" + f.a + ";name=Alpha;rank=1;sp=1016;ep=7500;euk=9;oukbe=4;wins=1;games=1;hqs=2;ptime=600\n"
	rowB := "pid=" + f.b + ";name=Bravo;rank=2;sp=984;ep=2000;euk=4;oukbe=9;wins=0;games=1;hqs=0;ptime=600\n"
	assert.Equal(t, rowA+rowB, f.get("/whtacticspsp/toplist.asp?n=10"))
	assert.Equal(t, rowA, f.get("/whtacticspsp/toplist.asp?n=1"))
	assert.Equal(t, rowB, f.get("/whtacticspsp/proxlist.asp?pid="+f.b+"&ab=0"))
	assert.Equal(t, rowA+rowB, f.get("/whtacticspsp/proxlist.asp?pid="+f.b+"&ab=5"))

}

// A later match of the same players adds to their totals; the same match
// reported again does not.
func TestTotals(t *testing.T) {
	rules := whtacticspsp.Rules{}
	at := time.Unix(1_800_000_000, 0)
	round := func(after time.Duration, sp string) snapstats.Round {
		return snapstats.Round{Time: at.Add(after), Players: []snapstats.Player{
			{Index: 0, ProfileID: 5, Keys: map[string]string{"sp": sp, "games": "1", "ep": "100"}},
			{Index: 1, ProfileID: 6, Keys: map[string]string{"sp": "10", "games": "1"}}}}
	}
	var page json.RawMessage
	for _, r := range []snapstats.Round{round(0, "-10"), round(20*time.Second, "-11"), round(10*time.Minute, "30")} {
		var err error
		page, err = rules.Add(page, r, r.Players[0])
		require.NoError(t, err)
	}
	got, err := whtacticspsp.DecodePage(page)
	require.NoError(t, err)
	assert.Equal(t, int64(1020), got.Rating)
	assert.Equal(t, 2, got.Matches)
	assert.Equal(t, int64(200), got.Totals["ep"])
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
