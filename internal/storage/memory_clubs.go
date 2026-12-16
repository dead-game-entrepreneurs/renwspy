package storage

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

// memClubs is Memory's clubs domain. Profiles are not checked against the
// accounts domain, unlike PostgreSQL's foreign key.
type memClubs struct {
	mu      sync.Mutex
	clubs   map[[2]int64]Club
	members map[[2]int64]ClubMember
	tasks   map[[2]int64]ClubTask
}

func newMemClubs() *memClubs {
	return &memClubs{clubs: map[[2]int64]Club{}, members: map[[2]int64]ClubMember{}, tasks: map[[2]int64]ClubTask{}}
}

func clubKey(gameID int, id int64) [2]int64 { return [2]int64{int64(gameID), id} }

// Club returns a game's club.
func (m *memClubs) Club(_ context.Context, gameID int, id int64) (Club, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.clubs[clubKey(gameID, id)]
	if !ok {
		return Club{}, ErrNotFound
	}
	return c, nil
}

// ClubMember returns the profile's membership.
func (m *memClubs) ClubMember(_ context.Context, gameID int, profileID int64) (ClubMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mem, ok := m.members[clubKey(gameID, profileID)]
	if !ok {
		return ClubMember{}, ErrNotFound
	}
	return mem, nil
}

// ClubMembers lists a club's members.
func (m *memClubs) ClubMembers(_ context.Context, gameID int, clubID int64) ([]ClubMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ClubMember
	for _, mem := range m.members {
		if mem.GameID == gameID && mem.ClubID == clubID {
			out = append(out, mem)
		}
	}
	slices.SortFunc(out, func(a, b ClubMember) int {
		if c := cmp.Compare(b.Status, a.Status); c != 0 {
			return c
		}
		if c := a.Joined.Compare(b.Joined); c != 0 {
			return c
		}
		return cmp.Compare(a.ProfileID, b.ProfileID)
	})
	return out, nil
}

// CreateClub stores a club and its owner.
func (m *memClubs) CreateClub(_ context.Context, c Club, ownerStatus int) (Club, error) {
	c, err := clubValidate(c)
	if err != nil {
		return Club{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.clubs[clubKey(c.GameID, c.ID)]; ok {
		return Club{}, ErrConflict
	}
	if _, ok := m.members[clubKey(c.GameID, c.ID)]; ok {
		return Club{}, ErrConflict
	}
	for _, o := range m.clubs {
		if o.GameID == c.GameID && strings.EqualFold(o.Name, c.Name) {
			return Club{}, ErrConflict
		}
	}
	now := time.Now().UTC()
	c.Created, c.InfoUpdated = now, now
	m.clubs[clubKey(c.GameID, c.ID)] = c
	m.members[clubKey(c.GameID, c.ID)] = ClubMember{GameID: c.GameID, ProfileID: c.ID, ClubID: c.ID,
		Status: ownerStatus, Sponsor: c.ID, Joined: now}
	return c, nil
}

// SetClubInfo replaces a club's motto and URL.
func (m *memClubs) SetClubInfo(_ context.Context, gameID int, id int64, motto, url string, at time.Time) error {
	motto, okMotto := clubText(motto, clubTextMax)
	url, okURL := clubText(url, clubTextMax)
	if !okMotto || !okURL {
		return ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.clubs[clubKey(gameID, id)]
	if !ok {
		return ErrNotFound
	}
	c.Motto, c.URL, c.InfoUpdated = motto, url, at.UTC()
	m.clubs[clubKey(gameID, id)] = c
	return nil
}

// DeleteClub removes a club and its members.
func (m *memClubs) DeleteClub(_ context.Context, gameID int, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.clubs[clubKey(gameID, id)]; !ok {
		return ErrNotFound
	}
	delete(m.clubs, clubKey(gameID, id))
	for k, mem := range m.members {
		if mem.GameID == gameID && mem.ClubID == id {
			delete(m.members, k)
		}
	}
	return nil
}

// AddClubMember stores a membership.
func (m *memClubs) AddClubMember(_ context.Context, mem ClubMember) (ClubMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.clubs[clubKey(mem.GameID, mem.ClubID)]; !ok {
		return ClubMember{}, ErrNotFound
	}
	if _, ok := m.members[clubKey(mem.GameID, mem.ProfileID)]; ok {
		return ClubMember{}, ErrConflict
	}
	mem.Joined = time.Now().UTC()
	m.members[clubKey(mem.GameID, mem.ProfileID)] = mem
	return mem, nil
}

// SetClubMemberStatus changes a member's status.
func (m *memClubs) SetClubMemberStatus(_ context.Context, gameID int, profileID int64, status int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	mem, ok := m.members[clubKey(gameID, profileID)]
	if !ok {
		return ErrNotFound
	}
	mem.Status = status
	m.members[clubKey(gameID, profileID)] = mem
	return nil
}

// RemoveClubMember removes a membership.
func (m *memClubs) RemoveClubMember(_ context.Context, gameID int, profileID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.members[clubKey(gameID, profileID)]; !ok {
		return ErrNotFound
	}
	delete(m.members, clubKey(gameID, profileID))
	return nil
}

// ClubTask returns the last handled request.
func (m *memClubs) ClubTask(_ context.Context, gameID int, profileID int64) (ClubTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[clubKey(gameID, profileID)]
	if !ok {
		return ClubTask{}, ErrNotFound
	}
	return t, nil
}

// SetClubTask records the last handled request.
func (m *memClubs) SetClubTask(_ context.Context, t ClubTask) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t.Modified = t.Modified.UTC()
	m.tasks[clubKey(t.GameID, t.ProfileID)] = t
	return nil
}
