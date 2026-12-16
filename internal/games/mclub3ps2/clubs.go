package mclub3ps2

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// Member statuses (CLAN_NONE ... CLAN_OWNER, read from client code).
const (
	StatusNone    = 0
	StatusPledge  = 1
	StatusInvited = 2
	StatusMember  = 3
	StatusOfficer = 4
	StatusOwner   = 5
)

// Club events (clanquery.asp ?event=) and tasks (the persist "task" value).
const (
	EventMyClub  = 0 // ?pid: the requester's club
	EventRoster  = 2 // ?clanid: a club's members
	EventTask    = 5 // ?pid: run the task the requester just wrote
	TaskCreate   = 3
	TaskInfo     = 4 // motto and URL: written, never sent as a task
	TaskJoin     = 6
	TaskDelete   = 7
	TaskRemove   = 8
	TaskSetLevel = 9
)

// Task results the client tells apart; any other non-zero is a generic error.
const (
	ResultOK        = 0
	ResultError     = 1
	ResultNameTaken = 4
	ResultFull      = 5
)

// Client limits: 300 members (0x36ecb0), 0x36-byte name, motto and URL,
// 0x20-byte nicks.
const (
	MaxMembers = 300
	textSize   = 0x36
	nameSize   = 0x20
)

// TaskSlot is where the client writes club tasks: its public read-write
// persist slot 0 (SetPersistDataValues, type 3).
func TaskSlot(pid int64) storage.PersistKey {
	return storage.PersistKey{ProfileID: int(pid), GameID: GameID, Type: 3, Index: 0}
}

// taskKeys are the keys a task carries.
var taskKeys = []string{"clan", "clanmotto", "clanname", "clanuniq", "clanurl", "newstatus", "sponsor", "targetpid", "task", "version"}

// ClubStore is what the clubs read (storage.Store satisfies it).
type ClubStore interface {
	storage.Clubs
	PersistValues(ctx context.Context, k storage.PersistKey, keys []string, since time.Time) ([]storage.PersistValue, error)
	ProfileByID(ctx context.Context, id int64) (storage.Profile, error)
}

// Clubs serves clanquery.asp.
type Clubs struct {
	log   *slog.Logger
	store ClubStore
	// mu serializes tasks and club-info refreshes, from reading their inputs
	// to writing their results, so neither acts on a stale read.
	mu sync.Mutex
}

// NewClubs returns the page.
func NewClubs(log *slog.Logger, store ClubStore) *Clubs {
	if log == nil {
		log = slog.Default()
	}
	return &Clubs{log: log, store: store}
}

func (h *Clubs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	num := func(k string) int64 { n, _ := strconv.ParseInt(q.Get(k), 10, 64); return n }
	event := num("event")
	var body string
	var err error
	switch event {
	case EventMyClub:
		body, err = h.MyClub(r.Context(), num("pid"))
	case EventRoster:
		body, err = h.Roster(r.Context(), num("clanid"))
	case EventTask:
		body, err = h.Task(r.Context(), num("pid"))
	default:
		body = fmt.Sprintf("C 0 %d %d\n", event, ResultError)
	}
	if err != nil {
		h.log.Error("mc3 club query failed", "event", event, "query", r.URL.RawQuery, "err", err.Error())
		body = "C 0 -1\n" // the client ignores it
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(body))
}

