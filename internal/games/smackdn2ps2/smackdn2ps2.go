// Package smackdn2ps2 is WWE SmackDown! vs. RAW 2006 (PS2): match records, My
// Record and rankings (docs/games/smackdn2ps2/README.md).
package smackdn2ps2

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/service/snapstats"
)

// GameID is smackdn2ps2 in the catalog.
const GameID = 1196

// PageKey is the player progress page holding a profile's Page.
const PageKey = "svr06_record"

// RecordSlot is the server-written record the client reads (public, index 60).
var RecordSlot = struct{ Type, Index int }{Type: 3, Index: 60}

// Result codes (RES<i>), read from client code.
const (
	resDraw       = 0
	resWin        = 1
	resLoss       = 2
	resDQ         = 3 // a one-point loss, taken as a DQ
	resDisconnect = 4
)

// pointsFor is the client's PNT for each RES (table 0x635b10; 0 for a disconnect).
var pointsFor = map[int]int{resDraw: 4, resWin: 10, resLoss: 2, resDQ: 1, resDisconnect: 0}

// maxPrestige bounds BPT0<i>, a championship's prestige; maxParticipants
// bounds MCNT (a server choice).
const (
	maxPrestige     = 1 << 20
	maxParticipants = 8
)

// duplicateWindow: a report naming the same players and results within it is
// the other console's report of the same match.
const duplicateWindow = 2 * time.Minute

// Record is one block of My Record (FNUM ... WPER).
type Record struct {
	Matches     int `json:"matches"`
	Points      int `json:"points"`
	Wins        int `json:"wins"`
	Losses      int `json:"losses"`
	Draws       int `json:"draws"`
	DQs         int `json:"dqs"`
	Disconnects int `json:"disconnects"`
	Streak      int `json:"streak"`
	Longest     int `json:"longest"`
}

func (r *Record) add(res, points int) {
	r.Matches++
	r.Points += points
	switch res {
	case resWin:
		r.Wins++
		r.Streak++
		r.Longest = max(r.Longest, r.Streak)
		return
	case resLoss:
		r.Losses++
	case resDraw:
		r.Draws++
	case resDQ:
		r.Losses++
		r.DQs++
	case resDisconnect:
		r.Disconnects++
	}
	r.Streak = 0
}

// WinPercent is the win percentage times ten, as the client reads WPER.
func (r Record) WinPercent() int {
	if r.Matches == 0 {
		return 0
	}
	return r.Wins * 1000 / r.Matches
}

// Page is a profile's stored totals.
type Page struct {
	Overall Record `json:"overall"`
	// Title counts title matches (BFLG 1) only.
	Title Record `json:"title"`
	// Defenses are title matches won with a championship staked: the current
	// run and all of them.
	Defenses      int `json:"defenses"`
	TotalDefenses int `json:"total_defenses"`
	// Belt is the championship last staked, with its prestige.
	Belt     string `json:"belt,omitempty"`
	Prestige int    `json:"prestige,omitempty"`
	Recent   []Seen `json:"recent,omitempty"`
}

// Seen is a recently counted match, for spotting a second report of it;
// Title is set once its title record is counted.
type Seen struct {
	Key   string `json:"key"`
	Time  int64  `json:"time"`
	Title bool   `json:"title,omitempty"`
}

// DecodePage reads a stored page; nil is an empty page.
func DecodePage(data json.RawMessage) (Page, error) {
	var p Page
	if data == nil {
		return p, nil
	}
	err := json.Unmarshal(data, &p)
	return p, err
}

// Rules are the game's snapstats ruleset.
type Rules struct{}

var (
	_ snapstats.Ruleset      = Rules{}
	_ snapstats.PlayerLister = Rules{}
	_ snapstats.Matcher      = Rules{}
)

// Rulesets maps the game to Rules.
func Rulesets() map[int]snapstats.Ruleset { return map[int]snapstats.Ruleset{GameID: Rules{}} }

// PageKey is the record page.
func (Rules) PageKey() string { return PageKey }

// Accept counts match reports whose results, points and prestige are ones
// the client sends.
func (Rules) Accept(r snapstats.Round) bool {
	if r.Game["EVENT"] != "MATCH_N_S" {
		return false
	}
	n, ok := number(r.Game["MCNT"])
	if !ok || n < 1 || n > maxParticipants {
		return false
	}
	for i := range n {
		s := strconv.Itoa(i)
		res, okRes := number(r.Game["RES"+s])
		pnt, okPnt := number(r.Game["PNT"+s])
		want, known := pointsFor[res]
		if !okRes || !okPnt || !known || pnt != want {
			return false
		}
		if bpt, ok := number(cmp.Or(r.Game["BPT0"+s], "0")); !ok || bpt < 0 || bpt > maxPrestige {
			return false
		}
	}
	return true
}

