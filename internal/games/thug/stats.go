package thug

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/snapstats"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// Page is a profile's bests. The top-level highscore, rating and last_name
// are what gamestats' ratings.txt lists.
type Page struct {
	Name      string `json:"last_name"`
	HighScore int64  `json:"highscore"`
	HighCombo int64  `json:"highcombo"`
	Games     int    `json:"num_games"`
	Rating    int    `json:"rating"`
	// Levels are keyed by level checksum, as upstream's map_scores.
	Levels map[string]*Best `json:"map_scores"`
}

// Best is a profile's bests on one level, all time and recent: a recent best
// is replaced by any better one and by any result once it is Recent old.
type Best struct {
	HighScore       int64     `json:"highscore"`
	HighCombo       int64     `json:"highcombo"`
	RecentScore     int64     `json:"recent_highscore"`
	RecentScoreTime time.Time `json:"recent_highscore_time"`
	RecentCombo     int64     `json:"recent_highcombo"`
	RecentComboTime time.Time `json:"recent_highcombo_time"`
}

// DecodePage reads a page; nil is an empty one.
func DecodePage(raw json.RawMessage) (*Page, error) {
	p := &Page{}
	if raw != nil {
		if err := json.Unmarshal(raw, p); err != nil {
			return nil, err
		}
	}
	if p.Levels == nil {
		p.Levels = map[string]*Best{}
	}
	return p, nil
}

// ProofChecker checks a GenerateAuth proof (hex MD5 of the profile's
// password and the host's session challenge).
type ProofChecker interface {
	CheckProof(ctx context.Context, profileID int64, challenge, proof string) (bool, error)
}

// Rules is a title's snapstats.Ruleset; Proofs checks every counted
// player's auth_<n> (nil skips it).
type Rules struct {
	Game   *Game
	Proofs ProofChecker
}

var (
	_ snapstats.Ruleset      = Rules{}
	_ snapstats.PlayerLister = Rules{}
	_ snapstats.Verifier     = Rules{}
	_ snapstats.Ranker       = Rules{}
)

// Rulesets maps both titles to their Rules.
func Rulesets(proofs ProofChecker) map[int]snapstats.Ruleset {
	out := map[int]snapstats.Ruleset{}
	for _, g := range Games {
		out[g.GameID] = Rules{Game: g, Proofs: proofs}
	}
	return out
}

// PageKey is the bests page.
func (Rules) PageKey() string { return PageKey }

// Accept counts a timed round of at most MaxTimeLimit seconds on one of the
// title's levels with signed-in players, the proved host among them.
func (rl Rules) Accept(r snapstats.Round) bool { return len(rl.Players(r)) > 0 }

// Players are the round's signed-in players among its maxplayers slots
// (upstream's), or none when the round does not count.
func (rl Rules) Players(r snapstats.Round) []snapstats.Player {
	limit := integer(r.Game["timelimit"])
	if limit <= 0 || limit > MaxTimeLimit || rl.Game.Level(r.Game["mapcrc"]) == 0 {
		return nil
	}
	slots := integer(r.Game["maxplayers"])
	var out []snapstats.Player
	host := r.HostProfileID == 0
	for _, p := range r.Players {
		if p.ProfileID == 0 || int64(p.Index) >= slots {
			continue
		}
		host = host || p.ProfileID == int64(r.HostProfileID)
		out = append(out, p)
	}
	if !host {
		return nil
	}
	return out
}

// Verify checks each counted player's auth_<n> against their password and
// the host's session challenge; snapshots without a challenge stay unchecked.
func (rl Rules) Verify(ctx context.Context, r snapstats.Round) (snapstats.Verdict, error) {
	if rl.Proofs == nil || r.Challenge == "" {
		return snapstats.Unchecked, nil
	}
	for _, p := range rl.Players(r) {
		proof := p.Keys["auth"]
		if proof == "" {
			return snapstats.Rejected, nil
		}
		valid, err := rl.Proofs.CheckProof(ctx, p.ProfileID, r.Challenge, proof)
		if err != nil {
			return snapstats.Unchecked, err
		}
		if !valid {
			return snapstats.Rejected, nil
		}
	}
	return snapstats.Verified, nil
}

// Add folds the player's score and combo into their bests.
func (rl Rules) Add(old json.RawMessage, r snapstats.Round, pl snapstats.Player) (json.RawMessage, error) {
	page, err := DecodePage(old)
	if err != nil {
		return nil, err
	}
	level := rl.Game.Level(r.Game["mapcrc"])
	if level == 0 {
		return json.Marshal(page)
	}
	score, combo := integer(pl.Keys["score"]), integer(pl.Keys["combo"])
	if name := Name(pl.Keys["player"]); name != "" {
		page.Name = name
	}
	page.Games++
	page.HighScore = max(page.HighScore, score)
	page.HighCombo = max(page.HighCombo, combo)
	key := strconv.Itoa(int(rl.Game.Levels[level-1]))
	b := page.Levels[key]
	if b == nil {
		b = &Best{}
		page.Levels[key] = b
	}
	b.HighScore = max(b.HighScore, score)
	b.HighCombo = max(b.HighCombo, combo)
	if score > b.RecentScore || r.Time.Sub(b.RecentScoreTime) > Recent {
		b.RecentScore, b.RecentScoreTime = score, r.Time
	}
	if combo > b.RecentCombo || r.Time.Sub(b.RecentComboTime) > Recent {
		b.RecentCombo, b.RecentComboTime = combo, r.Time
	}
	return json.Marshal(page)
}

