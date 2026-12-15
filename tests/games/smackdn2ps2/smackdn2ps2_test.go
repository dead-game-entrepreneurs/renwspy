package smackdn2ps2_test

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/games/smackdn2ps2"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/service/snapstats"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/service/web/gamestats"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/storage"
	"github.com/dead-game-entrepreneurs/reopenedspy/tests/service/web/webtest"
	"github.com/dead-game-entrepreneurs/reopenedspy/tests/support/servicetest"
)

type fixture struct {
	store     *storage.Memory
	a, b, c   int64
	url       string
	processor *snapstats.Processor
}

func setup(t *testing.T) *fixture {
	ctx := context.Background()
	f := &fixture{store: storage.NewMemory()}
	profile := func(email, unique string) int64 {
		u, err := f.store.CreateUser(ctx, storage.User{Email: email, PasswordMD5: "aa"})
		require.NoError(t, err)
		p, err := f.store.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: unique, Uniquenick: unique, NamespaceID: 7})
		require.NoError(t, err)
		return p.ID
	}
	f.a, f.b, f.c = profile("synth-a@mail", "Alpha"), profile("synth-b@mail", "Bravo"), profile("synth-c@mail", "Charlie Two")
	f.processor = snapstats.New(nil, snapstats.Deps{Snapshots: f.store, Pages: f.store, Profiles: f.store, Persist: f.store},
		snapstats.Options{Rulesets: smackdn2ps2.Rulesets()})
	pages := map[string]http.Handler{}
	for _, p := range smackdn2ps2.Paths {
		pages[p] = smackdn2ps2.NewRankings(nil, f.store)
	}
	f.url = webtest.Serve(t, gamestats.New(servicetest.Runtime(t, "web", nil), f.store, gamestats.Options{Pages: pages}))
	return f
}

// report stores and processes a host's MATCH_N_S snapshot. The store dates it
// now, so identical reports here are always one match reported twice.
func (f *fixture) report(t *testing.T, title bool, entries ...string) {
	t.Helper()
	f.reportData(t, title, nil, entries...)
}

// reportData is report with keys overridden.
func (f *fixture) reportData(t *testing.T, title bool, override map[string]string, entries ...string) {
	t.Helper()
	data := map[string]string{"EVENT": "MATCH_N_S", "PID": entries[0], "BFLG": "0", "PFLG": "0", "PPV": "0",
		"MCNT": fmt.Sprint(len(entries) / 5)}
	if title {
		data["BFLG"] = "1"
	}
	for i := 0; i+4 < len(entries); i += 5 {
		n := fmt.Sprint(i / 5)
		data["PID"+n], data["RES"+n], data["PNT"+n], data["BNM0"+n], data["BPT0"+n] = entries[i], entries[i+1], entries[i+2], entries[i+3], entries[i+4]
		data["SID"+n] = "0"
	}
	maps.Copy(data, override)
	ctx := context.Background()
	id, err := f.store.CreateGameSnapshot(ctx, smackdn2ps2.GameID, int(f.a), "192.0.2.10:6500", "")
	require.NoError(t, err)
	require.NoError(t, f.store.AppendGameSnapshot(ctx, id, storage.GameSnapshotUpdate{ProfileID: int(f.a),
		GameID: smackdn2ps2.GameID, Data: data, Completed: true}))
	_, err = f.processor.ProcessPending(ctx, smackdn2ps2.GameID)
	require.NoError(t, err)
}

func (f *fixture) page(t *testing.T, pid int64) smackdn2ps2.Page {
	got, err := f.store.PlayerProgress(context.Background(), smackdn2ps2.GameID, pid, smackdn2ps2.PageKey)
	require.NoError(t, err)
	p, err := smackdn2ps2.DecodePage(got.Data)
	require.NoError(t, err)
	return p
}

func (f *fixture) get(t *testing.T, path string) string {
	t.Helper()
	res := webtest.Do(t, http.MethodGet, f.url+path, "")
	require.Equal(t, http.StatusOK, res.Status, path)
	return res.Body
}

func id(n int64) string { return fmt.Sprint(n) }

