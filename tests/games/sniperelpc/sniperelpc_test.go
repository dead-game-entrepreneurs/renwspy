package sniperelpc_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/games/sniperelpc"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web/gamestats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	"github.com/dead-game-entrepreneurs/renwspy/tests/service/web/webtest"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

const challenge = "abcdefghij"

type fixture struct {
	store *storage.Memory
	proc  *snapstats.Processor
	url   string
	pids  map[string]int64
}

// passwords checks proofs as the server does: hex MD5 of the profile's
// password followed by the challenge; every password is "pw<pid>".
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
	f := &fixture{store: storage.NewMemory(), pids: map[string]int64{}}
	for i, nick := range nicks {
		u, err := f.store.CreateUser(ctx, storage.User{Email: fmt.Sprintf("synth-%d@mail", i), PasswordMD5: "aa"})
		require.NoError(t, err)
		p, err := f.store.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: nick, Uniquenick: nick, NamespaceID: 1})
		require.NoError(t, err)
		f.pids[nick] = p.ID
	}
	f.proc = snapstats.New(nil, snapstats.Deps{Snapshots: f.store, Pages: f.store, Profiles: f.store, Persist: f.store},
		snapstats.Options{Rulesets: sniperelpc.Rulesets(passwords{}), PollInterval: time.Hour})
	f.serve(t, f.store, nil)
	return f
}

// serve points f.url at the leaderboards reading store, flushing with flush.
func (f *fixture) serve(t *testing.T, store sniperelpc.StatsStore, flush sniperelpc.Flusher) {
	board := sniperelpc.NewLeaderboard(nil, store, flush)
	pages := map[string]http.Handler{sniperelpc.PathScore: board, sniperelpc.PathMission: board}
	f.url = webtest.Serve(t, gamestats.New(servicetest.Runtime(t, "web", nil), f.store, gamestats.Options{Pages: pages}))
}

// save stores a completed snapshot without processing it.
func (f *fixture) save(t *testing.T, data map[string]string) {
	t.Helper()
	ctx := context.Background()
	sid, err := f.store.CreateGameSnapshot(ctx, sniperelpc.GameID, 0, "192.0.2.40:6500", challenge)
	require.NoError(t, err)
	require.NoError(t, f.store.AppendGameSnapshot(ctx, sid, storage.GameSnapshotUpdate{GameID: sniperelpc.GameID,
		Data: data, Completed: true}))
}

// run is a mission-end snapshot as the client builds it (0x4bb6bf): game
// keys hostname and mission, player 0's stats, total, pid and auth.
func run(pid int64, mission int, total int64) map[string]string {
	d := map[string]string{"hostname": "SniperHost", "mission": strconv.Itoa(mission), "pid_0": id(pid),
		"total_0": id(total), "auth_0": md5hex("pw" + id(pid) + challenge)}
	for i, name := range sniperelpc.Stats {
		d[name+"_0"] = strconv.Itoa(i + 1)
	}
	return d
}

// send stores and processes a snapshot from a session that proved host (0: none).
func (f *fixture) send(t *testing.T, host int64, data map[string]string) {
	t.Helper()
	ctx := context.Background()
	sid, err := f.store.CreateGameSnapshot(ctx, sniperelpc.GameID, int(host), "192.0.2.40:6500", challenge)
	require.NoError(t, err)
	require.NoError(t, f.store.AppendGameSnapshot(ctx, sid, storage.GameSnapshotUpdate{ProfileID: int(host),
		GameID: sniperelpc.GameID, Data: data, Completed: true}))
	require.NoError(t, f.proc.ProcessSnapshot(ctx, sid))
}

func (f *fixture) page(t *testing.T, pid int64) sniperelpc.Page {
	t.Helper()
	pg, err := f.store.PlayerProgress(context.Background(), sniperelpc.GameID, pid, sniperelpc.PageKey)
	var raw []byte
	if err == nil {
		raw = pg.Data
	} else {
		require.ErrorIs(t, err, storage.ErrNotFound)
	}
	p, err := sniperelpc.DecodePage(raw)
	require.NoError(t, err)
	return p
}

func (f *fixture) get(t *testing.T, path string) string {
	t.Helper()
	res := webtest.Do(t, http.MethodGet, f.url+path, "")
	require.Equal(t, http.StatusOK, res.Status, path)
	return res.Body
}

