package storage

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// Clubs holds games' player clubs (GameSpy "clans"): a profile is in at most
// one club per game. Tables: migrations/0011_clubs.sql.
type Clubs interface {
	// Club returns a game's club, or ErrNotFound.
	Club(ctx context.Context, gameID int, id int64) (Club, error)
	// ClubMember returns the profile's membership in the game, or ErrNotFound.
	ClubMember(ctx context.Context, gameID int, profileID int64) (ClubMember, error)
	// ClubMembers lists a club's members, highest Status first, then oldest.
	ClubMembers(ctx context.Context, gameID int, clubID int64) ([]ClubMember, error)
	// CreateClub stores c with owner as its first member (ownerStatus) and
	// sets Created and InfoUpdated. ErrConflict when the ID or the name
	// (case-insensitive) is taken or owner is in a club; ErrInvalid.
	CreateClub(ctx context.Context, c Club, ownerStatus int) (Club, error)
	// SetClubInfo replaces a club's Motto and URL and sets InfoUpdated to at;
	// ErrNotFound or ErrInvalid.
	SetClubInfo(ctx context.Context, gameID int, id int64, motto, url string, at time.Time) error
	// DeleteClub removes a club and its members, or ErrNotFound.
	DeleteClub(ctx context.Context, gameID int, id int64) error
	// AddClubMember stores m (Joined is set here). ErrConflict when the
	// profile is in a club; ErrNotFound when the club is missing.
	AddClubMember(ctx context.Context, m ClubMember) (ClubMember, error)
	// SetClubMemberStatus changes a member's Status, or ErrNotFound.
	SetClubMemberStatus(ctx context.Context, gameID int, profileID int64, status int) error
	// RemoveClubMember removes the profile from its club, or ErrNotFound.
	RemoveClubMember(ctx context.Context, gameID int, profileID int64) error
	// ClubTask returns the last club request handled for the profile, or
	// ErrNotFound; SetClubTask records it.
	ClubTask(ctx context.Context, gameID int, profileID int64) (ClubTask, error)
	SetClubTask(ctx context.Context, t ClubTask) error
}

// Club is one club. ID is chosen by the game module (MC3: its owner's profile).
type Club struct {
	GameID int
	ID     int64
	Name   string
	// Tag is the club's short name as the game sends it (MC3: four bytes).
	Tag         int32
	Motto, URL  string
	Created     time.Time
	InfoUpdated time.Time
}

// ClubMember is a profile's place in a club. Status values are the game's.
type ClubMember struct {
	GameID    int
	ProfileID int64
	ClubID    int64
	Status    int
	// Sponsor is the member who invited this one (0 for none).
	Sponsor int64
	Joined  time.Time
}

// ClubTask is the last club request a game module handled for a profile:
// when it was made (Modified), its text as the module encodes it, and the
// result it answered.
type ClubTask struct {
	GameID    int
	ProfileID int64
	Modified  time.Time
	Request   string
	Result    int
}

// Club text limits (bytes), wide enough for every game's fields.
const (
	clubNameMax = 64
	clubTextMax = 128
)

// clubText trims s and rejects invalid or long text.
func clubText(s string, limit int) (string, bool) {
	s = strings.TrimSpace(s)
	return s, utf8.ValidString(s) && len(s) <= limit && !strings.ContainsRune(s, 0)
}

// clubValidate normalizes c for storage.
func clubValidate(c Club) (Club, error) {
	var okName, okMotto, okURL bool
	c.Name, okName = clubText(c.Name, clubNameMax)
	c.Motto, okMotto = clubText(c.Motto, clubTextMax)
	c.URL, okURL = clubText(c.URL, clubTextMax)
	if !okName || !okMotto || !okURL || c.Name == "" || c.ID <= 0 || c.GameID < 0 {
		return Club{}, ErrInvalid
	}
	return c, nil
}