// MyClub answers event 0: C 0 0 id "owner" status "name" sponsor tag members
// "motto" "url", or C 0 0 -1 for no club.
func (h *Clubs) MyClub(ctx context.Context, pid int64) (string, error) {
	m, err := h.store.ClubMember(ctx, GameID, pid)
	if errors.Is(err, storage.ErrNotFound) {
		return "C 0 0 -1\n", nil
	}
	if err != nil {
		return "", err
	}
	c, members, err := h.club(ctx, m.ClubID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("C 0 0 %d %s %d %s %d %d %d %s %s\n", c.ID, quoted(nick(ctx, h.store, c.ID), nameSize), m.Status,
		quoted(c.Name, textSize), m.Sponsor, c.Tag, len(members), quoted(c.Motto, textSize), quoted(c.URL, textSize)), nil
}

// Roster answers event 2: C 0 2, then {pid "nick" status "" sponsor} per
// member and "motto" "url"; an unknown club lists nobody.
func (h *Clubs) Roster(ctx context.Context, id int64) (string, error) {
	c, members, err := h.club(ctx, id)
	if errors.Is(err, storage.ErrNotFound) {
		return "C 0 2\n", nil
	}
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("C 0 2")
	for _, m := range members {
		fmt.Fprintf(&b, " {%d %s %d \"\" %d}", m.ProfileID, quoted(nick(ctx, h.store, m.ProfileID), nameSize), m.Status, m.Sponsor)
	}
	fmt.Fprintf(&b, " %s %s\n", quoted(c.Motto, textSize), quoted(c.URL, textSize))
	return b.String(), nil
}

// club returns a club with its members, after taking up any motto and URL an
// officer wrote since (task 4 is only a persist write).
func (h *Clubs) club(ctx context.Context, id int64) (storage.Club, []storage.ClubMember, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, err := h.store.Club(ctx, GameID, id)
	if err != nil {
		return storage.Club{}, nil, err
	}
	members, err := h.store.ClubMembers(ctx, GameID, id)
	if err != nil {
		return storage.Club{}, nil, err
	}
	motto, url := c.Motto, c.URL
	var at time.Time
	for _, m := range members {
		if m.Status < StatusOfficer {
			continue
		}
		// Only what this officer wrote since joining and since the last change.
		since := c.InfoUpdated
		if m.Joined.After(since) {
			since = m.Joined
		}
		vals, err := h.store.PersistValues(ctx, TaskSlot(m.ProfileID), []string{"clanmotto", "clanurl"},
			since.Truncate(time.Second))
		if err != nil {
			return storage.Club{}, nil, err
		}
		var latest time.Time
		for _, v := range vals {
			if v.Modified.After(latest) {
				latest = v.Modified
			}
		}
		if len(vals) == 0 || !latest.After(at) {
			continue
		}
		at, motto, url = latest, c.Motto, c.URL
		for _, v := range vals {
			switch v.Key {
			case "clanmotto":
				motto = strings.TrimSpace(cstring(v.Value))
			case "clanurl":
				url = strings.TrimSpace(cstring(v.Value))
			}
		}
	}
	if !at.IsZero() && (motto != c.Motto || url != c.URL) {
		if err := h.store.SetClubInfo(ctx, GameID, id, motto, url, at); err != nil && !errors.Is(err, storage.ErrInvalid) {
			return storage.Club{}, nil, err
		}
		if c, err = h.store.Club(ctx, GameID, id); err != nil {
			return storage.Club{}, nil, err
		}
		h.log.Info("mc3 club info updated", "club_id", id, "club", c.Name)
	}
	return c, members, nil
}

// cstring is a persist value up to its first NUL.
func cstring(b []byte) string {
	s, _, _ := strings.Cut(string(b), "\x00")
	return s
}

// Task answers event 5: it runs the task in pid's slot once and replies
// C 0 task result; the same request again gets the same answer.
func (h *Clubs) Task(ctx context.Context, pid int64) (string, error) {
	if pid <= 0 {
		return "C 0 -1\n", nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	vals, err := h.store.PersistValues(ctx, TaskSlot(pid), taskKeys, time.Time{})
	if err != nil {
		return "", err
	}
	t := map[string]string{}
	var at time.Time
	var req strings.Builder
	for _, v := range vals {
		t[v.Key] = cstring(v.Value)
		fmt.Fprintf(&req, "\\%s\\%s", v.Key, t[v.Key])
		if v.Key == "task" {
			at = v.Modified
		}
	}
	task, err := strconv.Atoi(t["task"])
	if err != nil {
		return "C 0 -1\n", nil
	}
	prev, err := h.store.ClubTask(ctx, GameID, pid)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return "", err
	}
	if err == nil && prev.Modified.Equal(at) && prev.Request == req.String() {
		return fmt.Sprintf("C 0 %d %d\n", task, prev.Result), nil
	}
	result, err := h.run(ctx, pid, task, t)
	if err != nil {
		return "", err
	}
	if err := h.store.SetClubTask(ctx, storage.ClubTask{GameID: GameID, ProfileID: pid, Modified: at,
		Request: req.String(), Result: result}); err != nil {
		return "", err
	}
	return fmt.Sprintf("C 0 %d %d\n", task, result), nil
}

// run applies one task for pid (docs/games/mclub3ps2/README.md#clubs).
func (h *Clubs) run(ctx context.Context, pid int64, task int, t map[string]string) (int, error) {
	id := func(k string) int64 { n, _ := strconv.ParseInt(t[k], 10, 64); return n }
	self, err := h.store.ClubMember(ctx, GameID, pid)
	inClub := err == nil
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return 0, err
	}
	log := h.log.With("profile_id", pid, "task", task)
	switch task {
	case TaskCreate:
		if inClub {
			// A retry after the result was lost: this club is the one asked for.
			c, err := h.store.Club(ctx, GameID, self.ClubID)
			if err != nil && !errors.Is(err, storage.ErrNotFound) {
				return 0, err
			}
			if err == nil && c.ID == pid && self.Status == StatusOwner &&
				strings.EqualFold(c.Name, strings.TrimSpace(t["clanname"])) {
				return ResultOK, nil
			}
			return ResultError, nil
		}
		tag, _ := strconv.ParseInt(t["clanuniq"], 10, 32)
		c, err := h.store.CreateClub(ctx, storage.Club{GameID: GameID, ID: pid, Name: t["clanname"], Tag: int32(tag),
			Motto: t["clanmotto"], URL: t["clanurl"]}, StatusOwner)
		switch {
		case errors.Is(err, storage.ErrConflict):
			return ResultNameTaken, nil
		case errors.Is(err, storage.ErrInvalid):
			return ResultError, nil
		case err != nil:
			return 0, err
		}
		log.Info("mc3 club created", "club_id", c.ID, "club", c.Name)
		return ResultOK, nil

	case TaskJoin:
		club, sponsor := id("clan"), id("sponsor")
		if inClub && self.ClubID == club {
			return ResultOK, nil
		}
		if inClub {
			return ResultError, nil
		}
		sp, err := h.store.ClubMember(ctx, GameID, sponsor)
		if errors.Is(err, storage.ErrNotFound) || (err == nil && (sp.ClubID != club || sp.Status < StatusMember)) {
			return ResultError, nil
		}
		if err != nil {
			return 0, err
		}
		members, err := h.store.ClubMembers(ctx, GameID, club)
		if err != nil {
			return 0, err
		}
		if len(members) >= MaxMembers {
			return ResultFull, nil
		}
		status := StatusPledge
		if sp.Status >= StatusOfficer {
			status = StatusMember
		}
		if _, err := h.store.AddClubMember(ctx, storage.ClubMember{GameID: GameID, ProfileID: pid, ClubID: club,
			Status: status, Sponsor: sponsor}); err != nil {
			if errors.Is(err, storage.ErrNotFound) || errors.Is(err, storage.ErrConflict) {
				return ResultError, nil
			}
			return 0, err
		}
		log.Info("mc3 club joined", "club_id", club, "sponsor", sponsor, "status", status)
		return ResultOK, nil

	case TaskDelete:
		if !inClub {
			return ResultOK, nil
		}
		if self.Status != StatusOwner {
			return ResultError, nil
		}
		if err := h.store.DeleteClub(ctx, GameID, self.ClubID); err != nil && !errors.Is(err, storage.ErrNotFound) {
			return 0, err
		}
		log.Info("mc3 club deleted", "club_id", self.ClubID)
		return ResultOK, nil

	case TaskRemove:
		target := id("targetpid")
		if target == pid {
			if !inClub {
				return ResultOK, nil
			}
			if self.Status == StatusOwner {
				return ResultError, nil // the owner deletes the club instead
			}
			return h.remove(ctx, log, pid, self.ClubID)
		}
		other, err := h.store.ClubMember(ctx, GameID, target)
		if errors.Is(err, storage.ErrNotFound) || (err == nil && inClub && other.ClubID != self.ClubID) {
			return ResultOK, nil // already gone
		}
		if err != nil {
			return 0, err
		}
		if !inClub || self.Status < StatusOfficer || self.Status <= other.Status {
			return ResultError, nil
		}
		return h.remove(ctx, log, target, self.ClubID)

	case TaskSetLevel:
		target, level := id("targetpid"), int(id("newstatus"))
		other, err := h.store.ClubMember(ctx, GameID, target)
		if errors.Is(err, storage.ErrNotFound) {
			return ResultError, nil
		}
		if err != nil {
			return 0, err
		}
		allowed := inClub && other.ClubID == self.ClubID && target != pid && other.Status != StatusOwner &&
			slices.Contains([]int{StatusPledge, StatusMember, StatusOfficer}, level) &&
			(self.Status == StatusOwner || (self.Status == StatusOfficer && other.Status < StatusOfficer && level < StatusOfficer))
		if !allowed {
			return ResultError, nil
		}
		if err := h.store.SetClubMemberStatus(ctx, GameID, target, level); err != nil {
			return 0, err
		}
		log.Info("mc3 club member status set", "club_id", self.ClubID, "target_profile_id", target, "status", level)
		return ResultOK, nil
	}
	return ResultError, nil
}

// remove takes pid out of its club.
func (h *Clubs) remove(ctx context.Context, log *slog.Logger, pid, club int64) (int, error) {
	if err := h.store.RemoveClubMember(ctx, GameID, pid); err != nil && !errors.Is(err, storage.ErrNotFound) {
		return 0, err
	}
	log.Info("mc3 club member removed", "club_id", club, "target_profile_id", pid)
	return ResultOK, nil
}
