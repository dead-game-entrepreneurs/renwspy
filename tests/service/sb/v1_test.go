package sb_test

import (
	"bytes"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/sb"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/enctype1"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/enctype2"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/gsmsalg"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

// dialV1 reads the \basic\\secure\ greeting and returns the challenge.
func dialV1(t *testing.T, addr string) (net.Conn, string) {
	t.Helper()
	conn := servicetest.Dial(t, "tcp", addr)
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	require.NoError(t, err)
	greeting := string(buf[:n])
	require.True(t, strings.HasPrefix(greeting, `\basic\\secure\`), greeting)
	chal := strings.TrimPrefix(greeting, `\basic\\secure\`)
	require.Len(t, chal, 6)
	return conn, chal
}

func readAll(t *testing.T, c net.Conn) []byte {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	b, err := io.ReadAll(c)
	require.NoError(t, err)
	return b
}

func login(enctype, validate string) string {
	return `\gamename\gmtest\gamever\1\location\0\enctype\` + enctype + `\validate\` + validate +
		`\final\\queryid\1.1\`
}

func v1Fixture(t *testing.T) *fixture {
	f := start(t, sb.Options{})
	f.add(t, 1, "192.0.2.50:6500", map[string]string{"hostname": "alpha", "numplayers": "2"}, false)
	f.add(t, 2, "192.0.2.51:7000", map[string]string{"hostname": "beta", "numplayers": "0", "mapname": "a\\b"}, false)
	return f
}

func TestV1CompressedList(t *testing.T) {
	f := v1Fixture(t)
	c, chal := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("0", gsmsalg.Response(chal, secret, 0)) + `\list\cmp\gamename\gmtest\final\`))
	require.NoError(t, err)
	assert.Equal(t, "\xc0\x00\x02\x32\x19\x64\xc0\x00\x02\x33\x1b\x58"+`\final\`, string(readAll(t, c)))
}

func TestV1TextListWithFilterInSeparateWrites(t *testing.T) {
	f := v1Fixture(t)
	c, chal := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("0", gsmsalg.Response(chal, secret, 0))))
	require.NoError(t, err)
	time.Sleep(50 * time.Millisecond)
	_, err = c.Write([]byte(`\list\\gamename\gmtest\where\numplayers>0\final\`))
	require.NoError(t, err)
	assert.Equal(t, `\ip\192.0.2.50:6500\final\`, string(readAll(t, c)))
}

// logBuffer is a goroutine-safe sink for a JSON logger.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestV1ListLogsResults(t *testing.T) {
	logs := &logBuffer{}
	f := startLogged(t, sb.Options{}, slog.New(slog.NewJSONHandler(logs, nil)))
	f.add(t, 1, "192.0.2.50:6500", map[string]string{"hostname": "alpha", "numplayers": "2"}, false)
	f.add(t, 2, "192.0.2.51:7000", map[string]string{"hostname": "beta", "numplayers": "0"}, false)
	for _, tc := range []struct{ list, results string }{
		{`\list\cmp\gamename\gmtest\where\numplayers>0\final\`, `"results":1`},
		{`\list\\gamename\gmtest\final\`, `"results":2`},
		{`\list\cmp\gamename\gmtest\where\numplayers>5\final\`, `"results":0`},
	} {
		c, chal := dialV1(t, f.v1)
		_, err := c.Write([]byte(login("0", gsmsalg.Response(chal, secret, 0)) + tc.list))
		require.NoError(t, err)
		readAll(t, c)
		var last string
		for _, l := range strings.Split(logs.String(), "\n") {
			if strings.Contains(l, `"msg":"server list requested"`) {
				last = l
			}
		}
		assert.Contains(t, last, tc.results, tc.list)
	}
	assert.Equal(t, 3, strings.Count(logs.String(), `"msg":"server list requested"`))
}

func TestV1Info2(t *testing.T) {
	f := v1Fixture(t)
	c, chal := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("0", gsmsalg.Response(chal, secret, 0)) + `\list\info2\gamename\gmtest\final\`))
	require.NoError(t, err)
	assert.Equal(t, `\fieldcount\5\ip\backend_id\hostname\numplayers\mapname`+
		`\192.0.2.50:6500\gmtest:1:\alpha\2\`+
		`\192.0.2.51:7000\gmtest:2:\beta\0\a.b\final\`, string(readAll(t, c)))
}

func TestV1Groups(t *testing.T) {
	f := v1Fixture(t)
	c, chal := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("0", gsmsalg.Response(chal, secret, 0)) + `\list\groups\gamename\gmtest\final\`))
	require.NoError(t, err)
	got := string(readAll(t, c))
	assert.True(t, strings.HasPrefix(got,
		`\fieldcount\8\groupid\hostname\numplayers\maxwaiting\numwaiting\numservers\password\other`+
			`\1369\TestGroupRoom\0\100\\0\\`+"\x01test\x014"+`\2\Newbies\0\100\\0\\`+"\x01ranked\x012\x01test\x011"), got)
	assert.True(t, strings.HasSuffix(got, `\final\`))
}

// numwaiting comes from the Waiting hook (peerchat's group rooms in the
// server); Peer SDK lobby screens show it (docs/services/sb.md#groups).
func TestV1GroupsWaiting(t *testing.T) {
	f := v1Fixture(t)
	f.rt.Mu.Lock()
	f.waiting[2] = 3
	f.rt.Mu.Unlock()
	c, chal := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("0", gsmsalg.Response(chal, secret, 0)) + `\list\groups\gamename\gmtest\final\`))
	require.NoError(t, err)
	got := string(readAll(t, c))
	assert.Contains(t, got, `\1369\TestGroupRoom\0\100\\0\\`, "no count, no key")
	assert.Contains(t, got, `\2\Newbies\0\100\3\0\\`)
}

func TestV1Enctype2(t *testing.T) {
	f := v1Fixture(t)
	c, chal := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("2", gsmsalg.Response(chal, secret, 2)) + `\list\cmp\gamename\gmtest\final\`))
	require.NoError(t, err)
	got := readAll(t, c)
	require.Greater(t, len(got), 14)
	require.Equal(t, byte(13^0xEC), got[0])
	key := append([]byte(nil), got[1:14]...)
	for i := range len(secret) {
		key[i] ^= secret[i]
	}
	body := got[14:]
	enctype2.New(key).XOR(body)
	assert.Equal(t, "\xc0\x00\x02\x32\x19\x64\xc0\x00\x02\x33\x1b\x58"+`\final\`, string(body))
}

func TestV1Enctype1(t *testing.T) {
	f := v1Fixture(t)
	c, chal := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("1", gsmsalg.Response(chal, secret, 1)) + `\list\\gamename\gmtest\final\`))
	require.NoError(t, err)
	got := readAll(t, c)
	plain, err := enctype1.Decode(chal, got)
	require.NoError(t, err)
	assert.Equal(t, `\ip\192.0.2.50:6500\ip\192.0.2.51:7000\final\`, string(plain))
}

func TestV1Errors(t *testing.T) {
	f := v1Fixture(t)
	c, _ := dialV1(t, f.v1)
	_, err := c.Write([]byte(login("0", "wrong")))
	require.NoError(t, err)
	assert.Equal(t, `\fatal\1\error\Validation error`, string(readAll(t, c)))

	c, _ = dialV1(t, f.v1)
	_, err = c.Write([]byte(`\list\cmp\gamename\gmtest\final\`))
	require.NoError(t, err)
	assert.Equal(t, `\fatal\1\error\No source gamename registered`, string(readAll(t, c)))

	c, _ = dialV1(t, f.v1)
	_, err = c.Write([]byte(`\gamename\nosuchgame\validate\x\final\`))
	require.NoError(t, err)
	assert.Equal(t, `\fatal\1\error\Invalid source gamename`, string(readAll(t, c)))
}
