package storage_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

func TestClubs(t *testing.T) {
	for name, s := range domainStores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			profile := func(email string) int64 {
				u, err := s.CreateUser(ctx, storage.User{Email: email, PasswordMD5: "aa"})
				require.NoError(t, err)
				p, err := s.CreateProfile(ctx, storage.Profile{UserID: u.ID, Nick: email[:5]})
				require.NoError(t, err)
				return p.ID
			}
			owner, member, other := profile("synth-own@mail"), profile("synth-mem@mail"), profile("synth-oth@mail")
			const game = 1025

			_, err := s.ClubMember(ctx, game, owner)
			require.ErrorIs(t, err, storage.ErrNotFound)
			c, err := s.CreateClub(ctx, storage.Club{GameID: game, ID: owner, Name: " Night Crew ", Tag: 0x4e43, Motto: "go"}, 5)
			require.NoError(t, err)
			require.Equal(t, "Night Crew", c.Name, "trimmed")
			require.False(t, c.Created.IsZero())

			_, err = s.CreateClub(ctx, storage.Club{GameID: game, ID: other, Name: "night crew"}, 5)
			require.ErrorIs(t, err, storage.ErrConflict, "names are unique regardless of case")
			_, err = s.CreateClub(ctx, storage.Club{GameID: game + 1, ID: other, Name: "Night Crew"}, 5)
			require.NoError(t, err, "per game")
			_, err = s.CreateClub(ctx, storage.Club{GameID: game, ID: other, Name: ""}, 5)
			require.ErrorIs(t, err, storage.ErrInvalid)

			own, err := s.ClubMember(ctx, game, owner)
			require.NoError(t, err)
			require.Equal(t, storage.ClubMember{GameID: game, ProfileID: owner, ClubID: owner, Status: 5, Sponsor: owner,
				Joined: own.Joined}, own)

			_, err = s.AddClubMember(ctx, storage.ClubMember{GameID: game, ProfileID: member, ClubID: owner, Status: 1, Sponsor: owner})
			require.NoError(t, err)
			_, err = s.AddClubMember(ctx, storage.ClubMember{GameID: game, ProfileID: member, ClubID: owner, Status: 1})
			require.ErrorIs(t, err, storage.ErrConflict, "one club per game")
			_, err = s.AddClubMember(ctx, storage.ClubMember{GameID: game, ProfileID: other, ClubID: 999999, Status: 1})
			require.ErrorIs(t, err, storage.ErrNotFound)

			require.NoError(t, s.SetClubMemberStatus(ctx, game, member, 4))
			members, err := s.ClubMembers(ctx, game, owner)
			require.NoError(t, err)
			require.Len(t, members, 2)
			require.Equal(t, []int64{owner, member}, []int64{members[0].ProfileID, members[1].ProfileID}, "highest status first")
			require.Equal(t, 4, members[1].Status)

			at := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
			require.NoError(t, s.SetClubInfo(ctx, game, owner, "new motto", "example.net", at))
			c, err = s.Club(ctx, game, owner)
			require.NoError(t, err)
			require.Equal(t, "new motto", c.Motto)
			require.True(t, at.Equal(c.InfoUpdated))
			require.ErrorIs(t, s.SetClubInfo(ctx, game, 999999, "", "", at), storage.ErrNotFound)

			require.NoError(t, s.RemoveClubMember(ctx, game, member))
			require.ErrorIs(t, s.RemoveClubMember(ctx, game, member), storage.ErrNotFound)
			_, err = s.AddClubMember(ctx, storage.ClubMember{GameID: game, ProfileID: member, ClubID: owner, Status: 3})
			require.NoError(t, err)
			require.NoError(t, s.DeleteClub(ctx, game, owner))
			_, err = s.ClubMember(ctx, game, member)
			require.ErrorIs(t, err, storage.ErrNotFound, "members go with the club")
			require.ErrorIs(t, s.DeleteClub(ctx, game, owner), storage.ErrNotFound)

			_, err = s.ClubTask(ctx, game, owner)
			require.ErrorIs(t, err, storage.ErrNotFound)
			task := storage.ClubTask{GameID: game, ProfileID: owner, Modified: at, Request: `\task\3`, Result: 4}
			require.NoError(t, s.SetClubTask(ctx, task))
			got, err := s.ClubTask(ctx, game, owner)
			require.NoError(t, err)
			require.True(t, at.Equal(got.Modified))
			got.Modified = at
			require.Equal(t, task, got)
		})
	}
}
