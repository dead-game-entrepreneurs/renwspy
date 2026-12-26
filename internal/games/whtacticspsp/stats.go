package whtacticspsp

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
)

// PageKey is the player progress page holding a profile's totals.
const PageKey = "squad_command"

// StartRating is a new player's rating, the client's default for sp.
const StartRating = 1000

// maxChange bounds one match's change of any value (a server choice).
const maxChange = 1_000_000

// maxPlayers is the client's largest room.
const maxPlayers = 8

// startWindow: consoles open their reports of a match together (within 40 ms
// in an emulator), so a player's reports opened this close are of one match.
const startWindow = 20 * time.Second

// keepRecent is how long a match can still be replaced: snapstats drops a
// report left unfinished for 6 hours, and it may open startWindow later.
const keepRecent = 6*time.Hour + startWindow

// Totals are the summed values besides the rating, in reply order.
var Totals = []string{"ep", "euk", "oukbe", "wins", "games", "hqs", "ptime"}

// Page is a profile's totals. Base is the rating before the Recent matches.
type Page struct {
	Base    int64            `json:"base"`
	Rating  int64            `json:"rating"`
	Totals  map[string]int64 `json:"totals"`
	Matches int              `json:"matches"`
	Recent  []Seen           `json:"recent,omitempty"`
}

// Seen is a recently counted match (times in Unix µs): when its first report
// was opened, and when the report that counts completed and what it changed.
type Seen struct {
	Started int64            `json:"started"`
	Ended   int64            `json:"ended"`
	Changes map[string]int64 `json:"changes"`
}

// DecodePage reads a stored page (nil reads as a new player).
func DecodePage(raw json.RawMessage) (Page, error) {
	p := Page{Base: StartRating, Rating: StartRating}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return Page{}, err
		}
	}
	if p.Totals == nil {
		p.Totals = map[string]int64{}
	}
	return p, nil
}

// ProofChecker checks a GenerateAuth proof (hex MD5 of the profile's
// password and the session challenge).
type ProofChecker interface {
	CheckProof(ctx context.Context, profileID int64, challenge, proof string) (bool, error)
}

// Rules is the stats ruleset; Proofs checks players' auth_<n> (nil skips it).
type Rules struct {
	Proofs ProofChecker
}

var (
	_ snapstats.Ruleset      = Rules{}
	_ snapstats.PlayerLister = Rules{}
	_ snapstats.Verifier     = Rules{}
	_ snapstats.Matcher      = Rules{}
)

// Rulesets maps the game to its Rules.
func Rulesets(proofs ProofChecker) map[int]snapstats.Ruleset {
	return map[int]snapstats.Ruleset{GameID: Rules{Proofs: proofs}}
}

// PageKey is the totals page.
func (Rules) PageKey() string { return PageKey }

// change reads one value's change; only the rating may go down.
func change(p snapstats.Player, key string) (int64, bool) {
	s := strings.TrimSpace(p.Keys[key])
	if s == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n <= maxChange && n >= -maxChange && (n >= 0 || key == "sp")
}

// named are the report's players with a profile and at least one value.
func named(r snapstats.Round) []snapstats.Player {
	var out []snapstats.Player
	for _, p := range r.Players {
		if p.ProfileID != 0 && (p.Keys["sp"] != "" || p.Keys["games"] != "") {
			out = append(out, p)
		}
	}
	return out
}

// Players are the named players; when proofs are checked, those without one
// (their console never answered the reporter) are left out.
func (rl Rules) Players(r snapstats.Round) []snapstats.Player {
	return slices.DeleteFunc(named(r), func(p snapstats.Player) bool {
		return rl.Proofs != nil && p.Keys["auth"] == ""
	})
}

