package mclub3ps2_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/games/mclub3ps2"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web/gamestats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	"github.com/dead-game-entrepreneurs/renwspy/tests/service/web/webtest"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

type fixture struct {
	store     *storage.Memory
	a, b, c   int64
	url       string
	processor *snapstats.Processor
}

func setup(t *testing.T) *fixture {
	f := &fixture{store: storage.NewMemory()}
	f.a, f.b, f.c = f.profile(t, "Alpha"), f.profile(t, "Bravo"), f.profile(t, "Charlie")
	f.processor = snapstats.New(nil, snapstats.Deps{Snapshots: f.store, Pages: f.store, Profiles: f.store, Persist: f.store},
		snapstats.Options{Rulesets: mclub3ps2.Rulesets()})
	pages := map[string]http.Handler{
		mclub3ps2.PathLeaderboard: mclub3ps2.NewLeaderboard(nil, f.store),
		mclub3ps2.PathClubs:       mclub3ps2.NewClubs(nil, f.store),
	}
	f.url = webtest.Serve(t, gamestats.New(servicetest.Runtime(t, "web", nil), f.store, gamestats.Options{Pages: pages}))
	return f
}

func (f *fixture) profile(t *testing.T, nick string) int64 {
	ctx := context.Background()
	u, err := f.store.CreateUser(ctx, storage.User{Email: "synth-" + strings.ToLower(nick) + "@mail", PasswordMD5: "aa"})
	require.NoError(t, err)
	p, err := f.store.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: nick, Uniquenick: nick, NamespaceID: 1})
	require.NoError(t, err)
	return p.ID
}

func (f *fixture) get(t *testing.T, path string) string {
	t.Helper()
	res := webtest.Do(t, http.MethodGet, f.url+path, "")
	require.Equal(t, http.StatusOK, res.Status, path)
	return res.Body
}

// stat is one submitted stat: code, subid, fmt, action and value.
type stat struct {
	code          string
	sub, fmt, act int
	value         string
}

// report stores and processes a snapshot sent by host about pid, in the
// layout the client builds (FUN_001e2748, docs/games/mclub3ps2/README.md#stats).
func (f *fixture) report(t *testing.T, host, pid int64, stats ...stat) {
	t.Helper()
	data := map[string]string{"pid_0": fmt.Sprint(pid), "player_0": "x", "statsversion_0": "2", "hostname": "x"}
	subids := map[string]string{}
	for _, s := range stats {
		code, ok := mclub3ps2.PackCode(s.code)
		require.True(t, ok)
		data[s.code+"_intval_0"] = fmt.Sprint(code)
		subids[s.code] += fmt.Sprintf("%d,", s.sub)
		data[fmt.Sprintf("%s_action_%d_0", s.code, s.sub)] = fmt.Sprint(s.act)
		data[fmt.Sprintf("%s_fmt_%d_0", s.code, s.sub)] = fmt.Sprint(s.fmt)
		data[fmt.Sprintf("%s_value_%d_0", s.code, s.sub)] = s.value
	}
	for code, list := range subids {
		data[code+"_subids_0"] = list
	}
	ctx := context.Background()
	id, err := f.store.CreateGameSnapshot(ctx, mclub3ps2.GameID, int(host), "192.0.2.10:6500", "")
	require.NoError(t, err)
	require.NoError(t, f.store.AppendGameSnapshot(ctx, id, storage.GameSnapshotUpdate{ProfileID: int(host),
		GameID: mclub3ps2.GameID, Data: data, Completed: true}))
	_, err = f.processor.ProcessPending(ctx, mclub3ps2.GameID)
	require.NoError(t, err)
}

func code(t *testing.T, name string) int32 {
	c, ok := mclub3ps2.PackCode(name)
	require.True(t, ok)
	return c
}