// TestRecords: wins, losses, a DQ, a draw, a second console's report of the
// same match, and a disconnect self-report (PID 0 partner).
func TestRecords(t *testing.T) {
	f := setup(t)
	a, b, c := id(f.a), id(f.b), id(f.c)
	f.report(t, false, a, "1", "10", "", "0", b, "2", "2", "", "0")
	f.report(t, false, a, "1", "10", "", "0", b, "2", "2", "", "0") // the other console's report
	f.report(t, false, a, "1", "10", "", "0", c, "3", "1", "", "0")
	f.report(t, false, b, "0", "4", "", "0", a, "0", "4", "", "0")
	f.report(t, false, a, "4", "0", "", "0", "0", "4", "0", "", "0")

	assert.Equal(t, smackdn2ps2.Record{Matches: 4, Points: 24, Wins: 2, Draws: 1, Disconnects: 1, Streak: 0, Longest: 2},
		f.page(t, f.a).Overall)
	assert.Equal(t, smackdn2ps2.Record{Matches: 2, Points: 6, Losses: 1, Draws: 1}, f.page(t, f.b).Overall)
	assert.Equal(t, smackdn2ps2.Record{Matches: 1, Points: 1, Losses: 1, DQs: 1}, f.page(t, f.c).Overall)
	assert.Equal(t, 500, f.page(t, f.a).Overall.WinPercent(), "2 of 4: 50.0%, times ten")

	slot, err := f.store.PersistData(context.Background(), storage.PersistKey{ProfileID: int(f.a), GameID: smackdn2ps2.GameID,
		Type: 3, Index: 60}, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, `\FNUM\4\PNT\24\WNUM\2\LNUM\0\ENUM\1\DNUM\0\TNUM\1\RNUM\0\MRNUM\2\WPER\500`+
		`\TFNUM\0\TPNT\0\TWNUM\0\TLNUM\0\TENUM\0\TDNUM\0\TTNUM\0\TRNUM\0\TMRNUM\0\TWPER\0`+
		`\PFNUM\0\PPNT\0\PWNUM\0\PLNUM\0\PENUM\0\PDNUM\0\PTNUM\0\PRNUM\0\PMRNUM\0\PWPER\0`+"\x00", string(slot.Data))
}

// clientLookup ports the client's key lookup (0x5dd4a0), reading past the
// buffer as the console would; ok is false when it would not stop.
func clientLookup(key string, buf []byte) (value string, found, ok bool) {
	at := func(i int) byte {
		if i >= 0 && i < len(buf) {
			return buf[i]
		}
		return 'A'
	}
	p, n, inValue := 0, len(buf), true
	for steps := 0; ; steps++ {
		if steps > 10*len(buf)+100 {
			return "", false, false
		}
		if n == 0 {
			return "", false, true
		}
		if at(p) == '\\' {
			p, n, inValue = p+1, n-1, !inValue
		}
		match := !inValue
		for i := 0; match && i < len(key); i++ {
			match = at(p+i) == key[i]
		}
		if match {
			break
		}
		p, n = p+1, n-1
	}
	for at(p) != '\\' {
		p, n = p+1, n-1
	}
	var out []byte
	for {
		p, n = p+1, n-1
		c := at(p)
		if c == '\\' || n < 1 || len(out) > 30 {
			return string(out), true, true
		}
		out = append(out, c)
	}
}

// TestRecordParses: every key the My Record parser (0x5e0250) reads is found,
// and a key that is missing still ends the lookup (it hung on a trailing \).
func TestRecordParses(t *testing.T) {
	data := smackdn2ps2.RecordData(smackdn2ps2.Page{Overall: smackdn2ps2.Record{Matches: 12, Points: 34, Wins: 5, Losses: 6,
		Draws: 1, DQs: 2, Disconnects: 3, Streak: 4, Longest: 7}})
	text := data[:bytes.IndexByte(data, 0)] // the client passes strlen
	want := map[string]string{"FNUM": "12", "PNT": "34", "WNUM": "5", "LNUM": "6", "ENUM": "1", "DNUM": "2",
		"TNUM": "3", "RNUM": "4", "MRNUM": "7", "WPER": "416"}
	for _, prefix := range []string{"", "T", "P"} {
		for _, key := range []string{"FNUM", "PNT", "WNUM", "LNUM", "ENUM", "DNUM", "TNUM", "RNUM", "MRNUM", "WPER"} {
			v, found, ok := clientLookup(prefix+key, text)
			require.True(t, ok && found, prefix+key)
			if prefix == "" {
				assert.Equal(t, want[key], v, key)
			} else {
				assert.Equal(t, "0", v, prefix+key)
			}
		}
	}
	_, found, ok := clientLookup("XNUM", text)
	assert.True(t, ok && !found, "a missing key ends")
	_, _, ok = clientLookup("XNUM", append(text, '\\'))
	assert.False(t, ok, "the port reproduces the hang on a trailing backslash")
}

