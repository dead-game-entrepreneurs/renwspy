package storage

import (
	"context"
	"time"
)

// EA links Rei Nation's EA accounts and personas, by their Rei Nation IDs, to
// GameSpy users and profiles (migrations/0013_ea.sql).
type EA interface {
	// EAUser returns an account's link, or ErrNotFound.
	EAUser(ctx context.Context, accountID int64) (EAUser, error)
	// CreateEAUser stores u, setting CreatedAt; ErrConflict when any of its IDs
	// is linked, ErrNotFound when the user or profile row is missing.
	CreateEAUser(ctx context.Context, u EAUser) (EAUser, error)
	// EAPersona returns a persona's link, or ErrNotFound.
	EAPersona(ctx context.Context, personaID int64) (EAPersona, error)
	// EAPersonaByProfile returns the persona linked to a profile, or ErrNotFound.
	EAPersonaByProfile(ctx context.Context, profileID int64) (EAPersona, error)
	// CreateEAPersona stores p, setting CreatedAt; ErrConflict when the persona
	// or profile is linked, ErrNotFound when the account link or profile is missing.
	CreateEAPersona(ctx context.Context, p EAPersona) (EAPersona, error)
	// RelinkEAPersona moves a profile's link to another persona of its account;
	// ErrNotFound when the profile has no link, ErrConflict when the persona has one.
	RelinkEAPersona(ctx context.Context, profileID, personaID int64) error
}

// EAUser ties a Rei Nation account to a GameSpy user and its account profile.
type EAUser struct {
	AccountID int64
	UserID    int64
	ProfileID int64
	CreatedAt time.Time
}

// EAPersona ties a Rei Nation persona to a GameSpy profile of its account's user.
type EAPersona struct {
	PersonaID int64
	AccountID int64
	ProfileID int64
	CreatedAt time.Time
}
