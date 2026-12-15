package smackdn2ps2

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/storage"
)

// Paths are the rankings pages on gamestats.gamespy.com.
const (
	PathTR201 = "/smackdn2ps2/web/TR_201.asp"
	PathTR202 = "/smackdn2ps2/web/TR_202.asp"
	PathTR203 = "/smackdn2ps2/web/TR_203.asp"
)

// Paths lists every rankings page.
var Paths = []string{PathTR201, PathTR202, PathTR203}

// maxRows is the client's request (CNT=100) and list size.
const maxRows = 100

// Store is what the rankings read (storage.Store satisfies it).
type Store interface {
	PlayerProgressPages(ctx context.Context, gameID int, pageKey string) ([]storage.PlayerProgressPage, error)
	ProfileByID(ctx context.Context, id int64) (storage.Profile, error)
}

// Rankings serves TR_201 (boards 1-6), TR_202 (8-11) and TR_203 (12).
type Rankings struct {
	log   *slog.Logger
	store Store
}

// NewRankings returns the rankings pages.
func NewRankings(log *slog.Logger, store Store) *Rankings {
	if log == nil {
		log = slog.Default()
	}
	return &Rankings{log: log, store: store}
}

// board is one ranking: who is listed, by what, and the last row field.
type board struct {
	title    bool // rows carry the title-match record
	eligible func(p *Page) bool
	key      func(p *Page) int
	extra    func(p *Page) int
}

func played(p *Page) bool      { return p.Overall.Matches > 0 }
func playedTitle(p *Page) bool { return p.Title.Matches > 0 }
func winPer(p *Page) int       { return p.Overall.WinPercent() }

// boards by client type (docs/games/smackdn2ps2/README.md#rankings).
var boards = map[int]board{
	1:  {eligible: played, key: func(p *Page) int { return p.Overall.Points }, extra: winPer},
	2:  {eligible: played, key: func(p *Page) int { return p.Overall.Wins }, extra: winPer},
	3:  {eligible: played, key: func(p *Page) int { return p.Overall.Losses }, extra: winPer},
	4:  {eligible: func(p *Page) bool { return p.Overall.Matches >= 20 }, key: winPer, extra: winPer},
	5:  {eligible: played, key: func(p *Page) int { return p.Overall.DQs }, extra: winPer},
	6:  {title: true, eligible: playedTitle, key: func(p *Page) int { return p.Title.Wins }, extra: func(p *Page) int { return p.Title.WinPercent() }},
	8:  {eligible: played, key: func(p *Page) int { return p.Overall.Streak }, extra: func(p *Page) int { return p.Overall.Streak }},
	9:  {eligible: played, key: func(p *Page) int { return p.Overall.Longest }, extra: func(p *Page) int { return p.Overall.Longest }},
	10: {title: true, eligible: playedTitle, key: func(p *Page) int { return p.Defenses }, extra: func(p *Page) int { return p.Defenses }},
	11: {title: true, eligible: playedTitle, key: func(p *Page) int { return p.TotalDefenses }, extra: func(p *Page) int { return p.TotalDefenses }},
	12: {eligible: func(p *Page) bool { return p.Belt != "" }, key: func(p *Page) int { return p.Prestige }},
}

// player is one ranked profile.
type player struct {
	pid  int64
	name string
	page Page
	rank int
}

func (h *Rankings) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	typ := boardType(r.URL.Path, atoi(q.Get("RNO")))
	body, err := h.Body(r.Context(), typ, int64(atoi(q.Get("PID"))), atoi(q.Get("SNO")), atoi(q.Get("CNT")))
	if err != nil {
		h.log.Warn("svr06 rankings failed", "path", r.URL.Path, "type", typ, "err", err.Error())
		body = "ERROR:1\nCHKSUM:0\nLENGTH:0\n"
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(body))
}

// boardType maps a page and its RNO to the client's board type (0: none).
func boardType(path string, rno int) int {
	switch {
	case path == PathTR201 && rno >= 1 && rno <= 6:
		return rno
	case path == PathTR202 && rno >= 1 && rno <= 4:
		return rno + 7
	case path == PathTR203 && rno == 1:
		return 12
	}
	return 0
}