// TestTitleDisconnectPair: a title match's disconnect sends BFLG 0 then BFLG 1;
// the pair is one match overall and one title match.
func TestTitleDisconnectPair(t *testing.T) {
	f := setup(t)
	a := id(f.a)
	f.report(t, false, a, "4", "0", "", "0", "0", "4", "0", "", "0")
	f.report(t, true, a, "4", "0", "", "0", "0", "4", "0", "", "0")
	f.report(t, true, a, "4", "0", "", "0", "0", "4", "0", "", "0") // repeated

	p := f.page(t, f.a)
	assert.Equal(t, smackdn2ps2.Record{Matches: 1, Disconnects: 1}, p.Overall)
	assert.Equal(t, smackdn2ps2.Record{Matches: 1, Disconnects: 1}, p.Title)
}

// TestInvalidReports: results, points and prestige the client never sends are
// not counted, and later reports still are.
func TestInvalidReports(t *testing.T) {
	f := setup(t)
	a, b := id(f.a), id(f.b)
	f.report(t, false, a, "1", "-10", "", "0", b, "2", "2", "", "0")
	f.report(t, false, a, "99", "10", "", "0", b, "2", "2", "", "0")
	f.report(t, false, a, "", "4", "", "0", b, "2", "2", "", "0")
	f.report(t, true, a, "1", "10", "Synth Gold", "-5", b, "2", "2", "", "0")
	f.reportData(t, false, map[string]string{"MCNT": "9"}, a, "1", "10", "", "0", b, "2", "2", "", "0")

	_, err := f.store.PlayerProgress(context.Background(), smackdn2ps2.GameID, f.a, smackdn2ps2.PageKey)
	require.Error(t, err, "nothing counted")

	f.report(t, false, a, "1", "10", "", "0", b, "2", "2", "", "0")
	assert.Equal(t, 1, f.page(t, f.a).Overall.Wins)
}

// TestTitleMatches: BFLG 1 reports fill the title record, defenses and belt.
func TestTitleMatches(t *testing.T) {
	f := setup(t)
	a, b, c := id(f.a), id(f.b), id(f.c)
	f.report(t, true, a, "1", "10", "Synth Gold", "700", b, "2", "2", "", "0")
	f.report(t, true, a, "1", "10", "Synth Gold", "720", c, "2", "2", "", "0")
	f.report(t, true, a, "2", "2", "Synth Gold", "720", b, "1", "10", "Synth Tag", "320")

	pa, pb := f.page(t, f.a), f.page(t, f.b)
	assert.Equal(t, smackdn2ps2.Record{Matches: 3, Points: 22, Wins: 2, Losses: 1, Longest: 2}, pa.Title)
	assert.Equal(t, pa.Title, pa.Overall)
	assert.Equal(t, 0, pa.Defenses, "the run ended in the loss")
	assert.Equal(t, 2, pa.TotalDefenses)
	assert.Equal(t, "Synth Gold", pa.Belt)
	assert.Equal(t, 720, pa.Prestige)
	assert.Equal(t, 1, pb.Defenses)
	assert.Equal(t, "Synth Tag", pb.Belt)
	assert.Equal(t, 320, pb.Prestige)
}

// parse splits a rankings reply into its header numbers and rows.
func parse(t *testing.T, body string) (header []string, rows []string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	require.GreaterOrEqual(t, len(lines), 8, body)
	require.Equal(t, "ERROR:0", lines[0])
	require.True(t, strings.HasPrefix(lines[1], "CHKSUM:"))
	require.Equal(t, fmt.Sprintf("LENGTH:%d", len(strings.Join(lines[3:], "\n"))+1), lines[2])
	return lines[3:7], lines[7:]
}

