package mclub3ps2

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
)

// PageKey is the player progress page holding a profile's stats.
const PageKey = "mc3_stats"

// Stat actions, the client's per-stat merge rule (docs/games/mclub3ps2/README.md#stats).
const (
	ActionAdd  = 0 // totals: wins, finishes, distance
	ActionMin  = 1 // best race times (o:TI)
	ActionMax  = 2 // best jump distance, air time
	maxSubID   = 0xffff
	maxStats   = 4096 // bounds one page (codes x race subids)
	statLength = 4
)

// Stat is one (code, subid) total.
type Stat struct {
	// Code is the four-character stat code packed big-endian (the client's intval).
	Code    int32   `json:"code"`
	SubID   int     `json:"subid"`
	Int     bool    `json:"int"`
	Action  int     `json:"action"`
	Value   float64 `json:"value"`
	Updated int64   `json:"updated"`
}

// Ascending reports whether lower values rank first (best times).
func (s Stat) Ascending() bool { return s.Action == ActionMin }

// Page is a profile's stats, keyed "code/subid".
type Page struct {
	Stats map[string]*Stat `json:"stats"`
}

// DecodePage reads a stored page (nil reads empty).
func DecodePage(raw json.RawMessage) (Page, error) {
	var p Page
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return Page{}, err
		}
	}
	if p.Stats == nil {
		p.Stats = map[string]*Stat{}
	}
	return p, nil
}

// Sorted lists the page's stats by code, then subid.
func (p Page) Sorted() []*Stat {
	out := make([]*Stat, 0, len(p.Stats))
	for _, s := range p.Stats {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b *Stat) int {
		return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.SubID, b.SubID))
	})
	return out
}

// StatKey names a (code, subid) entry.
func StatKey(code int32, subID int) string { return fmt.Sprintf("%d/%d", code, subID) }

// PackCode packs a four-character code as the client's intval.
func PackCode(name string) (int32, bool) {
	if len(name) != statLength || (name[0] != 'n' && name[0] != 'o') {
		return 0, false
	}
	return int32(uint32(name[0])<<24 | uint32(name[1])<<16 | uint32(name[2])<<8 | uint32(name[3])), true
}

// Report is one stat a player submitted.
type Report struct {
	Code   int32
	SubID  int
	Int    bool
	Action int
	Value  float64
}

// Reports reads a player's submitted stats: per code, <code>_intval and
// <code>_subids ("20,"), then <code>_{action,fmt,value}_<subid>.
func Reports(keys map[string]string) []Report {
	var out []Report
	for k := range keys {
		name, ok := strings.CutSuffix(k, "_intval")
		code, valid := PackCode(name)
		if !ok || !valid {
			continue
		}
		for sub := range strings.SplitSeq(keys[name+"_subids"], ",") {
			subID, err := strconv.Atoi(strings.TrimSpace(sub))
			if err != nil || subID < 0 || subID > maxSubID {
				continue
			}
			suffix := "_" + strconv.Itoa(subID)
			action, err1 := strconv.Atoi(keys[name+"_action"+suffix])
			format, err2 := strconv.Atoi(keys[name+"_fmt"+suffix])
			raw, has := keys[name+"_value"+suffix]
			if err1 != nil || err2 != nil || !has || action < ActionAdd || action > ActionMax || format < 0 || format > 2 {
				continue
			}
			r := Report{Code: code, SubID: subID, Int: format != 0, Action: action, Value: snapstats.Number(raw)}
			if r.Int {
				r.Value = math.Round(r.Value)
			}
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b Report) int { return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.SubID, b.SubID)) })
	return out
}

// Rules is the stats ruleset.
type Rules struct{}

// Rulesets maps the game to its Rules.
func Rulesets() map[int]snapstats.Ruleset { return map[int]snapstats.Ruleset{GameID: Rules{}} }

// PageKey is the stats page.
func (Rules) PageKey() string { return PageKey }

// proved reports whether p sent the round: each player reports their own
// snapshot after proving their profile with \authp\.
func proved(r snapstats.Round, p snapstats.Player) bool {
	return r.HostProfileID != 0 && p.ProfileID == int64(r.HostProfileID)
}

// Accept counts rounds whose sender reported stats about themselves.
func (Rules) Accept(r snapstats.Round) bool {
	return slices.ContainsFunc(r.Players, func(p snapstats.Player) bool { return proved(r, p) && len(Reports(p.Keys)) > 0 })
}

var _ snapstats.PlayerLister = Rules{}

// Players is the round's sender only; nobody else's stats are counted.
func (Rules) Players(r snapstats.Round) []snapstats.Player {
	var out []snapstats.Player
	for _, p := range r.Players {
		if proved(r, p) {
			out = append(out, p)
		}
	}
	return out
}

// Add folds the sender's stats into their page.
func (Rules) Add(old json.RawMessage, r snapstats.Round, p snapstats.Player) (json.RawMessage, error) {
	page, err := DecodePage(old)
	if err != nil {
		return nil, err
	}
	for _, rep := range Reports(p.Keys) {
		key := StatKey(rep.Code, rep.SubID)
		s := page.Stats[key]
		if s == nil {
			if len(page.Stats) >= maxStats || (rep.Action != ActionAdd && rep.Value == 0) {
				continue
			}
			s = &Stat{Code: rep.Code, SubID: rep.SubID, Value: rep.Value}
			page.Stats[key] = s
		} else {
			switch rep.Action {
			case ActionAdd:
				s.Value += rep.Value
			case ActionMin:
				if rep.Value > 0 && (s.Value == 0 || rep.Value < s.Value) {
					s.Value = rep.Value
				}
			case ActionMax:
				s.Value = max(s.Value, rep.Value)
			}
		}
		s.Int, s.Action, s.Updated = rep.Int, rep.Action, r.Time.Unix()
	}
	return json.Marshal(page)
}

// Refresh has nothing to bring up to date.
func (Rules) Refresh(json.RawMessage, time.Time) (json.RawMessage, error) { return nil, nil }

// Persist writes no slots: the client reads its stats from customgamequery.asp.
func (Rules) Persist(json.RawMessage) ([]snapstats.Slot, error) { return nil, nil }
