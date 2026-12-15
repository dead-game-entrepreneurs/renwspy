package accounts

import (
	"context"
	"strings"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/storage"
)

// AutoProfile gives a user who proved their password a first profile in namespaceID,
// named nick or copied (docs/services/accounts.md#automatic-profiles); ok false: none made.
func (s *Service) AutoProfile(ctx context.Context, u storage.User, namespaceID int, nick string) (p storage.Profile, ok bool, err error) {
	if !s.opts.AutoProfiles || namespaceID < 0 || u.ID == 0 {
		return storage.Profile{}, false, nil
	}
	all, err := s.ProfilesOfUser(ctx, u.ID, -1)
	if err != nil {
		return storage.Profile{}, false, err
	}
	for _, o := range all {
		if o.NamespaceID == namespaceID {
			return storage.Profile{}, false, nil
		}
	}
	uniquenick, from := "", -1
	if nick == "" {
		src, found := sourceProfile(all)
		if !found {
			return storage.Profile{}, false, nil
		}
		from = src.NamespaceID
		nick = s.stripSuffix(src.Nick, src.NamespaceID)
		if uniquenick, err = s.freeUniquenick(ctx, src, nick, namespaceID); err != nil {
			return storage.Profile{}, false, err
		}
		if nick == "" {
			nick = uniquenick
		}
	}
	if checkNames(nick, uniquenick, namespaceID) != nil {
		return storage.Profile{}, false, nil
	}
	p, err = s.createProfile(ctx, u, nick, uniquenick, namespaceID)
	if err != nil {
		return storage.Profile{}, false, err
	}
	s.log.Info("profile created automatically", "user_id", u.ID, "profile_id", p.ID, "namespaceid", namespaceID,
		"nick", p.Nick, "uniquenick", p.Uniquenick, "copied_from_namespaceid", from)
	return p, true, nil
}

// sourceProfile is the profile a copied name comes from: namespace 1, then
// 0, then the oldest.
func sourceProfile(all []storage.Profile) (storage.Profile, bool) {
	var best storage.Profile
	rank := func(p storage.Profile) int {
		switch p.NamespaceID {
		case 1:
			return 0
		case 0:
			return 1
		}
		return 2
	}
	for i, p := range all {
		if i == 0 || rank(p) < rank(best) || rank(p) == rank(best) && p.ID < best.ID {
			best = p
		}
	}
	return best, len(all) > 0
}

// freeUniquenick is src's uniquenick (or nick) without its namespace's suffix,
// or a free variant of it; "" in namespace 0 or when none is valid.
func (s *Service) freeUniquenick(ctx context.Context, src storage.Profile, nick string, namespaceID int) (string, error) {
	if namespaceID == 0 {
		return "", nil
	}
	want := s.stripSuffix(src.Uniquenick, src.NamespaceID)
	if want == "" {
		want = nick
	}
	if !ValidUniquenick(want, namespaceID) {
		return "", nil
	}
	names, err := s.SuggestUniquenicks(ctx, want, namespaceID, 1)
	if err != nil || len(names) == 0 || !ValidUniquenick(names[0], namespaceID) {
		return "", err
	}
	return names[0], nil
}

// stripSuffix drops the suffix NickSuffixes names for a namespace, keeping
// at least one character.
func (s *Service) stripSuffix(name string, namespaceID int) string {
	suffix := s.opts.NickSuffixes[namespaceID]
	if suffix != "" && len(name) > len(suffix) && strings.HasSuffix(strings.ToLower(name), strings.ToLower(suffix)) {
		return name[:len(name)-len(suffix)]
	}
	return name
}
