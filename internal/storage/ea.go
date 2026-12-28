package storage

import (
	"context"
	"time"
)

// EA links Rei Nation's EA accounts and personas, by their Rei Nation IDs, to
// GameSpy users and profiles. Tables: migrations/0013_ea.sql.
type EA interface {
	// EAUser returns an account's link, or ErrNotFound.
	EAUser(ctx context.Context, accountID int64) (EAUser, error)
	// CreateEAUser stores u (CreatedAt is set here); ErrConflict when the
	// account, user or profile is already linked, ErrNotFound when the
	// GameSpy user or profile is missing.
	CreateEAUser(ctx context.Context, u EAUser) (EAUser, error)
	// EAPersona returns a persona's link, or ErrNotFound.
	EAPersona(ctx context.Context, personaID int64) (EAPersona, error)
	// EAPersonaByProfile returns the persona linked to a profile, or ErrNotFound.
	EAPersonaByProfile(ctx context.Context, profileID int64) (EAPersona, error)
	// CreateEAPersona stores p (CreatedAt is set here); ErrConflict when the
	// persona or profile is already linked, ErrNotFound when the account
	// link or the profile is missing.
	CreateEAPersona(ctx context.Context, p EAPersona) (EAPersona, error)
	// RelinkEAPersona moves a profile's link to another persona of the same
	// account (a persona deleted and made again with the same name);
	// ErrNotFound when the profile has no link, ErrConflict when the persona
	// is linked elsewhere.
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