func TestStats(t *testing.T) {
	const tokyo = 3<<12 | 5 // Remix's fourth city: race | city<<12
	f := setup(t)
	ctx := context.Background()
	f.report(t, f.a, f.a, stat{"nWIN", 0, 1, 0, "1"}, stat{"nmJD", 0, 0, 2, "80.500000"}, stat{"o:TI", 20, 0, 1, "61.000000"})
	f.report(t, f.a, f.a, stat{"nWIN", 0, 1, 0, "1"}, stat{"nmJD", 0, 0, 2, "70.000000"}, stat{"o:TI", 20, 0, 1, "59.500000"})
	f.report(t, f.b, f.b, stat{"nWIN", 0, 1, 0, "3"}, stat{"o:TI", 20, 0, 1, "65.250000"}, stat{"o:TI", 21, 0, 1, "0.000000"},
		stat{"o:TI", tokyo, 0, 1, "88.000000"})
	f.report(t, f.a, f.c, stat{"nWIN", 0, 1, 0, "50"}) // about someone else: not counted
	f.report(t, 0, f.c, stat{"nWIN", 0, 1, 0, "50"})   // sender never proved a profile

	got, err := f.store.PlayerProgress(ctx, mclub3ps2.GameID, f.a, mclub3ps2.PageKey)
	require.NoError(t, err)
	page, err := mclub3ps2.DecodePage(got.Data)
	require.NoError(t, err)
	values := map[string]float64{}
	for _, s := range page.Sorted() {
		values[fmt.Sprintf("%d/%d", s.Code, s.SubID)] = s.Value
	}
	require.Equal(t, map[string]float64{
		mclub3ps2.StatKey(code(t, "nWIN"), 0):  2,    // added
		mclub3ps2.StatKey(code(t, "nmJD"), 0):  80.5, // best kept
		mclub3ps2.StatKey(code(t, "o:TI"), 20): 59.5, // fastest kept
	}, values)
	_, err = f.store.PlayerProgress(ctx, mclub3ps2.GameID, f.c, mclub3ps2.PageKey)
	require.ErrorIs(t, err, storage.ErrNotFound)

	board := func(name string, sub, asc int) string {
		return f.get(t, fmt.Sprintf("%s?pid=0&statcode=%d&subid=%d&sortascending=%d&pos=0&rows=20",
			mclub3ps2.PathLeaderboard, code(t, name), sub, asc))
	}
	win := code(t, "nWIN")
	require.Equal(t, fmt.Sprintf("0 0 2\n%d 0 1 3 1 1 %d \"Bravo\"\n%d 0 1 2 2 2 %d \"Alpha\"\n", win, f.b, win, f.a),
		board("nWIN", 0, 0))
	ti := code(t, "o:TI")
	require.Equal(t, fmt.Sprintf("0 0 2\n%d 20 0 59.500000 1 1 %d \"Alpha\"\n%d 20 0 65.250000 2 2 %d \"Bravo\"\n", ti, f.a, ti, f.b),
		board("o:TI", 20, 1), "times rank lowest first")
	require.Equal(t, "0 0 0\n", board("o:TI", 21, 1), "a zero time is no time")
	require.Equal(t, fmt.Sprintf("0 0 1\n%d %d 0 88.000000 1 1 %d \"Bravo\"\n", ti, tokyo, f.b), board("o:TI", tokyo, 1))

	paged := f.get(t, fmt.Sprintf("%s?pid=0&statcode=%d&subid=0&sortascending=0&pos=1&rows=20", mclub3ps2.PathLeaderboard, win))
	require.Equal(t, fmt.Sprintf("0 0 2\n%d 0 1 2 2 2 %d \"Alpha\"\n", win, f.a), paged, "pos is 0-based")

	require.Equal(t, fmt.Sprintf("0 1\n%d 0 1 2 2 2\n%d 0 0 80.500000 1 1\n%d 20 0 59.500000 1 1\n", win, code(t, "nmJD"), ti),
		f.get(t, fmt.Sprintf("%s?pid=%d", mclub3ps2.PathLeaderboard, f.a)))
	require.Equal(t, "0 1\n", f.get(t, fmt.Sprintf("%s?pid=%d", mclub3ps2.PathLeaderboard, f.c)))
}