func TestBestsAndProofs(t *testing.T) {
	f := setup(t, "Alpha", "Bravo")
	a, b := f.pids["Alpha"], f.pids["Bravo"]

	f.send(t, 0, run(a, 3, 500))
	f.send(t, 0, run(a, 3, 400))
	best := f.page(t, a).Mission(3)
	require.NotNil(t, best)
	require.Equal(t, int64(500), best.Total, "a worse run keeps the best")
	require.Equal(t, 2, best.Runs)

	better := run(a, 3, 900)
	better["headshot_0"] = "42"
	f.send(t, a, better) // a session that proved the sender
	best = f.page(t, a).Mission(3)
	require.Equal(t, int64(900), best.Total)
	require.Equal(t, int64(42), best.Stats[7])
	require.Equal(t, 3, best.Runs)

	forged := run(a, 3, 5000)
	forged["auth_0"] = md5hex("pw" + id(b) + challenge)
	f.send(t, 0, forged)
	f.send(t, b, run(a, 3, 5000))  // b's session cannot report a
	f.send(t, 0, run(a, 72, 5000)) // no such mission
	f.send(t, 0, run(a, 4, 0))     // nothing scored
	noProof := run(a, 3, 5000)
	delete(noProof, "auth_0")
	f.send(t, 0, noProof)
	require.Equal(t, int64(900), f.page(t, a).Mission(3).Total)
	require.Equal(t, 3, f.page(t, a).Mission(3).Runs)
	require.Len(t, f.page(t, a).Missions, 1)
	require.Empty(t, f.page(t, b).Missions)
}

func TestBoards(t *testing.T) {
	f := setup(t, "Alpha", "Bravo", "Charlie")
	a, b, c := f.pids["Alpha"], f.pids["Bravo"], f.pids["Charlie"]
	f.send(t, 0, run(a, 3, 900))
	f.send(t, 0, run(a, 5, 100))
	f.send(t, 0, run(b, 3, 700))
	f.send(t, 0, run(c, 5, 1200))

	require.Equal(t, fmt.Sprintf("SnipeScore|1|Charlie|%d|1200|2|Alpha|%d|1000|3|Bravo|%d|700|", c, a, b),
		f.get(t, sniperelpc.PathScore+"?pid=-1&rows=20"), "overall is the sum of mission bests")
	require.Equal(t, fmt.Sprintf("SnipeScore|1|Charlie|%d|1200|2|Alpha|%d|1000|3|Bravo|%d|700|", c, a, b),
		f.get(t, fmt.Sprintf("%s?pid=%d&rows=20", sniperelpc.PathScore, b)))

	stats := "1|2|3|4|5|6|7|8|9|10|11|12|13|14|"
	require.Equal(t, fmt.Sprintf("SnipeMission|1|Alpha|%d|%s900|", a, stats),
		f.get(t, fmt.Sprintf("%s?pid=%d&mission=3&rows=1", sniperelpc.PathMission, a)), "war record: the player's row")
	require.Equal(t, fmt.Sprintf("SnipeMission|2|Bravo|%d|%s700|", b, stats),
		f.get(t, fmt.Sprintf("%s?pid=%d&mission=3&rows=1", sniperelpc.PathMission, b)))
	require.Equal(t, "SnipeMission|", f.get(t, fmt.Sprintf("%s?pid=%d&mission=3&rows=1", sniperelpc.PathMission, c)),
		"war record: no score on that mission")
	require.Equal(t, fmt.Sprintf("SnipeMission|1|Alpha|%d|%s900|2|Bravo|%d|%s700|", a, stats, b, stats),
		f.get(t, sniperelpc.PathMission+"?rows=20&score=800&mission=3"))
	require.Equal(t, "SnipeMission|", f.get(t, sniperelpc.PathMission+"?pid=-1&rows=20&mission=9"))
	require.Equal(t, "SnipeMission|", f.get(t, sniperelpc.PathMission+"?pid=-1&rows=20"))
}

