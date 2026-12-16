// Package mclub3ps2 is Midnight Club 3: DUB Edition (PS2): custom stats from
// gstats snapshots, the customgamequery.asp leaderboards and the
// clanquery.asp clubs (docs/games/mclub3ps2/README.md).
package mclub3ps2

import (
	"strings"
	"unicode/utf8"
)

// GameID is mclub3ps2 in the catalog.
const GameID = 1025

// Pages on gamestats.gamespy.com, read from the executable.
const (
	PathLeaderboard = "/mclub3ps2/customgamequery.asp"
	PathClubs       = "/mclub3ps2/clanquery.asp"
)

// quoted fits s into a client string field of size bytes (with its NUL):
// the client reads up to the next '"', so quotes and control bytes go.
func quoted(s string, size int) string {
	s = strings.Map(func(r rune) rune {
		if r == '"' || r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if len(s) > size-1 {
		s = s[:size-1]
	}
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return `"` + s + `"`
}