// Accept counts results with plausible values for 2 to 8 distinct players,
// the session's proved profile among them when it proved one.
func (rl Rules) Accept(r snapstats.Round) bool {
	players := named(r)
	if len(players) < 2 || len(players) > maxPlayers {
		return false
	}
	seen := map[int64]bool{}
	for _, p := range players {
		if seen[p.ProfileID] {
			return false
		}
		seen[p.ProfileID] = true
		for _, k := range append([]string{"sp"}, Totals...) {
			if _, ok := change(p, k); !ok {
				return false
			}
		}
	}
	return r.HostProfileID == 0 || seen[int64(r.HostProfileID)]
}

// IsMatch: a result naming two profiles was a played match.
func (Rules) IsMatch(r snapstats.Round) bool { return len(named(r)) >= 2 }

// Verify checks every auth_<n> sent against its player's password and the
// reporter's session challenge: one wrong proof, or none, rejects the report.
func (rl Rules) Verify(ctx context.Context, r snapstats.Round) (snapstats.Verdict, error) {
	if rl.Proofs == nil {
		return snapstats.Unchecked, nil
	}
	players := rl.Players(r)
	if len(players) == 0 || r.Challenge == "" {
		return snapstats.Rejected, nil
	}
	for _, p := range players {
		valid, err := rl.Proofs.CheckProof(ctx, p.ProfileID, r.Challenge, p.Keys["auth"])
		if err != nil {
			return snapstats.Unchecked, err
		}
		if !valid {
			return snapstats.Rejected, nil
		}
	}
	return snapstats.Verified, nil
}

// Add adds a match's changes to a player's totals. Of a match's reports the
// last to complete counts (docs/games/whtacticspsp/README.md#results).
func (Rules) Add(old json.RawMessage, r snapstats.Round, p snapstats.Player) (json.RawMessage, error) {
	page, err := DecodePage(old)
	if err != nil {
		return nil, err
	}
	m := Seen{Started: r.Started.UnixMicro(), Ended: r.Time.UnixMicro(), Changes: map[string]int64{}}
	for _, k := range append([]string{"sp"}, Totals...) {
		m.Changes[k], _ = change(p, k)
	}
	// Consoles open theirs together, so the nearest match is the likeliest.
	i, nearest := -1, startWindow.Microseconds()
	for j, s := range page.Recent {
		if d := max(m.Started-s.Started, s.Started-m.Started); d <= nearest {
			i, nearest = j, d
		}
	}
	if i < 0 {
		page.Matches++
		page.Recent = append(page.Recent, m)
	} else {
		// Keep the first opening whichever report counts, so the window stays put.
		first := min(m.Started, page.Recent[i].Started)
		if page.Recent[i].Ended > m.Ended {
			m = page.Recent[i]
		}
		for _, k := range Totals {
			page.Totals[k] -= page.Recent[i].Changes[k]
		}
		m.Started = first
		page.Recent[i] = m
	}
	for _, k := range Totals {
		page.Totals[k] += m.Changes[k]
	}
	slices.SortStableFunc(page.Recent, func(a, b Seen) int { return cmp.Compare(a.Started, b.Started) })
	newest := page.Recent[len(page.Recent)-1].Started
	for newest-page.Recent[0].Started > keepRecent.Microseconds() {
		page.Base = rate(page.Base, page.Recent[:1])
		page.Recent = page.Recent[1:]
	}
	page.Rating = rate(page.Base, page.Recent)
	return json.Marshal(page)
}

// rate applies matches' rating changes in turn, never below 0: the client
// reads a lower rating as 0.
func rate(rating int64, matches []Seen) int64 {
	for _, m := range matches {
		rating = max(0, rating+m.Changes["sp"])
	}
	return rating
}

// Refresh changes nothing: ranks are worked out when served.
func (Rules) Refresh(json.RawMessage, time.Time) (json.RawMessage, error) { return nil, nil }

// Persist writes no slots: the client reads its totals over HTTP.
func (Rules) Persist(json.RawMessage) ([]snapstats.Slot, error) { return nil, nil }
