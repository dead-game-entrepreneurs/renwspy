package storage

import (
	"context"
	"time"
)

// NAS holds Nintendo Wi-Fi Connection console accounts: the NWC user ID a
// console keeps, its GameSpy user, and one GameSpy profile per game code
// (gsbrcd). Tables: migrations/0012_nas.sql.
type NAS interface {
	// NASUser returns the account with an NWC user ID, or ErrNotFound.
	NASUser(ctx context.Context, id int64) (NASUser, error)
	// CreateNASUser stores u (CreatedAt is set here); ErrConflict when the
	// ID is taken, ErrNotFound when the GameSpy user is missing.
	CreateNASUser(ctx context.Context, u NASUser) (NASUser, error)
	// NASProfile returns the account's profile for a game code, or ErrNotFound.
	NASProfile(ctx context.Context, id int64, gsbrcd string) (NASProfile, error)
	// CreateNASProfile stores p (CreatedAt is set here); ErrConflict when the
	// account already has a profile for the code, ErrNotFound when the
	// account or the GameSpy profile is missing.
	CreateNASProfile(ctx context.Context, p NASProfile) (NASProfile, error)
}

// NASUser is one console's NWC account.
type NASUser struct {
	// ID is the NWC user ID the console stores after acctcreate.
	ID int64
	// UserID is the GameSpy user (users.id) the account signs in as.
	UserID int64
	// PasswordHash is the lowercase hex SHA-256 of the console's NWC
	// password. Never log it.
	PasswordHash string
	CreatedAt    time.Time
}

// NASProfile ties an account and a game code to a GameSpy profile.
type NASProfile struct {
	NASUserID int64
	// GSBrCD is the game's branch code as the console sends it.
	GSBrCD    string
	ProfileID int64
	CreatedAt time.Time
}
