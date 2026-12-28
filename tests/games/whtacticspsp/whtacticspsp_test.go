// Package whtacticspsp_test follows Warhammer 40,000: Squad Command (PSP)
// through the services it uses (docs/games/whtacticspsp/README.md).
package whtacticspsp_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/qr"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/registry"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/sb"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/enctypex"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/gsmsalg"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

// The client's title, its automatch name and the one key it signs both with.
const (
	title     = "whtacticspsp"
	automatch = "whtacticspspam"
	secret    = "KcKyRP"
)

func nts(s ...string) []byte {
	var b []byte
	for _, x := range s {
		b = append(append(b, x...), 0)
	}
	return b
}

// exchange sends a QR2 packet and returns the reply's type and body.
func exchange(t *testing.T, c net.Conn, typ byte, body []byte) (byte, []byte) {
	t.Helper()
	_, err := c.Write(append([]byte{typ, 1, 2, 3, 4}, body...))
	require.NoError(t, err)
	buf := make([]byte, 2048)
	require.NoError(t, c.SetReadDeadline(time.Now().Add(3*time.Second)))
	n, err := c.Read(buf)
	require.NoError(t, err)
	require.Greater(t, n, 6)
	require.Equal(t, []byte{0xfe, 0xfd}, buf[:2])
	return buf[2], buf[7:n]
}

// A player looking for a match reports a server as whtacticspspam and lists
// that name while signing in as whtacticspsp.
func TestAutomatchHostIsListed(t *testing.T) {
	rt := servicetest.Runtime(t, "master", nil)
	reg := registry.New(rt)
	q := qr.New(rt, reg, qr.Deps{}, qr.Options{})
	servers := sb.New(rt, reg, sb.Deps{Messages: q}, sb.Options{})
	qrAddr := servicetest.ServeUDP(t, rt, "qr", q.Handle).LocalAddr().String()
	sbAddr := servicetest.ServeTCP(t, rt, servers.V2())

	host := servicetest.Dial(t, "udp4", qrAddr)
	typ, body := exchange(t, host, 0x03, append(nts("localport", "6500", "gamename", automatch, "statechanged", "3",
		"natneg", "1", "hostname", "host", "gamemode", "openwaiting", "numplayers", "1", "maxplayers", "2", ""), 0, 0))
	require.Equal(t, byte(0x01), typ, "challenged, not refused: %q", body)
	challenge := string(bytes.TrimSuffix(body, []byte{0}))
	typ, _ = exchange(t, host, 0x01, nts(gsmsalg.Response(challenge, secret, 0)))
	require.Equal(t, byte(0x0a), typ, "registered")

	addr := netip.MustParseAddrPort(host.LocalAddr().String())
	endpoint := binary.BigEndian.AppendUint16([]byte{127, 0, 0, 1}, addr.Port())
	b := dial(t, sbAddr)
	assert.Contains(t, b.list(automatch, "maxplayers=2"), string(endpoint))

	// The list names no fields, so the client asks for each host's full keys
	// and drops one without numplayers below maxplayers.
	b.send(append([]byte{1}, endpoint...))
	n := binary.BigEndian.Uint16(b.read(2))
	info := string(b.read(int(n) - 2))
	assert.Contains(t, info, "numplayers\x001\x00")
	assert.Contains(t, info, "maxplayers\x002\x00")

	assert.NotContains(t, dial(t, sbAddr).list(automatch, "maxplayers=4"), string(endpoint), "another room size")
	assert.NotContains(t, dial(t, sbAddr).list(title, "groupid is null"), string(endpoint), "not an ordinary server")
}

// browser is the client's server browser, signed in as whtacticspsp.
type browser struct {
	t      *testing.T
	conn   net.Conn
	cipher enctypex.Cipher
}

func dial(t *testing.T, addr string) *browser {
	return &browser{t: t, conn: servicetest.Dial(t, "tcp", addr)}
}

func (b *browser) send(msg []byte) {
	b.t.Helper()
	_, err := b.conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(msg)+2)), msg...))
	require.NoError(b.t, err)
}

func (b *browser) raw(n int) []byte {
	b.t.Helper()
	require.NoError(b.t, b.conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	buf := make([]byte, n)
	_, err := io.ReadFull(b.conn, buf)
	require.NoError(b.t, err)
	return buf
}

func (b *browser) read(n int) []byte {
	b.t.Helper()
	buf := b.raw(n)
	b.cipher.Decrypt(buf)
	return buf
}

// list requests a game's servers as automatch does (no fields, pushed
// updates) and returns the decrypted reply.
func (b *browser) list(forName, filter string) string {
	b.t.Helper()
	chal := [8]byte{'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H'}
	req := append([]byte{0, 1, 3, 0, 0, 0, 0}, nts(forName, title)...)
	req = append(append(req, chal[:]...), nts(filter, "")...)
	b.send(append(req, 0, 0, 0, 4))
	head := b.raw(1 + 10 + 1 + 25)
	require.Equal(b.t, byte(10^0xEC), head[0], "crypt header, not an error")
	key := enctypex.ListKey(chal, secret, head[12:])
	b.cipher.Init(key[:])
	var out []byte
	for !bytes.HasSuffix(out, []byte{0, 0xff, 0xff, 0xff, 0xff}) {
		out = append(out, b.read(1)...)
	}
	return string(out)
}