// TestPaging follows the client's moves (0x4b7040): page down asks
// score=<last row's score> and selects the next rank, page up score=<first
// row's score> and the rank before, so both must be in the reply.
func TestPaging(t *testing.T) {
	f := setup(t, "P1", "P2", "P3", "P4", "P5", "P6")
	for i := 1; i <= 6; i++ {
		f.send(t, 0, run(f.pids["P"+strconv.Itoa(i)], 1, int64(700-100*i)))
	}
	ranks := func(query string) []int {
		body := f.get(t, sniperelpc.PathScore+"?"+query)
		fields := strings.Split(strings.TrimSuffix(strings.TrimPrefix(body, "SnipeScore|"), "|"), "|")
		var out []int
		for i := 0; i+3 < len(fields); i += 4 {
			n, err := strconv.Atoi(fields[i])
			require.NoError(t, err)
			out = append(out, n)
		}
		return out
	}
	require.Equal(t, []int{1, 2, 3, 4}, ranks("pid=-1&rows=4"))
	require.Equal(t, []int{3, 4, 5, 6}, ranks(fmt.Sprintf("pid=%d&rows=4", f.pids["P5"])), "own row, centred")
	require.Equal(t, []int{3, 4, 5, 6}, ranks("rows=4&score=300"), "page down from rank 4 reaches rank 5")
	require.Equal(t, []int{2, 3, 4, 5}, ranks("rows=4&score=400"), "page up from rank 3 reaches rank 2")
	require.Equal(t, []int{3, 4, 5, 6}, ranks("rows=4&score=50"))
	require.Equal(t, []int{1, 2, 3, 4}, ranks("pid=999999&rows=4"), "not on the board: the top")
}

func TestFieldsFitTheClient(t *testing.T) {
	long := "Pipe|" + strings.Repeat("x", 40)
	f := setup(t, long)
	f.send(t, 0, run(f.pids[long], 2, 10))
	want := ("Pipe" + strings.Repeat("x", 40))[:29]
	require.Equal(t, fmt.Sprintf("SnipeScore|1|%s|%d|10|", want, f.pids[long]), f.get(t, sniperelpc.PathScore+"?pid=-1&rows=20"))
}

// TestPagingTies: a page that ends inside a run of equal totals must still
// reach the rank after it (and before it, paging up).
func TestPagingTies(t *testing.T) {
	f := setup(t, "P1", "P2", "P3", "P4", "P5", "P6")
	totals := []int64{600, 300, 300, 300, 300, 100}
	for i, total := range totals {
		f.send(t, 0, run(f.pids["P"+strconv.Itoa(i+1)], 1, total))
	}
	ranks := func(query string) []string {
		fields := strings.Split(strings.TrimPrefix(f.get(t, sniperelpc.PathScore+"?"+query), "SnipeScore|"), "|")
		var out []string
		for i := 0; i+3 < len(fields); i += 4 {
			out = append(out, fields[i])
		}
		return out
	}
	require.Equal(t, []string{"1", "2", "3", "4"}, ranks("pid=-1&rows=4"))
	require.Equal(t, []string{"1", "2", "3", "4", "5", "6"}, ranks("rows=4&score=300"),
		"page down from rank 4 (300) reaches rank 5, tied at 300; the tie and its neighbours exceed rows")
	require.Equal(t, []string{"3", "4", "5", "6"}, ranks("rows=4&score=100"))
	require.Equal(t, []string{"1", "2", "3", "4"}, ranks("rows=4&score=600"))
}

// TestTieKeepsEarlierRun: snapshots are processed in ID order, which need
// not be completion order; an equal total completed earlier wins.
func TestTieKeepsEarlierRun(t *testing.T) {
	const pid = 7
	round := func(at time.Time, total int64, headshots string) snapstats.Round {
		keys := map[string]string{"pid": id(pid), "total": id(total), "headshot": headshots}
		return snapstats.Round{GameID: sniperelpc.GameID, Time: at, Game: map[string]string{"mission": "2"},
			Players: []snapstats.Player{{Index: 0, ProfileID: pid, Keys: keys}}}
	}
	rules := sniperelpc.Rules{}
	later, earlier := time.Unix(2_000, 0), time.Unix(1_000, 0)
	page, err := rules.Add(nil, round(later, 50, "1"), snapstats.Player{ProfileID: pid})
	require.NoError(t, err)
	page, err = rules.Add(page, round(earlier, 50, "2"), snapstats.Player{ProfileID: pid})
	require.NoError(t, err)
	page, err = rules.Add(page, round(time.Unix(500, 0), 40, "3"), snapstats.Player{ProfileID: pid})
	require.NoError(t, err)
	p, err := sniperelpc.DecodePage(page)
	require.NoError(t, err)
	best := p.Mission(2)
	require.Equal(t, int64(50), best.Total)
	require.Equal(t, earlier.Unix(), best.Set)
	require.Equal(t, int64(2), best.Stats[7])
	require.Equal(t, 3, best.Runs)
}