// task writes a club task into pid's persist slot, as SetPersistDataValues
// does, and asks for it to run (event 5).
func (f *fixture) task(t *testing.T, pid int64, kv ...string) string {
	t.Helper()
	var vals []storage.PersistValue
	for i := 0; i+1 < len(kv); i += 2 {
		vals = append(vals, storage.PersistValue{Key: kv[i], Value: []byte(kv[i+1])})
	}
	_, err := f.store.SetPersistValues(context.Background(), mclub3ps2.TaskSlot(pid), vals)
	require.NoError(t, err)
	return f.get(t, fmt.Sprintf("%s?event=5&pid=%d", mclub3ps2.PathClubs, pid))
}

func (f *fixture) status(t *testing.T, pid int64) int {
	m, err := f.store.ClubMember(context.Background(), mclub3ps2.GameID, pid)
	if err != nil {
		return 0
	}
	return m.Status
}

func TestClubs(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := func(n int64) string { return fmt.Sprint(n) }
	const tag = "1163152462" // "NITE" as the client packs it
	require.Equal(t, "C 0 0 -1\n", f.get(t, fmt.Sprintf("%s?event=0&pid=%d", mclub3ps2.PathClubs, f.a)))
	require.Equal(t, "C 0 -1\n", f.get(t, fmt.Sprintf("%s?event=5&pid=%d", mclub3ps2.PathClubs, f.a)), "no task written")

	require.Equal(t, "C 0 3 0\n", f.task(t, f.a, "task", "3", "version", "3", "clanname", "Night Crew",
		"clanuniq", tag, "clanmotto", "ride", "clanurl", "example.net"))
	require.Equal(t, "C 0 3 0\n", f.get(t, fmt.Sprintf("%s?event=5&pid=%d", mclub3ps2.PathClubs, f.a)), "answered again, not redone")
	require.Equal(t, fmt.Sprintf("C 0 0 %d \"Alpha\" 5 \"Night Crew\" %d %s 1 \"ride\" \"example.net\"\n", f.a, f.a, tag),
		f.get(t, fmt.Sprintf("%s?event=0&pid=%d", mclub3ps2.PathClubs, f.a)))

	require.Equal(t, "C 0 3 4\n", f.task(t, f.c, "task", "3", "version", "3", "clanname", "NIGHT CREW", "clanuniq", "1"),
		"name taken")
	require.Equal(t, "C 0 6 0\n", f.task(t, f.b, "task", "6", "version", "3", "clan", id(f.a), "sponsor", id(f.a)))
	require.Equal(t, mclub3ps2.StatusMember, f.status(t, f.b), "invited by an officer or the owner")
	require.Equal(t, "C 0 6 0\n", f.task(t, f.c, "task", "6", "version", "3", "clan", id(f.a), "sponsor", id(f.b)))
	require.Equal(t, mclub3ps2.StatusPledge, f.status(t, f.c), "invited by a member")

	require.Equal(t, "C 0 8 1\n", f.task(t, f.b, "task", "8", "version", "3", "clan", id(f.a), "targetpid", id(f.c)),
		"members cannot remove anyone")
	require.Equal(t, "C 0 9 0\n", f.task(t, f.a, "task", "9", "version", "3", "clan", id(f.a), "targetpid", id(f.c), "newstatus", "3"))
	require.Equal(t, mclub3ps2.StatusMember, f.status(t, f.c))
	require.Equal(t, "C 0 9 1\n", f.task(t, f.b, "task", "9", "version", "3", "clan", id(f.a), "targetpid", id(f.c), "newstatus", "4"))

	// Task 4 is only a write; the club takes it up when next read.
	require.NoError(t, f.store.SetClubInfo(ctx, mclub3ps2.GameID, f.a, "ride", "example.net", time.Now().Add(-time.Minute)))
	_, err := f.store.SetPersistValues(ctx, mclub3ps2.TaskSlot(f.a), []storage.PersistValue{
		{Key: "clanmotto", Value: []byte(`say "hi"`)}, {Key: "clanurl", Value: []byte("example.org")}})
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("C 0 2 {%d \"Alpha\" 5 \"\" %d} {%d \"Bravo\" 3 \"\" %d} {%d \"Charlie\" 3 \"\" %d} \"say hi\" \"example.org\"\n",
		f.a, f.a, f.b, f.a, f.c, f.b), f.get(t, fmt.Sprintf("%s?event=2&clanid=%d", mclub3ps2.PathClubs, f.a)))
	require.Equal(t, "C 0 2\n", f.get(t, fmt.Sprintf("%s?event=2&clanid=999999", mclub3ps2.PathClubs)))

	require.Equal(t, "C 0 8 0\n", f.task(t, f.a, "task", "8", "version", "3", "clan", id(f.a), "targetpid", id(f.c)))
	require.Equal(t, "C 0 6 0\n", f.get(t, fmt.Sprintf("%s?event=5&pid=%d", mclub3ps2.PathClubs, f.c)))
	require.Zero(t, f.status(t, f.c), "replaying an old join does not undo the removal")

	require.Equal(t, "C 0 8 0\n", f.task(t, f.b, "task", "8", "version", "3", "clan", id(f.a), "targetpid", id(f.b)), "leaving")
	require.Zero(t, f.status(t, f.b))
	require.Equal(t, "C 0 8 1\n", f.task(t, f.a, "task", "8", "version", "3", "clan", id(f.a), "targetpid", id(f.a)),
		"the owner deletes the club instead")
	require.Equal(t, "C 0 7 0\n", f.task(t, f.a, "task", "7", "version", "3"))
	require.Equal(t, "C 0 0 -1\n", f.get(t, fmt.Sprintf("%s?event=0&pid=%d", mclub3ps2.PathClubs, f.a)))
}

