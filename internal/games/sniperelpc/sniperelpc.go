// Package sniperelpc is Sniper Elite (PC): each player's best mission scores
// from gstats snapshots and the score.asp and mission.asp leaderboards
// (docs/games/sniperelpc/README.md).
package sniperelpc

// GameID is sniperelpc in the catalog.
const GameID = 952

// Pages on gamestats.gamespy.com, read from the executable.
const (
	PathScore   = "/sniperelpc/score.asp"
	PathMission = "/sniperelpc/mission.asp"
)

// Missions bounds the snapshot's mission number (SNIPE_NUMBER_OF_MISSIONS).
const Missions = 72

// Stats are a mission's reported values in the order mission.asp rows carry
// them, before total; each is sent as <name>_0.
var Stats = []string{
	"twoforone", "threeforone", "fourforone", "silentkill", "covertkill", "2covertkill", "3coverkill",
	"headshot", "moving", "healthlost", "accuracy", "longestshot", "pinpull", "difficulty",
}
