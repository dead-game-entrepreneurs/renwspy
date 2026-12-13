package storage

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// News holds operator-written messages games fetch, such as announcements
// and MOTDs, per game. Tables: migrations/0008_news.sql, 0010_news_admin.sql.
type News interface {
	// NewsMessages lists a game's messages, newest Published first (then
	// newest ID).
	NewsMessages(ctx context.Context, gameID int) ([]NewsMessage, error)
	// NewsMessage returns one of a game's messages, or ErrNotFound.
	NewsMessage(ctx context.Context, gameID int, id int64) (NewsMessage, error)
	// AddNews stores m (ID, Created and UpdatedAt are set here); ErrInvalid
	// for an empty body or a Published date before 2000.
	AddNews(ctx context.Context, m NewsMessage) (NewsMessage, error)
	// UpdateNews replaces the Published, Locale, Body and UpdatedBy of the
	// game's message m.ID and sets UpdatedAt; ErrNotFound or ErrInvalid. A
	// non-zero m.UpdatedAt must match the stored one, else ErrStale.
	UpdateNews(ctx context.Context, m NewsMessage) (NewsMessage, error)
	// DeleteNews removes one of a game's messages, or ErrNotFound.
	DeleteNews(ctx context.Context, gameID int, id int64) error
}

// NewsMessage is one message. Published is a date (UTC midnight): games show
// dates, not times.
type NewsMessage struct {
	ID        int64
	GameID    int
	Published time.Time
	// Locale is the language the message is for, as the game module names
	// it; "" is every language without messages of its own.
	Locale    string
	Body      string
	Created   time.Time
	UpdatedAt time.Time
	// UpdatedBy is the admin who last changed it; "" for reopenedspy-news.
	UpdatedBy string
}

// newsValidate normalizes m for storage.
func newsValidate(m NewsMessage) (NewsMessage, error) {
	m.Body = strings.TrimSpace(strings.ReplaceAll(m.Body, "\r\n", "\n"))
	m.Locale = strings.TrimSpace(m.Locale)
	m.UpdatedBy = strings.TrimSpace(m.UpdatedBy)
	y, mo, d := m.Published.UTC().Date()
	m.Published = time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
	if m.Body == "" || y < 2000 || y > 9999 || m.GameID < 0 || len(m.Locale) > 64 || utf8.RuneCountInString(m.UpdatedBy) > 254 {
		return NewsMessage{}, ErrInvalid
	}
	return m, nil
}