// failingTasks fails SetClubTask while fail is set.
type failingTasks struct {
	*storage.Memory
	fail bool
}

func (s *failingTasks) SetClubTask(ctx context.Context, t storage.ClubTask) error {
	if s.fail {
		return fmt.Errorf("synthetic: result not saved")
	}
	return s.Memory.SetClubTask(ctx, t)
}

func TestClubCreateRetry(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	store := &failingTasks{Memory: f.store, fail: true}
	h := mclub3ps2.NewClubs(nil, store)
	_, err := f.store.SetPersistValues(ctx, mclub3ps2.TaskSlot(f.a), []storage.PersistValue{
		{Key: "task", Value: []byte("3")}, {Key: "version", Value: []byte("3")}, {Key: "clanname", Value: []byte("Night Crew")}})
	require.NoError(t, err)

	_, err = h.Task(ctx, f.a)
	require.Error(t, err, "the club is created but its result is not saved")
	require.Equal(t, mclub3ps2.StatusOwner, f.status(t, f.a))

	store.fail = false
	got, err := h.Task(ctx, f.a)
	require.NoError(t, err)
	require.Equal(t, "C 0 3 0\n", got, "the retry answers the original success")
	again, err := h.Task(ctx, f.a)
	require.NoError(t, err)
	require.Equal(t, got, again)
}

func TestClubFull(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, err := f.store.CreateClub(ctx, storage.Club{GameID: mclub3ps2.GameID, ID: f.a, Name: "Full"}, mclub3ps2.StatusOwner)
	require.NoError(t, err)
	for i := 1; i < mclub3ps2.MaxMembers; i++ {
		_, err := f.store.AddClubMember(ctx, storage.ClubMember{GameID: mclub3ps2.GameID, ProfileID: int64(100000 + i),
			ClubID: f.a, Status: mclub3ps2.StatusMember})
		require.NoError(t, err)
	}
	require.Equal(t, "C 0 6 5\n", f.task(t, f.b, "task", "6", "version", "3", "clan", fmt.Sprint(f.a), "sponsor", fmt.Sprint(f.a)))
}