// Players are the report's participants with a profile; a disconnect
// report's partner (PID 0) is left out.
func (Rules) Players(r snapstats.Round) []snapstats.Player {
	n := min(atoi(r.Game["MCNT"]), maxParticipants)
	var out []snapstats.Player
	for i := range n {
		s := strconv.Itoa(i)
		pid := atoi(r.Game["PID"+s])
		if pid <= 0 {
			continue
		}
		out = append(out, snapstats.Player{Index: i, ProfileID: int64(pid), Keys: map[string]string{
			"RES": r.Game["RES"+s], "PNT": r.Game["PNT"+s], "BNM": r.Game["BNM0"+s], "BPT": r.Game["BPT0"+s],
		}})
	}
	return out
}

// IsMatch: a report naming two profiles was a played match.
func (rl Rules) IsMatch(r snapstats.Round) bool { return len(rl.Players(r)) >= 2 }

// Add folds one player's result into their page.
func (rl Rules) Add(old json.RawMessage, r snapstats.Round, p snapstats.Player) (json.RawMessage, error) {
	page, err := DecodePage(old)
	if err != nil {
		return nil, err
	}
	t, title := r.Time.Unix(), r.Game["BFLG"] == "1"
	key, overall := matchKey(rl.Players(r)), true
	for i := range page.Recent {
		s := &page.Recent[i]
		if s.Key != key || abs(t-s.Time) > int64(duplicateWindow/time.Second) {
			continue
		}
		if s.Title || !title {
			return json.Marshal(page)
		}
		// The BFLG 1 half of a disconnect pair: the title record only.
		s.Title, overall = true, false
		break
	}
	res, points := atoi(p.Keys["RES"]), atoi(p.Keys["PNT"])
	if overall {
		page.Overall.add(res, points)
		page.Recent = append(page.Recent, Seen{Key: key, Time: t, Title: title})
		page.Recent = page.Recent[max(0, len(page.Recent)-8):]
	}
	if title {
		page.Title.add(res, points)
		if belt := strings.TrimSpace(p.Keys["BNM"]); belt != "" {
			page.Belt, page.Prestige = belt, atoi(p.Keys["BPT"])
			if res == resWin {
				page.Defenses++
				page.TotalDefenses++
			} else {
				page.Defenses = 0
			}
		}
	}
	return json.Marshal(page)
}

// Refresh changes nothing: rankings are derived when served.
func (Rules) Refresh(json.RawMessage, time.Time) (json.RawMessage, error) { return nil, nil }

// Persist is the My Record slot.
func (Rules) Persist(data json.RawMessage) ([]snapstats.Slot, error) {
	page, err := DecodePage(data)
	if err != nil {
		return nil, err
	}
	return []snapstats.Slot{{Type: RecordSlot.Type, Index: RecordSlot.Index, Data: RecordData(page)}}, nil
}

// RecordData is the My Record text: overall keys, then T-prefixed title-match
// keys, ending in a NUL for the client's strlen (docs/games/smackdn2ps2/README.md#my-record).
func RecordData(p Page) []byte {
	var b strings.Builder
	for _, block := range []struct {
		prefix string
		r      Record
	}{{"", p.Overall}, {"T", p.Title}} {
		r := block.r
		for _, kv := range []struct {
			key string
			n   int
		}{{"FNUM", r.Matches}, {"PNT", r.Points}, {"WNUM", r.Wins}, {"LNUM", r.Losses}, {"ENUM", r.Draws},
			{"DNUM", r.DQs}, {"TNUM", r.Disconnects}, {"RNUM", r.Streak}, {"MRNUM", r.Longest}, {"WPER", r.WinPercent()}} {
			fmt.Fprintf(&b, `\%s%s\%d`, block.prefix, kv.key, kv.n)
		}
	}
	b.WriteString(`\`)
	return append([]byte(b.String()), 0)
}

// matchKey names a report by its participants and their results.
func matchKey(players []snapstats.Player) string {
	parts := make([]string, 0, len(players))
	for _, p := range players {
		parts = append(parts, strconv.FormatInt(p.ProfileID, 10)+":"+p.Keys["RES"])
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}

func atoi(s string) int {
	n, _ := number(s)
	return n
}

func number(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
