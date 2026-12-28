package storage_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// domainStores returns a memory store and, when RENWSPY_TEST_DATABASE_URL is
// set, a PostgreSQL store migrated from an empty schema.
func domainStores(t *testing.T) map[string]storage.Store {
	out := map[string]storage.Store{"memory": storage.NewMemory()}
	url := os.Getenv("RENWSPY_TEST_DATABASE_URL")
	if url == "" {
		return out
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	require.NoError(t, err)
	pool.Close()
	pg, err := storage.OpenPostgres(ctx, url)
	require.NoError(t, err)
	t.Cleanup(pg.Close)
	out["postgres"] = pg
	return out
}
