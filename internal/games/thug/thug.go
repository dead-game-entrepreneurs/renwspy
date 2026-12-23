// Package thug is the stats of Tony Hawk's Underground 1 and 2 on PC: each
// player's best score and combo per level, a rating against the field, and
// the leaderboards of the gamestats files (docs/games/thps5pc/README.md#stats).
package thug

import (
	"strconv"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// Game is one THUG title's stats setup.
type Game struct {
	GameID int
	// RatingMax is the rating of the field's best high score.
	RatingMax int
	// RatingKey, ScoreKey and ComboKey name the keyed persist values the
	// client reads (type 2: index 0 the rating, index n level n's bests).
	RatingKey, ScoreKey, ComboKey string
	// Levels are the client's level checksums in persist index order, from
	// index 1.
	Levels []int32
	// DataLength, when set, is every getpd reply's \length\: the address of
	// an empty string in a client that reads that field as its data pointer.
	DataLength int
}

// The titles, read from their clients (docs/games/thps5pc, docs/games/thps6pc).
var (
	THUG = &Game{
		GameID: 1005, RatingMax: 3000, RatingKey: "Rating", ScoreKey: "HighScore", ComboKey: "HighCombo",
		// nj ny fl sd hi vc sj ru se vn hn sc2 (table at 0x685328).
		Levels: []int32{-154656044, 1920361226, -680391191, -300129329, 966513896, 219087401,
			161763016, -1648921988, -1726262439, 1941864084, -1476443829, -1935473659},
		// Callback 0x4dbae0 takes len as data (docs/games/thps5pc/README.md#crash-after-login).
		DataLength: 0x62e1b8,
	}
	THUG2 = &Game{
		GameID: 1003, RatingMax: 3500, RatingKey: "THUG2Rating", ScoreKey: "THUG2HighScore", ComboKey: "THUG2HighCombo",
		// tr bo ba be au no st se se2 sc ph dj la ca ap (table at 0x67f260).
		Levels: []int32{1435058265, 706189655, -844123056, -893226935, -61328402, -2036148645,
			-206867541, -1726262439, -621173885, 1886975596, -863536089, 203934302,
			1395431902, -726366959, -1942829215},
	}
)

// Games are both titles.
var Games = []*Game{THUG, THUG2}

const (
	// PageKey is the player progress page of a profile's bests.
	PageKey = "thug_stats"
	// MaxTimeLimit is the longest round that counts, in seconds (upstream's).
	MaxTimeLimit = 120
	// Recent is how long a best stays on the monthly boards (upstream's 28 days).
	Recent = 28 * 24 * time.Hour
	// BoardLimit is the length of each level's board (upstream's).
	BoardLimit = 20
	// NameMax keeps names within the client's 40-byte board field.
	NameMax = 32
)

// Defaults answers gstats reads of THUG's keys before any are stored with
// "0", and sets THUG 1's reply lengths (docs/games/thps5pc/README.md#crash-after-login).
type Defaults struct{}

// PersistLength is the title's DataLength, else n.
func (Defaults) PersistLength(k storage.PersistKey, n int) int {
	for _, g := range Games {
		if g.GameID == k.GameID && g.DataLength != 0 {
			return g.DataLength
		}
	}
	return n
}

// PersistDefault is "0" for a title's type 2 rating and level keys.
func (Defaults) PersistDefault(k storage.PersistKey, key string) ([]byte, bool) {
	for _, g := range Games {
		if g.GameID != k.GameID || k.Type != storage.PersistPublicRO || k.Index < 0 || k.Index > len(g.Levels) {
			continue
		}
		if (k.Index == 0 && key == g.RatingKey) || (k.Index > 0 && (key == g.ScoreKey || key == g.ComboKey)) {
			return []byte("0"), true
		}
	}
	return nil, false
}

// Level returns the persist index of a level checksum, 0 for none.
func (g *Game) Level(crc string) int {
	v, err := strconv.ParseInt(crc, 10, 32)
	if err != nil {
		return 0
	}
	for i, l := range g.Levels {
		if l == int32(v) {
			return i + 1
		}
	}
	return 0
}
