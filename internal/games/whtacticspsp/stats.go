package whtacticspsp

import (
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
// in a real run), so a report opened this close, same players, is the same match.
const startWindow = 20 * time.Second

// keepRecent is how many of a player's matches a late report can still replace.
const keepRecent = 32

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

// Seen is a recently counted match: when its report was opened and completed
// (Unix ms) and the changes it reported, so that a later one can replace it.
type Seen struct {
	Key     string           `json:"key"`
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

// checked reports whether a round's proofs are checked.
func (rl Rules) checked(r snapstats.Round) bool { return rl.Proofs != nil && r.Challenge != "" }

// Players are the named players; when proofs are checked, those without one
// (their console never answered the reporter) are left out.
func (rl Rules) Players(r snapstats.Round) []snapstats.Player {
	return slices.DeleteFunc(named(r), func(p snapstats.Player) bool {
		return rl.checked(r) && p.Keys["auth"] == ""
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
	if !rl.checked(r) {
		return snapstats.Unchecked, nil
	}
	players := rl.Players(r)
	if len(players) == 0 {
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
	m := Seen{Key: matchKey(named(r)), Started: r.Started.UnixMilli(), Ended: r.Time.UnixMilli(), Changes: map[string]int64{}}
	for _, k := range append([]string{"sp"}, Totals...) {
		m.Changes[k], _ = change(p, k)
	}
	i := slices.IndexFunc(page.Recent, func(s Seen) bool {
		d := m.Started - s.Started
		return s.Key == m.Key && max(d, -d) <= startWindow.Milliseconds()
	})
	if i < 0 {
		page.Matches++
		page.Recent = append(page.Recent, m)
	} else {
		if page.Recent[i].Ended > m.Ended {
			return json.Marshal(page)
		}
		for _, k := range Totals {
			page.Totals[k] -= page.Recent[i].Changes[k]
		}
		page.Recent[i] = m
	}
	for _, k := range Totals {
		page.Totals[k] += m.Changes[k]
	}
	for len(page.Recent) > keepRecent {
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

// matchKey names a match by its players.
func matchKey(players []snapstats.Player) string {
	ids := make([]string, len(players))
	for i, p := range players {
		ids[i] = strconv.FormatInt(p.ProfileID, 10)
	}
	slices.Sort(ids)
	return strings.Join(ids, ",")
}

// Refresh changes nothing: ranks are worked out when served.
func (Rules) Refresh(json.RawMessage, time.Time) (json.RawMessage, error) { return nil, nil }

// Persist writes no slots: the client reads its totals over HTTP.
func (Rules) Persist(json.RawMessage) ([]snapstats.Slot, error) { return nil, nil }
