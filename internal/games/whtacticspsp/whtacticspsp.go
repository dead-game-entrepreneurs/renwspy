// Package whtacticspsp is Warhammer 40,000: Squad Command (PSP): player
// totals from gstats snapshots, the ranking pages and the settings slot
// (docs/games/whtacticspsp/README.md).
package whtacticspsp

import "github.com/dead-game-entrepreneurs/renwspy/internal/storage"

// GameID is whtacticspsp in the catalog.
const GameID = 1506

// Pages on gamestats.gamespy.com, read from the client.
const (
	PathTop  = "/whtacticspsp/toplist.asp"
	PathNear = "/whtacticspsp/proxlist.asp"
)

// settings is the slot the client reads its match settings from: profile 1,
// public read-only, index 0.
var settings = storage.PersistKey{ProfileID: 1, GameID: GameID, Type: storage.PersistPublicRO, Index: 0}

// SettingsSlot reports the settings slot. An empty reply makes the client
// load its own defaults; a failed one leaves them unset.
func SettingsSlot(k storage.PersistKey) bool { return k == settings }
