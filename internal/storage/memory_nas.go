package storage

import (
	"context"
	"sync"
	"time"
)

type nasProfileKey struct {
	id     int64
	gsbrcd string
}

// memNAS is Memory's nas domain. Users and profiles are not checked against
// the accounts domain, unlike PostgreSQL's foreign keys.
type memNAS struct {
	mu       sync.Mutex
	users    map[int64]NASUser
	profiles map[nasProfileKey]NASProfile
}

func newMemNAS() *memNAS {
	return &memNAS{users: map[int64]NASUser{}, profiles: map[nasProfileKey]NASProfile{}}
}

func (m *memNAS) NASUser(_ context.Context, id int64) (NASUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return NASUser{}, ErrNotFound
	}
	return u, nil
}

func (m *memNAS) CreateNASUser(_ context.Context, u NASUser) (NASUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[u.ID]; ok {
		return NASUser{}, ErrConflict
	}
	u.CreatedAt = time.Now().UTC()
	m.users[u.ID] = u
	return u, nil
}

func (m *memNAS) NASProfile(_ context.Context, id int64, gsbrcd string) (NASProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[nasProfileKey{id, gsbrcd}]
	if !ok {
		return NASProfile{}, ErrNotFound
	}
	return p, nil
}

func (m *memNAS) CreateNASProfile(_ context.Context, p NASProfile) (NASProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[p.NASUserID]; !ok {
		return NASProfile{}, ErrNotFound
	}
	k := nasProfileKey{p.NASUserID, p.GSBrCD}
	if _, ok := m.profiles[k]; ok {
		return NASProfile{}, ErrConflict
	}
	p.CreatedAt = time.Now().UTC()
	m.profiles[k] = p
	return p, nil
}
