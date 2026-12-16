package mclub3ps2

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// Leaderboard client limits: the client asks for 20 rows a page; nicks fill
// a 21-byte field (docs/games/mclub3ps2/README.md#leaderboards).
const (
	maxRows  = 100
	nickSize = 0x15
)

// StatsStore is what the leaderboard reads (storage.Store satisfies it).
type StatsStore interface {
	PlayerProgressPages(ctx context.Context, gameID int, pageKey string) ([]storage.PlayerProgressPage, error)
	ProfileByID(ctx context.Context, id int64) (storage.Profile, error)
}

// Leaderboard serves customgamequery.asp: ?pid=P lists P's stats with their
// ranks; ?pid=0&statcode=C&subid=S&sortascending=A&pos=N&rows=R one board.
type Leaderboard struct {
	log   *slog.Logger
	store StatsStore
}

// NewLeaderboard returns the page.
func NewLeaderboard(log *slog.Logger, store StatsStore) *Leaderboard {
	if log == nil {
		log = slog.Default()
	}
	return &Leaderboard{log: log, store: store}
}

func (h *Leaderboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	num := func(k string) int64 { n, _ := strconv.ParseInt(q.Get(k), 10, 64); return n }
	pid := num("pid")
	var body string
	var err error
	if pid > 0 {
		body, err = h.Player(r.Context(), pid)
	} else {
		body, err = h.Board(r.Context(), int32(num("statcode")), int(num("subid")), num("sortascending") != 0,
			int(num("pos")), int(num("rows")))
	}
	if err != nil {
		h.log.Error("mc3 leaderboard failed", "query", r.URL.RawQuery, "err", err.Error())
		body = "0 1\n"
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(body))
}

// entry is one player's value on a board.
type entry struct {
	pid  int64
	stat *Stat
}

// boards groups every positive stat by its "code/subid" board, unsorted, and
// returns each profile's page.
func (h *Leaderboard) boards(ctx context.Context) (map[string][]entry, map[int64]Page, error) {
	pages, err := h.store.PlayerProgressPages(ctx, GameID, PageKey)
	if err != nil {
		return nil, nil, err
	}
	byPID := map[int64]Page{}
	out := map[string][]entry{}
	for _, pg := range pages {
		page, err := DecodePage(pg.Data)
		if err != nil {
			continue
		}
		byPID[pg.ProfileID] = page
		for key, s := range page.Stats {
			if s.Value > 0 {
				out[key] = append(out[key], entry{pid: pg.ProfileID, stat: s})
			}
		}
	}
	return out, byPID, nil
}

// sortBoard orders a board best first; ties keep the lower profile ID first.
func sortBoard(es []entry, asc bool) {
	slices.SortStableFunc(es, func(a, b entry) int {
		c := cmp.Compare(b.stat.Value, a.stat.Value)
		if asc {
			c = -c
		}
		return cmp.Or(c, cmp.Compare(a.pid, b.pid))
	})
}

// ranks numbers a sorted board: equal values share a rank.
func ranks(es []entry) []int {
	out := make([]int, len(es))
	for i := range es {
		out[i] = i + 1
		if i > 0 && es[i].stat.Value == es[i-1].stat.Value {
			out[i] = out[i-1]
		}
	}
	return out
}

// value prints a stat as the client parses it: an integer, or seconds.
func value(s *Stat) (isInt int, text string) {
	if s.Int {
		return 1, strconv.FormatInt(int64(s.Value), 10)
	}
	return 0, strconv.FormatFloat(s.Value, 'f', 6, 64)
}

// Player is "0 1" then one line per stat of pid: code subid isint value rank rank.
func (h *Leaderboard) Player(ctx context.Context, pid int64) (string, error) {
	boards, pages, err := h.boards(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("0 1\n")
	for _, s := range pages[pid].Sorted() {
		if s.Value <= 0 {
			continue
		}
		es := boards[StatKey(s.Code, s.SubID)]
		sortBoard(es, s.Ascending())
		rank := 0
		for i, r := range ranks(es) {
			if es[i].pid == pid {
				rank = r
				break
			}
		}
		isInt, v := value(s)
		fmt.Fprintf(&b, "%d %d %d %s %d %d\n", s.Code, s.SubID, isInt, v, rank, rank)
	}
	return b.String(), nil
}

// Board is "0 0 total" then up to rows lines from pos (0-based):
// code subid isint value rank rank pid "nick".
func (h *Leaderboard) Board(ctx context.Context, code int32, subID int, asc bool, pos, rows int) (string, error) {
	boards, _, err := h.boards(ctx)
	if err != nil {
		return "", err
	}
	es := boards[StatKey(code, subID)]
	sortBoard(es, asc)
	rk := ranks(es)
	if rows <= 0 || rows > maxRows {
		rows = maxRows
	}
	start := min(max(pos, 0), len(es))
	end := min(start+rows, len(es))
	var b strings.Builder
	fmt.Fprintf(&b, "0 0 %d\n", len(es))
	for i := start; i < end; i++ {
		e := es[i]
		isInt, v := value(e.stat)
		fmt.Fprintf(&b, "%d %d %d %s %d %d %d %s\n", e.stat.Code, e.stat.SubID, isInt, v, rk[i], rk[i], e.pid,
			quoted(nick(ctx, h.store, e.pid), nickSize))
	}
	return b.String(), nil
}

// nick is the profile's uniquenick, else its nick.
func nick(ctx context.Context, store interface {
	ProfileByID(ctx context.Context, id int64) (storage.Profile, error)
}, pid int64) string {
	p, err := store.ProfileByID(ctx, pid)
	if err != nil {
		return ""
	}
	return cmp.Or(p.Uniquenick, p.Nick)
}
