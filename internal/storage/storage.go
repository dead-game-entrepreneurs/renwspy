// Package storage holds persistent data. Each domain has its own interface,
// PostgreSQL methods, memory implementation and migration:
//
//	accounts.go  users, profiles, buddy and block lists (0001)
//	persist.go   gstats persistent data and game snapshots (0002)
//	cdkeys.go    CD keys and their profiles (0003)
//	peerchat.go  peerchat usermodes, channel properties, operators (0004)
//	sake.go      web services: SAKE storage, competition (0006)
//	news.go      announcements and MOTDs games fetch (0008)
//	clubs.go     games' player clubs (0011)
//	nas.go       Nintendo Wi-Fi Connection console accounts (0012)
//	ea.go        Rei Nation EA accounts' GameSpy users and profiles (0013)
//
// PostgreSQL is the production store; Memory serves tests and quick runs.
package storage

import (
	"errors"
)

var (
	// ErrNotFound reports a missing record.
	ErrNotFound = errors.New("storage: not found")
	// ErrConflict reports a unique value already in use.
	ErrConflict = errors.New("storage: already in use")
	// ErrInvalid reports fields a domain's validation rejects.
	ErrInvalid = errors.New("storage: invalid fields")
	// ErrStale reports a record changed since the caller read it.
	ErrStale = errors.New("storage: changed since read")
)

// Store is every domain together; services take the narrow interface they need.
type Store interface {
	Accounts
	Persist
	CDKeys
	Peerchat
	Sake
	News
	Clubs
	NAS
	EA
}
