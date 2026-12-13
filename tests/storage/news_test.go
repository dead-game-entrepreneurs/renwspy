package storage_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/storage"
)

func TestNews(t *testing.T) {
	for name, s := range feslStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			got, err := s.NewsMessages(ctx, 1135)
			require.NoError(t, err)
			require.Empty(t, got)

			day := func(d int) time.Time { return time.Date(2026, 12, d, 15, 4, 5, 0, time.UTC) }
			old, err := s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(1), Body: " OLD\r\nfirst \n"})
			require.NoError(t, err)
			require.Equal(t, "OLD\nfirst", old.Body, "trimmed, CRLF made LF")
			require.Equal(t, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), old.Published, "kept as a date")
			newer, err := s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(20), Body: "NEW"})
			require.NoError(t, err)
			same, err := s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(20), Body: "SAME DAY"})
			require.NoError(t, err)
			_, err = s.AddNews(ctx, storage.NewsMessage{GameID: 1401, Published: day(5), Body: "OTHER GAME"})
			require.NoError(t, err)

			got, err = s.NewsMessages(ctx, 1135)
			require.NoError(t, err)
			var ids []int64
			for _, m := range got {
				ids = append(ids, m.ID)
			}
			require.Equal(t, []int64{same.ID, newer.ID, old.ID}, ids, "newest date first, then newest ID")

			m, err := s.NewsMessage(ctx, 1135, newer.ID)
			require.NoError(t, err)
			require.Equal(t, "NEW", m.Body)
			_, err = s.NewsMessage(ctx, 1401, newer.ID)
			require.ErrorIs(t, err, storage.ErrNotFound, "another game's ID")

			require.NoError(t, s.DeleteNews(ctx, 1135, newer.ID))
			require.ErrorIs(t, s.DeleteNews(ctx, 1135, newer.ID), storage.ErrNotFound)
			_, err = s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(2), Body: "  \n"})
			require.ErrorIs(t, err, storage.ErrInvalid)
			_, err = s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), Body: "x"})
			require.ErrorIs(t, err, storage.ErrInvalid)
		})
	}
}

// Admin API edits (migration 0010): a locale, and who changed an item when.
func TestNewsUpdate(t *testing.T) {
	for name, s := range feslStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
			cli, err := s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(1), Body: "FROM THE CLI"})
			require.NoError(t, err)
			require.Empty(t, cli.Locale, "every language")
			require.Empty(t, cli.UpdatedBy, "NULL for the CLI")
			require.WithinDuration(t, time.Now(), cli.UpdatedAt, time.Minute)

			fr, err := s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(2), Locale: "french",
				Body: "BONJOUR", UpdatedBy: "editor-one"})
			require.NoError(t, err)
			require.Equal(t, "french", fr.Locale)
			require.Equal(t, "editor-one", fr.UpdatedBy)

			cli.Published, cli.Locale, cli.Body, cli.UpdatedBy = day(3), "german", " HALLO\r\nWelt ", "editor-two"
			got, err := s.UpdateNews(ctx, cli)
			require.NoError(t, err)
			require.Equal(t, day(3), got.Published)
			require.Equal(t, "german", got.Locale)
			require.Equal(t, "HALLO\nWelt", got.Body)
			require.Equal(t, "editor-two", got.UpdatedBy)
			require.Equal(t, cli.ID, got.ID)
			require.False(t, got.UpdatedAt.Before(cli.UpdatedAt))
			read, err := s.NewsMessage(ctx, 1135, cli.ID)
			require.NoError(t, err)
			require.Equal(t, got.Body, read.Body)
			require.Equal(t, "editor-two", read.UpdatedBy)

			got.UpdatedBy = ""
			got, err = s.UpdateNews(ctx, got)
			require.NoError(t, err)
			require.Empty(t, got.UpdatedBy, "a CLI edit clears the admin")

			stale := got
			stale.UpdatedAt = got.UpdatedAt.Add(-time.Second)
			stale.Body = "STALE"
			_, err = s.UpdateNews(ctx, stale)
			require.ErrorIs(t, err, storage.ErrStale, "changed since it was read")
			read, err = s.NewsMessage(ctx, 1135, cli.ID)
			require.NoError(t, err)
			require.Equal(t, got.Body, read.Body, "a stale write stores nothing")

			_, err = s.UpdateNews(ctx, storage.NewsMessage{ID: cli.ID, GameID: 1401, Published: day(3), Body: "x"})
			require.ErrorIs(t, err, storage.ErrNotFound, "another game's ID")
			_, err = s.UpdateNews(ctx, storage.NewsMessage{ID: 9999, GameID: 1135, Published: day(3), Body: "x"})
			require.ErrorIs(t, err, storage.ErrNotFound)
			_, err = s.UpdateNews(ctx, storage.NewsMessage{ID: cli.ID, GameID: 1135, Published: day(3), Body: " "})
			require.ErrorIs(t, err, storage.ErrInvalid)

			actor := strings.Repeat("é", 254)
			wide, err := s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(4), Body: "x", UpdatedBy: actor})
			require.NoError(t, err, "254 characters, 508 bytes")
			require.Equal(t, actor, wide.UpdatedBy)
			_, err = s.AddNews(ctx, storage.NewsMessage{GameID: 1135, Published: day(4), Body: "x", UpdatedBy: actor + "é"})
			require.ErrorIs(t, err, storage.ErrInvalid)
		})
	}
}
