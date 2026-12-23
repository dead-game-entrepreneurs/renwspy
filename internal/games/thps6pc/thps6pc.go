// Package thps6pc is Tony Hawk's Underground 2 (PC): the message of the day
// the game must download before it goes online (docs/games/thps6pc/README.md).
package thps6pc

import (
	"context"
	"encoding/binary"
	"hash/crc32"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/dead-game-entrepreneurs/renwspy/internal/admin/news"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// GameID is thps6pc in the catalog.
const GameID = 1003

// Paths are the files served on web.MOTDHosts: the game's motd.dat and its
// testmotd.dat (picked by a debug flag).
var Paths = []string{"/motd.dat", "/testmotd.dat"}

// Welcome is the message when none is stored.
const Welcome = "Welcome back to THUG 2 online, revived by renwspy."

// MaxText is how many characters of a message are served.
const MaxText = 500

// NewsModule is the message of the day for the admin API: the newest post.
var NewsModule = news.Module{Descriptor: news.Descriptor{
	Kind:  news.KindPosts,
	Body:  news.Body{Max: MaxText, Charset: news.CharsetASCII},
	Shown: 1,
	Help:  "The newest post is THUG 2's message of the day, shown when a player goes online. One line of plain text.",
}}

// NewsFeatures is the game's message of the day for the admin API.
func NewsFeatures(store news.Store) map[int]*news.Posts {
	return map[int]*news.Posts{GameID: {Module: NewsModule, GameID: GameID, Store: store}}
}

var table = crc32.MakeTable(crc32.IEEE)

// Checksum is the game's file checksum (0x401b30): CRC-32 from 0xffffffff
// without the final XOR, over bytes lower-cased with '/' read as '\'.
func Checksum(b []byte) uint32 {
	if len(b) == 0 {
		return 0
	}
	crc := uint32(0xffffffff)
	for _, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		} else if c == '/' {
			c = '\\'
		}
		crc = table[byte(crc)^c] ^ crc>>8
	}
	return crc
}

// File is motd.dat holding text: [checksum][length] and the text, NUL ended
// and padded to 4 bytes (an empty lobby blob), all XORed with 0x6d.
func File(text string) []byte {
	body := append([]byte(text), 0)
	body = append(body, make([]byte, (4-len(body)%4)%4)...)
	out := binary.LittleEndian.AppendUint32(nil, Checksum(body))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(body)))
	out = append(out, body...)
	for i := range out {
		out[i] ^= 0x6d
	}
	return out
}

// Text is what the game can show of body: printable ASCII, at most MaxText.
func Text(body string) string {
	var b strings.Builder
	for _, r := range strings.Join(strings.Fields(body), " ") {
		if b.Len() == MaxText {
			break
		}
		if r < 0x20 || r > 0x7e {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// NewsStore is where messages are kept (storage.News satisfies it).
type NewsStore interface {
	NewsMessages(ctx context.Context, gameID int) ([]storage.NewsMessage, error)
}

// MOTD serves motd.dat from the newest stored message, or Welcome.
type MOTD struct {
	log   *slog.Logger
	store NewsStore
}

// NewMOTD returns the handler.
func NewMOTD(log *slog.Logger, store NewsStore) *MOTD {
	if log == nil {
		log = slog.Default()
	}
	return &MOTD{log: log, store: store}
}

// Message is the text served now; a storage error serves Welcome, since
// without a valid file the game cannot go online.
func (m *MOTD) Message(ctx context.Context) string {
	if m.store == nil {
		return Welcome
	}
	msgs, err := m.store.NewsMessages(ctx, GameID)
	if err != nil {
		m.log.Warn("thug2 motd from store failed; serving the welcome", "reason", err.Error())
		return Welcome
	}
	if len(msgs) == 0 {
		return Welcome
	}
	if t := Text(msgs[0].Body); t != "" {
		return t
	}
	return Welcome
}

func (m *MOTD) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !slices.Contains(Paths, r.URL.Path) {
		http.NotFound(w, r)
		return
	}
	body := File(m.Message(r.Context()))
	m.log.Debug("thug2 motd served", "path", r.URL.Path, "bytes", len(body))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Write(body)
}
