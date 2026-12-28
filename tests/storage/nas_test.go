package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

func TestNASAccounts(t *testing.T) {
	for name, s := range domainStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			u, err := s.CreateUser(ctx, storage.User{Email: "1@nds", PasswordMD5: "0"})
			require.NoError(t, err)
			p, err := s.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: "ds", Uniquenick: "ds1", NamespaceID: 16})
			require.NoError(t, err)

			_, err = s.NASUser(ctx, 1000000000001)
			require.ErrorIs(t, err, storage.ErrNotFound)
			_, err = s.CreateNASProfile(ctx, storage.NASProfile{NASUserID: 1000000000001, GSBrCD: "AMCEJ6ry", ProfileID: p.ID})
			require.ErrorIs(t, err, storage.ErrNotFound)

			nu, err := s.CreateNASUser(ctx, storage.NASUser{ID: 1000000000001, UserID: u.ID, PasswordHash: "ab"})
			require.NoError(t, err)
			require.False(t, nu.CreatedAt.IsZero())
			_, err = s.CreateNASUser(ctx, storage.NASUser{ID: 1000000000001, UserID: u.ID, PasswordHash: "cd"})
			require.ErrorIs(t, err, storage.ErrConflict)
			got, err := s.NASUser(ctx, 1000000000001)
			require.NoError(t, err)
			require.Equal(t, nu, got)

			_, err = s.NASProfile(ctx, nu.ID, "AMCEJ6ry")
			require.ErrorIs(t, err, storage.ErrNotFound)
			np, err := s.CreateNASProfile(ctx, storage.NASProfile{NASUserID: nu.ID, GSBrCD: "AMCEJ6ry", ProfileID: p.ID})
			require.NoError(t, err)
			_, err = s.CreateNASProfile(ctx, storage.NASProfile{NASUserID: nu.ID, GSBrCD: "AMCEJ6ry", ProfileID: p.ID})
			require.ErrorIs(t, err, storage.ErrConflict)
			gp, err := s.NASProfile(ctx, nu.ID, "AMCEJ6ry")
			require.NoError(t, err)
			require.Equal(t, np, gp)
			_, err = s.NASProfile(ctx, nu.ID, "ADAEJ3l2")
			require.ErrorIs(t, err, storage.ErrNotFound)
		})
	}
}
