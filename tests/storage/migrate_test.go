package storage_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// A database migrated under the old project name keeps its schema version and
// data: the old migrations table is renamed, not recreated beside it.
func TestMigrateAdoptsReopenedspyTable(t *testing.T) {
	url := os.Getenv("RENWSPY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("RENWSPY_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	require.NoError(t, err)

	pg, err := storage.OpenPostgres(ctx, url)
	require.NoError(t, err)
	u, err := pg.CreateUser(ctx, storage.User{Email: "old@mail", PasswordMD5: "aa"})
	require.NoError(t, err)
	var versions int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM renwspy_migrations`).Scan(&versions))
	pg.Close()
	_, err = pool.Exec(ctx, `ALTER TABLE renwspy_migrations RENAME TO reopenedspy_migrations`)
	require.NoError(t, err)

	pg, err = storage.OpenPostgres(ctx, url)
	require.NoError(t, err, "pending migrations would fail on existing tables")
	t.Cleanup(pg.Close)
	got, err := pg.UserByID(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, "old@mail", got.Email)
	var after int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM renwspy_migrations`).Scan(&after))
	require.Equal(t, versions, after)
	var old *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_regclass('reopenedspy_migrations')::text`).Scan(&old))
	require.Nil(t, old)
}