// Body is board typ for profile pid: the envelope, four header lines, the
// requester's row, then up to cnt ranked rows from position sno.
func (h *Rankings) Body(ctx context.Context, typ int, pid int64, sno, cnt int) (string, error) {
	b, ok := boards[typ]
	if !ok {
		return "", errors.New("unknown board")
	}
	pages, err := h.store.PlayerProgressPages(ctx, GameID, PageKey)
	if err != nil {
		return "", err
	}
	var listed []*player
	own := &player{pid: pid}
	for _, pg := range pages {
		page, err := DecodePage(pg.Data)
		if err != nil {
			continue
		}
		pl := &player{pid: pg.ProfileID, page: page}
		if pl.pid == pid {
			own = pl
		}
		if b.eligible(&pl.page) {
			listed = append(listed, pl)
		}
	}
	slices.SortStableFunc(listed, func(x, y *player) int {
		if c := cmp.Compare(b.key(&y.page), b.key(&x.page)); c != 0 {
			return c
		}
		if c := cmp.Compare(y.page.Overall.Wins, x.page.Overall.Wins); c != 0 {
			return c
		}
		return cmp.Compare(x.pid, y.pid)
	})
	// Equal keys share a rank, as the client shows field 1, not the position.
	for i, pl := range listed {
		pl.rank = i + 1
		if i > 0 && b.key(&pl.page) == b.key(&listed[i-1].page) {
			pl.rank = listed[i-1].rank
		}
	}
	sno = max(sno, 0)
	if cnt <= 0 || cnt > maxRows {
		cnt = maxRows
	}
	start := min(sno, len(listed))
	rows := listed[start : start+min(cnt, len(listed)-start)]
	for _, pl := range append([]*player{own}, rows...) {
		pl.name = h.name(ctx, pl.pid)
	}
	var data strings.Builder
	fmt.Fprintf(&data, "%d\n%d\n%d\n%d\n", len(listed), sno, cnt, len(rows))
	data.WriteString(row(typ, b, own))
	for _, pl := range rows {
		data.WriteString(row(typ, b, pl))
	}
	sum := 0
	for _, c := range []byte(data.String()) {
		sum += int(c)
	}
	return fmt.Sprintf("ERROR:0\nCHKSUM:%d\nLENGTH:%d\n%s", sum, data.Len(), data.String()), nil
}

// row is one line: space-separated for boards 1-11, tab-separated for 12.
func row(typ int, b board, pl *player) string {
	p := &pl.page
	if typ == 12 {
		belt := cleanName(p.Belt, true)
		if belt == "" {
			belt = "-"
		}
		return fmt.Sprintf("%d\t%d\t%s\t%s\t%d\n", pl.rank, pl.pid, cleanName(pl.name, true), belt, p.Prestige)
	}
	r := p.Overall
	if b.title {
		r = p.Title
	}
	return fmt.Sprintf("%d %d %s %d %d %d %d %d %d %d\n", pl.rank, pl.pid, cleanName(pl.name, false),
		r.Matches, r.Wins, r.Losses, r.Draws, r.DQs, r.Disconnects, b.extra(p))
}

// name is the profile's uniquenick (the client compares it with its own).
func (h *Rankings) name(ctx context.Context, pid int64) string {
	if pid <= 0 {
		return ""
	}
	prof, err := h.store.ProfileByID(ctx, pid)
	if err != nil {
		return ""
	}
	return cmp.Or(prof.Uniquenick, prof.Nick)
}

// cleanName fits a 32-byte field; space-separated rows take no blanks.
func cleanName(s string, spaces bool) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r < 0x20:
			return -1
		case r == ' ' && !spaces:
			return '_'
		}
		return r
	}, s)
	if len(s) > 31 {
		s = s[:31]
	}
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	if s == "" && !spaces {
		s = "-"
	}
	return s
}
