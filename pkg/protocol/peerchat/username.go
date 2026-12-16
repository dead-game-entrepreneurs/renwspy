package peerchat

import (
	"encoding/binary"
	"net/netip"
	"strconv"
)

// mangleKey and mangleDigits are the Peer SDK's IP mangling (SvR 2005
// overlay); see docs/services/peerchat.md#peer-sdk-usernames.
const (
	mangleKey    = 0xc3801dc7
	mangleDigits = "aFl4uOD9sfWq1vGp"
)

// PeerUsername is the username the Peer SDK builds from its public address:
// "X<mangled IPv4>X|<profile ID>".
func PeerUsername(ip netip.Addr, profileID int) string {
	var n uint32
	if ip = ip.Unmap(); ip.Is4() {
		b := ip.As4()
		n = binary.LittleEndian.Uint32(b[:]) // inet_addr read on a little-endian EE
	}
	n ^= mangleKey
	var out [8]byte
	for i := range out {
		out[i] = mangleDigits[n>>(28-4*i)&0xf]
	}
	return "X" + string(out[:]) + "X|" + strconv.Itoa(profileID)
}