// Refresh changes nothing: recent bests age out on the boards (Rank).
func (Rules) Refresh(json.RawMessage, time.Time) (json.RawMessage, error) { return nil, nil }

// Persist writes the rating at type 2 index 0 and each level's bests at its
// index, as keyed values (docs/games/thps5pc/README.md#stats).
func (rl Rules) Persist(raw json.RawMessage) ([]snapstats.Slot, error) {
	page, err := DecodePage(raw)
	if err != nil {
		return nil, err
	}
	g := rl.Game
	slots := []snapstats.Slot{{Type: storage.PersistPublicRO, Index: 0, Values: []storage.PersistValue{
		{Key: g.RatingKey, Value: []byte(strconv.Itoa(page.Rating))},
	}}}
	for i, l := range g.Levels {
		b := page.Levels[strconv.Itoa(int(l))]
		if b == nil {
			b = &Best{}
		}
		slots = append(slots, snapstats.Slot{Type: storage.PersistPublicRO, Index: i + 1, Values: []storage.PersistValue{
			{Key: g.ScoreKey, Value: []byte(strconv.FormatInt(b.HighScore, 10))},
			{Key: g.ComboKey, Value: []byte(strconv.FormatInt(b.HighCombo, 10))},
		}})
	}
	return slots, nil
}

// Rank rates every profile by where its all-time high score falls in the
// field (upstream's percentile) and builds the gamestats leaderboards.
func (rl Rules) Rank(pages []storage.PlayerProgressPage, now time.Time) (map[int64]int, json.RawMessage, error) {
	type entry struct {
		id   int64
		page *Page
	}
	field := make([]entry, 0, len(pages))
	scores := make([]int64, 0, len(pages))
	for _, pg := range pages {
		page, err := DecodePage(pg.Data)
		if err != nil {
			return nil, nil, err
		}
		field = append(field, entry{pg.ProfileID, page})
		scores = append(scores, page.HighScore)
	}
	slices.Sort(scores)
	ratings := map[int64]int{}
	for _, e := range field {
		ratings[e.id] = rl.rating(scores, e.page.HighScore)
	}

	var scoresAll, combosAll, scoresRecent, combosRecent levels
	for _, l := range rl.Game.Levels {
		key := strconv.Itoa(int(l))
		var at, ac, rs, rc []Entry
		for _, e := range field {
			b := e.page.Levels[key]
			if b == nil {
				continue
			}
			add := func(list *[]Entry, score int64) {
				if score > 0 {
					*list = append(*list, Entry{ProfileID: e.id, Nick: e.page.Name, Score: score, Rating: ratings[e.id]})
				}
			}
			add(&at, b.HighScore)
			add(&ac, b.HighCombo)
			if now.Sub(b.RecentScoreTime) <= Recent {
				add(&rs, b.RecentScore)
			}
			if now.Sub(b.RecentComboTime) <= Recent {
				add(&rc, b.RecentCombo)
			}
		}
		scoresAll = append(scoresAll, level{key, top(at)})
		combosAll = append(combosAll, level{key, top(ac)})
		scoresRecent = append(scoresRecent, level{key, top(rs)})
		combosRecent = append(combosRecent, level{key, top(rc)})
	}
	doc, err := json.Marshal(map[string]levels{
		"high_scores_alltime": scoresAll, "best_combos_alltime": combosAll,
		"high_scores_recent": scoresRecent, "best_combos_recent": combosRecent,
	})
	return ratings, doc, err
}

// rating is upstream's: the best high score rates RatingMax, any other
// (count at or below it + 0.5) / (field size + 1) of it, truncated.
func (rl Rules) rating(sorted []int64, score int64) int {
	atOrBelow, _ := slices.BinarySearch(sorted, score+1)
	higher := len(sorted) - atOrBelow
	if higher == 0 {
		return rl.Game.RatingMax
	}
	pct := (float64(atOrBelow) + 0.5) / float64(higher+atOrBelow+1)
	return int(pct * float64(rl.Game.RatingMax))
}

// Ranked sets the page's rating.
func (Rules) Ranked(raw json.RawMessage, rating int) (json.RawMessage, error) {
	page, err := DecodePage(raw)
	if err != nil || page.Rating == rating {
		return nil, err
	}
	page.Rating = rating
	return json.Marshal(page)
}

// Entry is one line of a level's board (gamestats prints score:rating:nick).
type Entry struct {
	ProfileID int64  `json:"profileid"`
	Nick      string `json:"nick"`
	Score     int64  `json:"score"`
	Rating    int    `json:"rating"`
}

// top orders a board best first, earlier profiles first on ties, and cuts it
// to BoardLimit.
func top(list []Entry) []Entry {
	slices.SortStableFunc(list, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.ProfileID, b.ProfileID))
	})
	if list == nil {
		return []Entry{}
	}
	return list[:min(len(list), BoardLimit)]
}

type level struct {
	key     string
	entries []Entry
}

// levels marshals as an object in level order.
type levels []level

func (ls levels) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, l := range ls {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(l.key)
		v, err := json.Marshal(l.entries)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Name is a snapshot's player name for the boards: "/" back to "\"
// (upstream's), no control characters, at most NameMax bytes.
func Name(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '/':
			return '\\'
		case r < ' ' || r == 0x7f || r == utf8.RuneError:
			return -1
		}
		return r
	}, s)
	for len(s) > NameMax {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// integer reads a snapshot number, kept within the client's 32-bit longs.
func integer(s string) int64 {
	return int64(min(math.Round(snapstats.Number(s)), math.MaxInt32))
}
