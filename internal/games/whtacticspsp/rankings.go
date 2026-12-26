package whtacticspsp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// Reply limits (server choices); the client asks for 10 and for 0 or 5.
const (
	defaultTop = 10
	maxTop     = 100
	maxAround  = 50
	// flushWait bounds how long a player's own row waits for results just sent.
	flushWait = 2 * time.Second
)

// Store is what the rankings read (storage.Store satisfies it).
type Store interface {
	PlayerProgressPages(ctx context.Context, gameID int, pageKey string) ([]storage.PlayerProgressPage, error)
	ProfileByID(ctx context.Context, id int64) (storage.Profile, error)
}

// Flusher applies a game's completed snapshots before a read
// (snapstats.Processor satisfies it).
type Flusher interface {
	Flush(ctx context.Context, gameID int) error
}

// Rankings serves toplist.asp (the best n players) and proxlist.asp (a
// player and the ab players above and below).
type Rankings struct {
	log   *slog.Logger
	store Store
	flush Flusher
}

// NewRankings returns the handler for both pages; flush may be nil.
func NewRankings(log *slog.Logger, store Store, flush Flusher) *Rankings {
	if log == nil {
		log = slog.Default()
	}
	return &Rankings{log: log, store: store, flush: flush}
}

func (h *Rankings) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var body string
	var err error
	if r.URL.Path == PathNear {
		pid, _ := strconv.ParseInt(q.Get("pid"), 10, 64)
		body, err = h.Near(r.Context(), pid, count(q.Get("ab"), 0, maxAround))
	} else {
		body, err = h.Top(r.Context(), count(q.Get("n"), defaultTop, maxTop))
	}
	if err != nil {
		h.log.Error("squad command rankings failed", "path", r.URL.Path, "err", err.Error())
		http.Error(w, "", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(body))
}

// count reads a non-negative count, def when missing or malformed.
func count(s string, def, limit int) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		n = def
	}
	return min(n, limit)
}

type entry struct {
	pid  int64
	rank int // 0 for a player without matches
	page Page
}

// board lists every player with a counted match, best rating first, then
// more wins, then the lower profile ID.
func (h *Rankings) board(ctx context.Context) ([]entry, error) {
	pages, err := h.store.PlayerProgressPages(ctx, GameID, PageKey)
	if err != nil {
		return nil, err
	}
	var es []entry
	for _, pg := range pages {
		page, err := DecodePage(pg.Data)
		if err != nil || page.Matches == 0 {
			continue
		}
		es = append(es, entry{pid: pg.ProfileID, page: page})
	}
	slices.SortFunc(es, func(a, b entry) int {
		return cmp.Or(cmp.Compare(b.page.Rating, a.page.Rating),
			cmp.Compare(b.page.Totals["wins"], a.page.Totals["wins"]), cmp.Compare(a.pid, b.pid))
	})
	for i := range es {
		es[i].rank = i + 1
	}
	return es, nil
}

// Top is the best n players.
func (h *Rankings) Top(ctx context.Context, n int) (string, error) {
	es, err := h.board(ctx)
	if err != nil {
		return "", err
	}
	return h.rows(ctx, es[:min(n, len(es))]), nil
}

// Near is pid's row with up to around players on each side, after applying
// results just sent; a player without matches gets a starting row alone.
func (h *Rankings) Near(ctx context.Context, pid int64, around int) (string, error) {
	if h.flush != nil {
		fctx, cancel := context.WithTimeout(ctx, flushWait)
		// The client blocks ranked play on an HTTP error, so serve the last totals.
		if err := h.flush.Flush(fctx, GameID); err != nil {
			h.log.Warn("squad command results not applied yet", "profile_id", pid, "err", err.Error())
		}
		cancel()
	}
	es, err := h.board(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(es, func(e entry) bool { return e.pid == pid })
	if i < 0 {
		if _, err := h.store.ProfileByID(ctx, pid); errors.Is(err, storage.ErrNotFound) {
			return "", nil
		} else if err != nil {
			return "", err
		}
		return h.rows(ctx, []entry{{pid: pid, page: Page{Rating: StartRating}}}), nil
	}
	return h.rows(ctx, es[max(0, i-around):min(len(es), i+around+1)]), nil
}

// rows is one "key=value;" line per player, ended by \n alone.
func (h *Rankings) rows(ctx context.Context, es []entry) string {
	var b strings.Builder
	for _, e := range es {
		fmt.Fprintf(&b, "pid=%d;name=%s", e.pid, h.name(ctx, e.pid))
		if e.rank > 0 {
			fmt.Fprintf(&b, ";rank=%d", e.rank)
		}
		fmt.Fprintf(&b, ";sp=%d", e.page.Rating)
		for _, k := range Totals {
			fmt.Fprintf(&b, ";%s=%d", k, e.page.Totals[k])
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// name is the profile's uniquenick without the reply's separators, empty
// when it cannot be read: the client blocks ranked play on an HTTP error.
func (h *Rankings) name(ctx context.Context, pid int64) string {
	p, err := h.store.ProfileByID(ctx, pid)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			h.log.Error("squad command player name not read", "profile_id", pid, "err", err.Error())
		}
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' || r == ';' || r == '=' {
			return -1
		}
		return r
	}, cmp.Or(p.Uniquenick, p.Nick))
}
