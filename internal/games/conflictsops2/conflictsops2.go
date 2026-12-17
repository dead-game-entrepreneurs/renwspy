// Package conflictsops2 is Conflict: Global Terror / Global Storm (PS2): the
// buddy-request reason its client expects (docs/games/conflictsops2/README.md).
package conflictsops2

import "unicode/utf8"

// Gamename is the game's catalog name, sent in its GP login.
const Gamename = "conflictsops2"

// ReasonPad is the four bytes the client's request callback cuts off.
const ReasonPad = "    "

// MaxReason keeps the copied text inside the client's 0x100-byte buffer.
const MaxReason = 0xff

// RequestReason is reason as a Conflict recipient must receive it: at most
// MaxReason bytes of text followed by ReasonPad.
func RequestReason(reason string) string {
	if len(reason) > MaxReason {
		cut := MaxReason
		for cut > 0 && !utf8.RuneStart(reason[cut]) {
			cut--
		}
		reason = reason[:cut]
	}
	return reason + ReasonPad
}
