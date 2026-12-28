package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

func TestEALinks(t *testing.T) {
	for name, s := range domainStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			u, err := s.CreateUser(ctx, storage.User{Email: "7@ea", PasswordMD5: "0", PartnerCode: 20})
			require.NoError(t, err)
			acct, err := s.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: "synthacct", Uniquenick: "synthacct", NamespaceID: 1})
			require.NoError(t, err)
			soldier, err := s.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: "synthsoldier", Uniquenick: "synthsoldier", NamespaceID: 2})
			require.NoError(t, err)

			_, err = s.EAUser(ctx, 7)
			require.ErrorIs(t, err, storage.ErrNotFound)
			_, err = s.CreateEAUser(ctx, storage.EAUser{AccountID: 7, UserID: u.ID + 1000, ProfileID: acct.ID})
			require.ErrorIs(t, err, storage.ErrNotFound, "no such user row")
			_, err = s.CreateEAUser(ctx, storage.EAUser{AccountID: 7, UserID: u.ID, ProfileID: acct.ID + 1000})
			require.ErrorIs(t, err, storage.ErrNotFound, "no such profile row")
			_, err = s.CreateEAPersona(ctx, storage.EAPersona{PersonaID: 70, AccountID: 7, ProfileID: soldier.ID})
			require.ErrorIs(t, err, storage.ErrNotFound)

			eu, err := s.CreateEAUser(ctx, storage.EAUser{AccountID: 7, UserID: u.ID, ProfileID: acct.ID})
			require.NoError(t, err)
			require.False(t, eu.CreatedAt.IsZero())
			_, err = s.CreateEAUser(ctx, storage.EAUser{AccountID: 7, UserID: u.ID, ProfileID: acct.ID})
			require.ErrorIs(t, err, storage.ErrConflict)
			got, err := s.EAUser(ctx, 7)
			require.NoError(t, err)
			require.Equal(t, eu, got)

			_, err = s.EAPersona(ctx, 70)
			require.ErrorIs(t, err, storage.ErrNotFound)
			_, err = s.CreateEAPersona(ctx, storage.EAPersona{PersonaID: 70, AccountID: 7, ProfileID: soldier.ID + 1000})
			require.ErrorIs(t, err, storage.ErrNotFound, "no such profile row")
			ep, err := s.CreateEAPersona(ctx, storage.EAPersona{PersonaID: 70, AccountID: 7, ProfileID: soldier.ID})
			require.NoError(t, err)
			_, err = s.CreateEAPersona(ctx, storage.EAPersona{PersonaID: 71, AccountID: 7, ProfileID: soldier.ID})
			require.ErrorIs(t, err, storage.ErrConflict, "a profile links one persona")
			gp, err := s.EAPersona(ctx, 70)
			require.NoError(t, err)
			require.Equal(t, ep, gp)
			bp, err := s.EAPersonaByProfile(ctx, soldier.ID)
			require.NoError(t, err)
			require.Equal(t, ep, bp)
			_, err = s.EAPersonaByProfile(ctx, acct.ID)
			require.ErrorIs(t, err, storage.ErrNotFound)

			require.ErrorIs(t, s.RelinkEAPersona(ctx, acct.ID, 72), storage.ErrNotFound)
			other, err := s.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: "synthother", Uniquenick: "synthother", NamespaceID: 2})
			require.NoError(t, err)
			_, err = s.CreateEAPersona(ctx, storage.EAPersona{PersonaID: 71, AccountID: 7, ProfileID: other.ID})
			require.NoError(t, err)
			require.ErrorIs(t, s.RelinkEAPersona(ctx, soldier.ID, 71), storage.ErrConflict)
			require.NoError(t, s.RelinkEAPersona(ctx, soldier.ID, 72))
			_, err = s.EAPersona(ctx, 70)
			require.ErrorIs(t, err, storage.ErrNotFound)
			moved, err := s.EAPersona(ctx, 72)
			require.NoError(t, err)
			require.Equal(t, soldier.ID, moved.ProfileID)
		})
	}
}