// failingProfiles fails profile lookups other than "not found".
type failingProfiles struct{ *storage.Memory }

func (failingProfiles) ProfileByID(context.Context, int64) (storage.Profile, error) {
	return storage.Profile{}, errors.New("database unavailable")
}

func TestProfileLookupFailure(t *testing.T) {
	f := setup(t, "Alpha")
	f.send(t, 0, run(f.pids["Alpha"], 1, 10))
	f.serve(t, failingProfiles{f.store}, nil)
	res := webtest.Do(t, http.MethodGet, f.url+sniperelpc.PathScore+"?pid=-1&rows=20", "")
	require.Equal(t, http.StatusServiceUnavailable, res.Status)
}

// TestOwnRowAfterRun: the client asks for its own mission row right after
// sending the snapshot (0x4bb918); the read waits for the processor.
func TestOwnRowAfterRun(t *testing.T) {
	f := setup(t, "Alpha")
	a := f.pids["Alpha"]
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.proc.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	require.NoError(t, f.proc.Flush(ctx, sniperelpc.GameID)) // Run is past its startup drain
	f.serve(t, f.store, f.proc)

	f.save(t, run(a, 6, 321)) // not pushed: only the flush applies it before the hourly sweep
	require.Equal(t, fmt.Sprintf("SnipeMission|1|Alpha|%d|1|2|3|4|5|6|7|8|9|10|11|12|13|14|321|", a),
		f.get(t, fmt.Sprintf("%s?pid=%d&mission=6&rows=1", sniperelpc.PathMission, a)))
}

// failedFlush stands for a flush that failed or ran out of time.
type failedFlush struct{ err error }

func (f failedFlush) Flush(context.Context, int) error { return f.err }

// TestOwnRowNotFlushed: a request naming a player answers 503, not a row
// that may miss the run just sent, when the flush fails or times out.
func TestOwnRowNotFlushed(t *testing.T) {
	f := setup(t, "Alpha")
	a := f.pids["Alpha"]
	f.send(t, 0, run(a, 6, 321))
	for _, err := range []error{snapstats.ErrNotFlushed, context.DeadlineExceeded} {
		f.serve(t, f.store, failedFlush{err})
		res := webtest.Do(t, http.MethodGet, fmt.Sprintf("%s%s?pid=%d&mission=6&rows=1", f.url, sniperelpc.PathMission, a), "")
		require.Equal(t, http.StatusServiceUnavailable, res.Status, err.Error())
		require.Equal(t, "SnipeScore|1|Alpha|"+id(a)+"|321|", f.get(t, sniperelpc.PathScore+"?pid=-1&rows=20"),
			"boards that name no player read without a flush")
	}
}

// TestPagingLongTies: a run of equal totals is returned whole with its
// neighbours up to 100 rows. Past that the client, which sends only a score,
// cannot page through it: the reply stays at the run's first 100 rows.
func TestPagingLongTies(t *testing.T) {
	scores := func(f *fixture, query string) (ranks []string) {
		fields := strings.Split(strings.TrimPrefix(f.get(t, sniperelpc.PathScore+"?"+query), "SnipeScore|"), "|")
		for i := 0; i+3 < len(fields); i += 4 {
			ranks = append(ranks, fields[i])
		}
		return ranks
	}
	seq := func(from, to int) (out []string) {
		for i := from; i <= to; i++ {
			out = append(out, strconv.Itoa(i))
		}
		return out
	}
	nicks := func(n int) (out []string) {
		for i := range n {
			out = append(out, "P"+strconv.Itoa(i+1))
		}
		return out
	}

	f := setup(t, nicks(99)...)
	for i := 1; i <= 99; i++ {
		total := int64(300)
		switch i {
		case 1:
			total = 500
		case 99:
			total = 100
		}
		f.send(t, 0, run(f.pids["P"+strconv.Itoa(i)], 1, total))
	}
	require.Equal(t, seq(1, 99), scores(f, "rows=20&score=300"), "97 tied: the run and both neighbours")

	f = setup(t, nicks(101)...)
	for i := 1; i <= 101; i++ {
		f.send(t, 0, run(f.pids["P"+strconv.Itoa(i)], 1, 100))
	}
	require.Equal(t, seq(1, 100), scores(f, "rows=20&score=100"), "101 tied: capped at 100 rows")
}
