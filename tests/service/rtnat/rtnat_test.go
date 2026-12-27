package rtnat_test

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/rtnat"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

func setup(t *testing.T) net.Conn {
	rt := servicetest.Runtime(t, "rtnat", nil)
	svc := rtnat.New(rt)
	server := servicetest.ServeUDP(t, rt, svc.Name(), svc.Handle)
	return servicetest.Dial(t, "udp", server.LocalAddr().String())
}

func read(t *testing.T, c net.Conn) []byte {
	t.Helper()
	buf := make([]byte, 64)
	require.NoError(t, c.SetReadDeadline(time.Now().Add(2*time.Second)))
	n, err := c.Read(buf)
	require.NoError(t, err)
	return buf[:n]
}

// want is the sender's address as the client parses it.
func want(c net.Conn) []byte {
	local := c.LocalAddr().(*net.UDPAddr)
	return binary.BigEndian.AppendUint16(append([]byte{}, local.IP.To4()...), uint16(local.Port))
}

func TestLookupReturnsSenderAddress(t *testing.T) {
	c := setup(t)
	// Only the third byte is set by the client; the others are stack leftovers.
	for _, req := range [][]byte{{0, 0, 0xe4, 0}, {0xc0, 0xe6, 0xe4, 0x08}, {0, 0, 0xe4, 0xd4}} {
		_, err := c.Write(req)
		require.NoError(t, err)
		require.Equal(t, want(c), read(t, c))
	}
}

func TestOtherDatagramsGetNoReply(t *testing.T) {
	c := setup(t)
	for _, req := range [][]byte{{0, 0, 0, 0xd4}, {0, 0, 0xe4}, {0, 0, 0xe4, 0, 0}, {0, 0, 0, 0}} {
		_, err := c.Write(req)
		require.NoError(t, err)
	}
	_, err := c.Write([]byte{0, 0, 0xe4, 0})
	require.NoError(t, err)
	require.Equal(t, want(c), read(t, c))
	require.NoError(t, c.SetReadDeadline(time.Now().Add(200*time.Millisecond)))
	_, err = c.Read(make([]byte, 64))
	require.Error(t, err, "only the lookup is answered")
}
