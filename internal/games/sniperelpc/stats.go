package sniperelpc

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
)

// PageKey is the player progress page holding a profile's mission bests.
const PageKey = "sniper_missions"

// Best is a profile's best run of one mission: the run with the highest
// total, the earlier one on a tie (docs/games/sniperelpc/README.md#stats).
type Best struct {
	Total int64   `json:"total"`
	Stats []int64 `json:"stats"` // in Stats order
	Set   int64   `json:"set"`   // Unix time of the run
	Runs  int     `json:"runs"`  // runs reported, best or not
}

// Page is a profile's bests, keyed by mission number.
type Page struct {
	Missions map[string]*Best `json:"missions"`
}

// DecodePage reads a stored page (nil reads empty).
func DecodePage(raw json.RawMessage) (Page, error) {
	var p Page
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return Page{}, err
		}
	}
	if p.Missions == nil {
		p.Missions = map[string]*Best{}
	}
	return p, nil
}

// Mission is the best run of mission m, nil when none.
func (p Page) Mission(m int) *Best { return p.Missions[strconv.Itoa(m)] }

// Overall is the sum of the mission bests and when it last grew.
func (p Page) Overall() (total, set int64) {
	for _, b := range p.Missions {
		total += b.Total
		set = max(set, b.Set)
	}
	return total, set
}

// Run is one mission result as a snapshot reports it.
type Run struct {
	Sender  int64
	Proof   string
	Mission int
	Total   int64
	Stats   []int64
}

// ReadRun reads a mission-end snapshot: game key mission, and player 0's
// pid, auth, the Stats and total.
func ReadRun(r snapstats.Round) (Run, bool) {
	m, err := strconv.Atoi(strings.TrimSpace(r.Game["mission"]))
	if err != nil || m < 0 || m >= Missions {
		return Run{}, false
	}
	for _, p := range r.Players {
		if p.Index != 0 || p.ProfileID == 0 {
			continue
		}
		run := Run{Sender: p.ProfileID, Proof: p.Keys["auth"], Mission: m, Total: integer(p.Keys["total"])}
		for _, name := range Stats {
			run.Stats = append(run.Stats, integer(p.Keys[name]))
		}
		return run, run.Total > 0
	}
	return Run{}, false
}

func integer(s string) int64 { return int64(math.Round(snapstats.Number(s))) }

// ProofChecker checks a GenerateAuth proof (hex MD5 of the profile's
// password and the session challenge).
type ProofChecker interface {
	CheckProof(ctx context.Context, profileID int64, challenge, proof string) (bool, error)
}

// Rules is the stats ruleset; Proofs checks each run's auth_0 (nil skips it).
type Rules struct {
	Proofs ProofChecker
}

var (
	_ snapstats.Ruleset      = Rules{}
	_ snapstats.PlayerLister = Rules{}
	_ snapstats.Verifier     = Rules{}
)

// Rulesets maps the game to its Rules.
func Rulesets(proofs ProofChecker) map[int]snapstats.Ruleset {
	return map[int]snapstats.Ruleset{GameID: Rules{Proofs: proofs}}
}

// read is ReadRun, refusing a run about another profile than the one the
// session proved with \authp\, if it proved one.
func read(r snapstats.Round) (Run, bool) {
	run, ok := ReadRun(r)
	if !ok || (r.HostProfileID != 0 && int64(r.HostProfileID) != run.Sender) {
		return Run{}, false
	}
	return run, true
}

// PageKey is the bests page.
func (Rules) PageKey() string { return PageKey }

// Accept counts mission results with a positive total.
func (Rules) Accept(r snapstats.Round) bool {
	_, ok := read(r)
	return ok
}

// Players is the sender alone.
func (Rules) Players(r snapstats.Round) []snapstats.Player {
	run, ok := read(r)
	if !ok {
		return nil
	}
	return []snapstats.Player{{ProfileID: run.Sender}}
}

// Verify checks the sender's auth_0 against their password and the session
// challenge; snapshots stored without a challenge stay unchecked.
func (rl Rules) Verify(ctx context.Context, r snapstats.Round) (snapstats.Verdict, error) {
	if rl.Proofs == nil || r.Challenge == "" {
		return snapstats.Unchecked, nil
	}
	run, ok := read(r)
	if !ok || run.Proof == "" {
		return snapstats.Rejected, nil
	}
	valid, err := rl.Proofs.CheckProof(ctx, run.Sender, r.Challenge, run.Proof)
	switch {
	case err != nil:
		return snapstats.Unchecked, err
	case valid:
		return snapstats.Verified, nil
	}
	return snapstats.Rejected, nil
}

// Add keeps the run when it beats the sender's best of that mission: a
// higher total, or the same total completed earlier.
func (Rules) Add(old json.RawMessage, r snapstats.Round, _ snapstats.Player) (json.RawMessage, error) {
	page, err := DecodePage(old)
	if err != nil {
		return nil, err
	}
	run, ok := read(r)
	if !ok {
		return json.Marshal(page)
	}
	key := strconv.Itoa(run.Mission)
	b := page.Missions[key]
	if b == nil {
		b = &Best{}
		page.Missions[key] = b
	}
	b.Runs++
	if t := r.Time.Unix(); run.Total > b.Total || (run.Total == b.Total && t < b.Set) {
		b.Total, b.Stats, b.Set = run.Total, run.Stats, t
	}
	return json.Marshal(page)
}

// Refresh has nothing to bring up to date.
func (Rules) Refresh(json.RawMessage, time.Time) (json.RawMessage, error) { return nil, nil }

// Persist writes no slots: the client reads its scores over HTTP.
func (Rules) Persist(json.RawMessage) ([]snapstats.Slot, error) { return nil, nil }
