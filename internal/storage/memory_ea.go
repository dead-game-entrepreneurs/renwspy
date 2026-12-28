package storage

import (
	"context"
	"sync"
	"time"
)

// memEA is Memory's ea domain. Users and profiles are not checked against
// the accounts domain, unlike PostgreSQL's foreign keys.
type memEA struct {
	mu       sync.Mutex
	users    map[int64]EAUser
	personas map[int64]EAPersona
}

func newMemEA() *memEA {
	return &memEA{users: map[int64]EAUser{}, personas: map[int64]EAPersona{}}
}

func (m *memEA) EAUser(_ context.Context, accountID int64) (EAUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[accountID]
	if !ok {
		return EAUser{}, ErrNotFound
	}
	return u, nil
}

func (m *memEA) CreateEAUser(_ context.Context, u EAUser) (EAUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.users {
		if x.AccountID == u.AccountID || x.UserID == u.UserID || x.ProfileID == u.ProfileID {
			return EAUser{}, ErrConflict
		}
	}
	u.CreatedAt = time.Now().UTC()
	m.users[u.AccountID] = u
	return u, nil
}

func (m *memEA) EAPersona(_ context.Context, personaID int64) (EAPersona, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.personas[personaID]
	if !ok {
		return EAPersona{}, ErrNotFound
	}
	return p, nil
}

func (m *memEA) EAPersonaByProfile(_ context.Context, profileID int64) (EAPersona, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.personas {
		if p.ProfileID == profileID {
			return p, nil
		}
	}
	return EAPersona{}, ErrNotFound
}

func (m *memEA) CreateEAPersona(_ context.Context, p EAPersona) (EAPersona, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[p.AccountID]; !ok {
		return EAPersona{}, ErrNotFound
	}
	for _, x := range m.personas {
		if x.PersonaID == p.PersonaID || x.ProfileID == p.ProfileID {
			return EAPersona{}, ErrConflict
		}
	}
	p.CreatedAt = time.Now().UTC()
	m.personas[p.PersonaID] = p
	return p, nil
}

func (m *memEA) RelinkEAPersona(_ context.Context, profileID, personaID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if x, ok := m.personas[personaID]; ok {
		if x.ProfileID == profileID {
			return nil
		}
		return ErrConflict
	}
	for id, p := range m.personas {
		if p.ProfileID == profileID {
			delete(m.personas, id)
			p.PersonaID = personaID
			m.personas[personaID] = p
			return nil
		}
	}
	return ErrNotFound
}
