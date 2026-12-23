package thps6pc_test

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/games/thps6pc"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// gameChecksum is the client's 0x401b30, bit by bit.
func gameChecksum(b []byte) uint32 {
	if len(b) == 0 {
		return 0
	}
	crc := uint32(0xffffffff)
	for _, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 0x20
		}
		if c == '/' {
			c = '\\'
		}
		crc ^= uint32(c)
		for range 8 {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xedb88320
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// parse reads a download as the completion callback does (0x545490): into
// a zeroed 0x6400-byte buffer, XOR 0x6d, then [crc][length], text, blob.
func parse(t *testing.T, file []byte) (text string, blob int, ok bool) {
	t.Helper()
	require.LessOrEqual(t, len(file), 0x6400, "fits the game's buffer")
	buf := make([]byte, 0x6400)
	copy(buf, file)
	for i := range file {
		buf[i] ^= 0x6d
	}
	crc, n := binary.LittleEndian.Uint32(buf), int32(binary.LittleEndian.Uint32(buf[4:]))
	if n < 0 || int(n) > len(buf)-8 || crc != gameChecksum(buf[8:8+n]) {
		return "", 0, false
	}
	end := 8 + strings.IndexByte(string(buf[8:]), 0)
	return string(buf[8:end]), int(n) - (end-8+4)&^3, true
}

func serve(store thps6pc.NewsStore) http.Handler {
	aliases, _ := web.ParseDomainAliases(web.DefaultDomainAliases)
	routes := web.DefaultRoutes(web.Handlers{Extra: []web.Route{{Name: "thps6pc-motd", Hosts: web.MOTDHosts,
		Prefixes: thps6pc.Paths, Handler: thps6pc.NewMOTD(nil, store)}}})
	return web.NewMux(nil, routes...).Alias(aliases...)
}

func get(h http.Handler, method, url string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, nil)
	req.Header.Set("User-Agent", "GameSpyHTTP/1.0")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMOTDWelcome(t *testing.T) {
	h := serve(storage.NewMemory())
	for _, url := range []string{
		"http://motd.renwspy.com/motd.dat",
		"http://motd.gamespy.com/motd.dat",
		"http://motd.renwspy.com/testmotd.dat",
	} {
		rec := get(h, http.MethodGet, url)
		require.Equal(t, http.StatusOK, rec.Code, url)
		text, blob, ok := parse(t, rec.Body.Bytes())
		require.True(t, ok, "checksum and length accepted: "+url)
		require.Equal(t, thps6pc.Welcome, text)
		require.Zero(t, blob, "empty blob: no lobby_num to match")
	}
	rec := get(h, http.MethodHead, "http://motd.renwspy.com/motd.dat")
	require.Equal(t, http.StatusOK, rec.Code)
	for _, url := range []string{
		"http://motd.renwspy.com/motd.dat.bak",
		"http://motd.renwspy.com/MOTD.DAT",
		"http://www.renwspy.com/motd.dat",
	} {
		require.Equal(t, http.StatusNotFound, get(h, http.MethodGet, url).Code, url)
	}
	require.Equal(t, http.StatusNotFound, get(h, http.MethodPost, "http://motd.renwspy.com/motd.dat").Code)
}

func TestMOTDFromTheStore(t *testing.T) {
	ctx := context.Background()
	store := storage.NewMemory()
	add := func(game, day int, body string) {
		_, err := store.AddNews(ctx, storage.NewsMessage{GameID: game, Published: time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC), Body: body})
		require.NoError(t, err)
	}
	add(thps6pc.GameID, 1, "Old news")
	add(thps6pc.GameID, 20, "Weekend jam:\nBeenox lobby, Saturday.  Café open.")
	add(1135, 25, "Another game's post")
	text, _, ok := parse(t, get(serve(store), http.MethodGet, "http://motd.renwspy.com/motd.dat").Body.Bytes())
	require.True(t, ok)
	require.Equal(t, "Weekend jam: Beenox lobby, Saturday. Caf? open.", text, "newest post, one ASCII line")

	long := strings.Repeat("x", thps6pc.MaxText+20)
	require.Len(t, thps6pc.Text(long), thps6pc.MaxText)
}

// Without a valid file THUG 2 cannot go online, so a store error still
// serves the welcome.
func TestMOTDStoreError(t *testing.T) {
	text, _, ok := parse(t, get(serve(failing{}), http.MethodGet, "http://motd.renwspy.com/motd.dat").Body.Bytes())
	require.True(t, ok)
	require.Equal(t, thps6pc.Welcome, text)
}

// Every text length pads to 4 bytes and leaves an empty blob.
func TestMOTDFileLayout(t *testing.T) {
	for n := range 9 {
		text := strings.Repeat("a", n)
		got, blob, ok := parse(t, thps6pc.File(text))
		require.True(t, ok, n)
		require.Equal(t, text, got)
		require.Zero(t, blob, n)
	}
	require.Equal(t, gameChecksum([]byte("Data/Pre/QB.PRE")), thps6pc.Checksum([]byte("Data/Pre/QB.PRE")))
	require.Zero(t, thps6pc.Checksum(nil))
}

type failing struct{}

func (failing) NewsMessages(context.Context, int) ([]storage.NewsMessage, error) {
	return nil, errors.New("store down")
}
