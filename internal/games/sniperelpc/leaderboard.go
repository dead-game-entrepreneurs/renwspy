package sniperelpc

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// Reply limits: the client asks for 20 rows and reads at most 29 bytes a
// field (docs/games/sniperelpc/README.md#leaderboards).
const (
	defaultRows = 20
	maxRows     = 100
	fieldSize   = 29
)

// Reply headers, the first field the client checks.
const (
	HeaderScore   = "SnipeScore"
	HeaderMission = "SnipeMission"
)

// StatsStore is what the leaderboards read (storage.Store satisfies it).
type StatsStore interface {
	PlayerProgressPages(ctx context.Context, gameID int, pageKey string) ([]storage.PlayerProgressPage, error)
	ProfileByID(ctx context.Context, id int64) (storage.Profile, error)
}

// Leaderboard serves score.asp (overall: the sum of mission bests) and
// mission.asp (one mission's bests with their stats).
type Leaderboard struct {
	log   *slog.Logger
	store StatsStore
}

// NewLeaderboard returns the handler for both pages.
func NewLeaderboard(log *slog.Logger, store StatsStore) *Leaderboard {
	if log == nil {
		log = slog.Default()
	}
	return &Leaderboard{log: log, store: store}
}

func (h *Leaderboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	h.log.Debug("sniper elite leaderboard request", "path", r.URL.Path, "query", r.URL.RawQuery)
	var body string
	var err error
	if r.URL.Path == PathMission {
		body, err = h.Mission(r.Context(), q)
	} else {
		body, err = h.Score(r.Context(), q)
	}
	if err != nil {
		h.log.Error("sniper elite leaderboard failed", "path", r.URL.Path, "query", r.URL.RawQuery, "err", err.Error())
		http.Error(w, "", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(body))
}

// entry is one profile on a board.
type entry struct {
	pid, total, set int64
	stats           []int64
}

// board reads every profile's page and lists the entries pick returns,
// best first: highest total, then the earlier, then the lower profile ID.
func (h *Leaderboard) board(ctx context.Context, pick func(Page) (entry, bool)) ([]entry, error) {
	pages, err := h.store.PlayerProgressPages(ctx, GameID, PageKey)
	if err != nil {
		return nil, err
	}
	var es []entry
	for _, pg := range pages {
		page, err := DecodePage(pg.Data)
		if err != nil {
			continue
		}
		if e, ok := pick(page); ok && e.total > 0 {
			e.pid = pg.ProfileID
			es = append(es, e)
		}
	}
	slices.SortFunc(es, func(a, b entry) int {
		return cmp.Or(cmp.Compare(b.total, a.total), cmp.Compare(a.set, b.set), cmp.Compare(a.pid, b.pid))
	})
	return es, nil
}

// window picks the rows a request asks for, as [start, end) of a sorted
// board: pid=P centres on P's row (only it when rows=1), score=S on the
// first total at or below S, and neither (or pid=-1) is the top.
func window(es []entry, q url.Values) (int, int) {
	rows := defaultRows
	if n, err := strconv.Atoi(q.Get("rows")); err == nil && n > 0 {
		rows = min(n, maxRows)
	}
	centre := -1
	if s, err := strconv.ParseInt(q.Get("score"), 10, 64); err == nil && q.Has("score") {
		centre = len(es) - 1
		if i := slices.IndexFunc(es, func(e entry) bool { return e.total <= s }); i >= 0 {
			centre = i
		}
	} else if pid, err := strconv.ParseInt(q.Get("pid"), 10, 64); err == nil && pid > 0 {
		centre = slices.IndexFunc(es, func(e entry) bool { return e.pid == pid })
		if rows == 1 {
			if centre < 0 {
				return 0, 0
			}
			return centre, centre + 1
		}
	}
	start := 0
	if centre >= 0 {
		start = min(max(centre-rows/2, 0), max(len(es)-rows, 0))
	}
	return start, min(start+rows, len(es))
}

// Score is "SnipeScore|" then rank|nick|pid|total| per row.
func (h *Leaderboard) Score(ctx context.Context, q url.Values) (string, error) {
	es, err := h.board(ctx, func(p Page) (entry, bool) {
		total, set := p.Overall()
		return entry{total: total, set: set}, true
	})
	if err != nil {
		return "", err
	}
	return h.reply(ctx, HeaderScore, es, q, false), nil
}

// Mission is "SnipeMission|" then rank|nick|pid|<Stats>|total| per row of
// the mission named by mission=M; an unknown mission has no rows.
func (h *Leaderboard) Mission(ctx context.Context, q url.Values) (string, error) {
	m, err := strconv.Atoi(q.Get("mission"))
	if err != nil || m < 0 || m >= Missions {
		return HeaderMission + "|", nil
	}
	es, err := h.board(ctx, func(p Page) (entry, bool) {
		b := p.Mission(m)
		if b == nil {
			return entry{}, false
		}
		return entry{total: b.Total, set: b.Set, stats: b.Stats}, true
	})
	if err != nil {
		return "", err
	}
	return h.reply(ctx, HeaderMission, es, q, true), nil
}

func (h *Leaderboard) reply(ctx context.Context, header string, es []entry, q url.Values, stats bool) string {
	var b strings.Builder
	b.WriteString(header + "|")
	start, end := window(es, q)
	for i := start; i < end; i++ {
		e := es[i]
		fields := []string{strconv.Itoa(i + 1), h.nick(ctx, e.pid), strconv.FormatInt(e.pid, 10)}
		if stats {
			for j := range Stats {
				var v int64
				if j < len(e.stats) {
					v = e.stats[j]
				}
				fields = append(fields, strconv.FormatInt(v, 10))
			}
		}
		fields = append(fields, strconv.FormatInt(e.total, 10))
		for _, f := range fields {
			b.WriteString(field(f) + "|")
		}
	}
	return b.String()
}

// nick is the profile's uniquenick, else its nick.
func (h *Leaderboard) nick(ctx context.Context, pid int64) string {
	p, err := h.store.ProfileByID(ctx, pid)
	if err != nil {
		return ""
	}
	return cmp.Or(p.Uniquenick, p.Nick)
}

// field fits s into one client field: no separators or control bytes, at
// most fieldSize bytes.
func field(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '|' || r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if len(s) > fieldSize {
		s = s[:fieldSize]
	}
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