func TestRankings(t *testing.T) {
	f := setup(t)
	a, b, c := id(f.a), id(f.b), id(f.c)
	f.report(t, false, a, "1", "10", "", "0", b, "2", "2", "", "0")
	f.report(t, false, c, "1", "10", "", "0", b, "2", "2", "", "0")
	f.report(t, false, c, "1", "10", "", "0", a, "3", "1", "", "0")

	// Overall: points. Charlie 20, Alpha 11, Bravo 4; the requester's row first.
	header, rows := parse(t, f.get(t, smackdn2ps2.PathTR201+"?PID="+b+"&RNO=1&SNO=0&CNT=100"))
	assert.Equal(t, []string{"3", "0", "100", "3"}, header)
	assert.Equal(t, []string{
		"3 " + b + " Bravo 2 0 2 0 0 0 0",
		"1 " + c + " Charlie_Two 2 2 0 0 0 0 1000",
		"2 " + a + " Alpha 2 1 1 0 1 0 500",
		"3 " + b + " Bravo 2 0 2 0 0 0 0",
	}, rows)

	// Losses: Bravo 2, then Alpha 1 and Charlie 0.
	_, rows = parse(t, f.get(t, smackdn2ps2.PathTR201+"?PID="+a+"&RNO=3&SNO=0&CNT=100"))
	assert.Equal(t, "1 "+b+" Bravo 2 0 2 0 0 0 0", rows[1])
	assert.Equal(t, "2 "+a+" Alpha 2 1 1 0 1 0 500", rows[2])

	// Longest win streak (TR_202 RNO 2): the last field is the streak.
	_, rows = parse(t, f.get(t, smackdn2ps2.PathTR202+"?PID="+c+"&RNO=2&SNO=0&CNT=100"))
	assert.Equal(t, "1 "+c+" Charlie_Two 2 2 0 0 0 0 2", rows[0], "own row")

	// Win percentage needs 20 matches: nobody is listed, but the own row is sent.
	header, rows = parse(t, f.get(t, smackdn2ps2.PathTR201+"?PID="+a+"&RNO=4&SNO=0&CNT=100"))
	assert.Equal(t, "0", header[3])
	assert.Equal(t, []string{"0 " + a + " Alpha 2 1 1 0 1 0 500"}, rows, "rank 0 shows Others")

	// An unknown requester still gets an own row.
	_, rows = parse(t, f.get(t, smackdn2ps2.PathTR201+"?PID=999999&RNO=2&SNO=0&CNT=100"))
	assert.Equal(t, "0 999999 - 0 0 0 0 0 0 0", rows[0])

	// Paging.
	header, rows = parse(t, f.get(t, smackdn2ps2.PathTR201+"?PID="+a+"&RNO=1&SNO=1&CNT=1"))
	assert.Equal(t, []string{"3", "1", "1", "1"}, header)
	assert.Equal(t, "2 "+a+" Alpha 2 1 1 0 1 0 500", rows[1])

	// A start past any int sum is clamped, not overflowed.
	header, rows = parse(t, f.get(t, smackdn2ps2.PathTR201+"?PID="+a+"&RNO=1&SNO=9223372036854775807&CNT=100"))
	assert.Equal(t, []string{"3", "9223372036854775807", "100", "0"}, header)
	assert.Len(t, rows, 1, "own row only")

	assert.Equal(t, "ERROR:1\nCHKSUM:0\nLENGTH:0\n", f.get(t, smackdn2ps2.PathTR201+"?PID="+a+"&RNO=7&SNO=0&CNT=100"))
}

func TestPrestigeRankings(t *testing.T) {
	f := setup(t)
	a, b, c := id(f.a), id(f.b), id(f.c)
	f.report(t, true, a, "1", "10", "Synth Gold", "700", b, "2", "2", "Synth Tag", "300")
	_, rows := parse(t, f.get(t, smackdn2ps2.PathTR203+"?PID="+c+"&RNO=1&SNO=0&CNT=100"))
	assert.Equal(t, []string{
		"0\t" + c + "\tCharlie Two\t-\t0",
		"1\t" + a + "\tAlpha\tSynth Gold\t700",
		"2\t" + b + "\tBravo\tSynth Tag\t300",
	}, rows)

	_, rows = parse(t, f.get(t, smackdn2ps2.PathTR202+"?PID="+a+"&RNO=4&SNO=0&CNT=100"))
	assert.Equal(t, "1 "+a+" Alpha 1 1 0 0 0 0 1", rows[0], "total title defenses, title record")
}
