// Package ealink links Rei Nation's EA accounts and personas to GameSpy users
// and profiles and issues their GP tickets (docs/services/ealink.md).
package ealink

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/accounts"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// GameSpy scope of EA accounts: partner code 20, the account profile in
// namespace 1, personas in namespace 2 (upstream FESLPeer.h).
const (
	PartnerCode      = 20
	AccountNamespace = 1
	PersonaNamespace = 2
)

// Path is the endpoint on the health listener; MaxBody bounds its requests.
const (
	Path    = "/api/ea/v1/link"
	MaxBody = 4 << 10
	// undoTimeout bounds the cleanup after a failed link write.
	undoTimeout = 5 * time.Second
)

// Accounts is what the service needs from the accounts service.
type Accounts interface {
	Register(ctx context.Context, r accounts.Registration) (storage.User, storage.Profile, error)
	AddProfile(ctx context.Context, userID int64, nick, uniquenick string, namespaceID int) (storage.Profile, bool, error)
	UniquenickInUse(ctx context.Context, uniquenick string, namespaceID, partnerCode int) (storage.Profile, bool, error)
	DeleteProfile(ctx context.Context, profileID int64) error
	DeleteUser(ctx context.Context, userID int64) error
	GenAuthTicket(ctx context.Context, profileID int64) (token, challenge string, err error)
}

// Request names a Rei Nation account and, optionally, one of its personas.
type Request struct {
	AccountID int64  `json:"account_id"`
	Account   string `json:"account"`
	PersonaID int64  `json:"persona_id,omitempty"`
	Persona   string `json:"persona,omitempty"`
	// Ticket asks for a GP pre-auth ticket for the returned profile.
	Ticket bool `json:"ticket,omitempty"`
}

// Response is the linked user and profile (the persona's, else the account
// profile), and the ticket when asked.
type Response struct {
	UserID    int64  `json:"user_id"`
	ProfileID int64  `json:"profile_id"`
	Ticket    string `json:"ticket,omitempty"`
	Challenge string `json:"challenge,omitempty"`
}

// Errors Link returns besides storage and accounts failures.
var (
	// ErrInvalid: a missing ID or name, or a name GameSpy does not accept.
	ErrInvalid = errors.New("ealink: invalid request")
	// ErrTaken: a GameSpy profile Rei Nation did not make holds the name.
	ErrTaken = errors.New("ealink: name held by an unlinked profile")
)

// Service links accounts. Links are made one at a time.
type Service struct {
	acct  Accounts
	store storage.EA
	log   *slog.Logger
	mu    sync.Mutex
}

// New returns the service.
func New(acct Accounts, store storage.EA, log *slog.Logger) *Service {
	return &Service{acct: acct, store: store, log: log}
}

// Link finds or makes the account's user and account profile and, with a
// persona, the persona's profile, then issues a ticket when asked.
func (s *Service) Link(ctx context.Context, r Request) (Response, error) {
	if r.AccountID <= 0 || r.Account == "" || (r.PersonaID > 0) != (r.Persona != "") || r.PersonaID < 0 {
		return Response{}, ErrInvalid
	}
	s.mu.Lock()
	u, err := s.user(ctx, r)
	res := Response{UserID: u.UserID, ProfileID: u.ProfileID}
	if err == nil && r.PersonaID > 0 {
		res.ProfileID, err = s.persona(ctx, u, r)
	}
	s.mu.Unlock()
	if err != nil {
		return Response{}, err
	}
	if r.Ticket {
		if res.Ticket, res.Challenge, err = s.acct.GenAuthTicket(ctx, res.ProfileID); err != nil {
			return Response{}, err
		}
		s.log.Info("ea preauth ticket issued", "account_id", r.AccountID, "profile_id", res.ProfileID)
	}
	return res, nil
}

// user makes the GameSpy user with a random password (GP takes only
// tickets) and an address no one else has.
func (s *Service) user(ctx context.Context, r Request) (storage.EAUser, error) {
	u, err := s.store.EAUser(ctx, r.AccountID)
	if !errors.Is(err, storage.ErrNotFound) {
		return u, err
	}
	var secret [16]byte
	rand.Read(secret[:])
	gu, gp, err := s.acct.Register(ctx, accounts.Registration{
		Email: fmt.Sprintf("%d@ea", r.AccountID), PasswordMD5: hex.EncodeToString(secret[:]), PartnerCode: PartnerCode,
		Nick: r.Account, Uniquenick: r.Account, NamespaceID: AccountNamespace,
	})
	if err != nil {
		return storage.EAUser{}, nameError(err)
	}
	if u, err = s.store.CreateEAUser(ctx, storage.EAUser{AccountID: r.AccountID, UserID: gu.ID, ProfileID: gp.ID}); err != nil {
		s.undo(ctx, "user_id", gu.ID, s.acct.DeleteUser)
		return storage.EAUser{}, err
	}
	s.log.Info("ea account linked", "account_id", r.AccountID, "account", r.Account, "user_id", gu.ID, "profile_id", gp.ID)
	return u, nil
}

// persona makes the persona's profile. A linked name under a new persona ID
// (Rei Nation reserves deleted names, so unexpected) moves or is retired.
func (s *Service) persona(ctx context.Context, u storage.EAUser, r Request) (int64, error) {
	if p, err := s.store.EAPersona(ctx, r.PersonaID); !errors.Is(err, storage.ErrNotFound) {
		if err == nil && p.AccountID != r.AccountID {
			return 0, ErrInvalid
		}
		return p.ProfileID, err
	}
	holder, held, err := s.acct.UniquenickInUse(ctx, r.Persona, PersonaNamespace, PartnerCode)
	if err != nil {
		return 0, err
	}
	if held {
		old, err := s.store.EAPersonaByProfile(ctx, holder.ID)
		switch {
		case errors.Is(err, storage.ErrNotFound):
			return 0, ErrTaken
		case err != nil:
			return 0, err
		case old.AccountID == r.AccountID:
			if err := s.store.RelinkEAPersona(ctx, holder.ID, r.PersonaID); err != nil {
				return 0, err
			}
			s.log.Info("ea persona relinked", "account_id", r.AccountID, "persona_id", r.PersonaID, "profile_id", holder.ID)
			return holder.ID, nil
		}
		if err := s.acct.DeleteProfile(ctx, holder.ID); err != nil {
			return 0, err
		}
		s.log.Info("ea persona retired", "persona_id", old.PersonaID, "profile_id", holder.ID)
	}
	p, created, err := s.acct.AddProfile(ctx, u.UserID, r.Persona, r.Persona, PersonaNamespace)
	if err != nil {
		return 0, nameError(err)
	}
	if _, err := s.store.CreateEAPersona(ctx, storage.EAPersona{PersonaID: r.PersonaID, AccountID: r.AccountID, ProfileID: p.ID}); err != nil {
		if created { // a profile the user already had is not this attempt's to undo
			s.undo(ctx, "profile_id", p.ID, s.acct.DeleteProfile)
		}
		return 0, err
	}
	s.log.Info("ea persona linked", "account_id", r.AccountID, "persona_id", r.PersonaID, "persona", r.Persona, "profile_id", p.ID)
	return p.ID, nil
}

// undo soft-deletes a record whose link failed to store, freeing its name for a
// retry; it outlives a cancelled request but not undoTimeout, as it holds s.mu.
func (s *Service) undo(ctx context.Context, key string, id int64, del func(context.Context, int64) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	if err := del(ctx, id); err != nil {
		s.log.Error("ea link undo failed; the name stays held", key, id, "err", err)
	}
}

func nameError(err error) error {
	switch {
	case errors.Is(err, accounts.ErrNickInvalid), errors.Is(err, accounts.ErrUniquenickInvalid):
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	case errors.Is(err, accounts.ErrUniquenickInUse), errors.Is(err, accounts.ErrUserExists):
		return fmt.Errorf("%w: %w", ErrTaken, err)
	}
	return err
}

// Handler serves POST Path to loopback clients with the bearer token; with
// no token it answers 404.
func (s *Service) Handler(token string) http.Handler {
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		if peer, err := netip.ParseAddrPort(r.RemoteAddr); err != nil || !peer.Addr().Unmap().IsLoopback() {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			s.log.Warn("ea link refused", "reason", "bad token")
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
		if err != nil || len(body) > MaxBody {
			http.Error(w, "request body over 4 KiB", http.StatusRequestEntityTooLarge)
			return
		}
		var req Request
		if t := bytes.TrimSpace(body); len(t) == 0 || t[0] != '{' {
			http.Error(w, "bad request body", http.StatusBadRequest)
			return
		}
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
			http.Error(w, "bad request body", http.StatusBadRequest)
			return
		}
		res, err := s.Link(r.Context(), req)
		if err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrInvalid):
				status = http.StatusUnprocessableEntity
			case errors.Is(err, ErrTaken):
				status = http.StatusConflict
			}
			if status == http.StatusInternalServerError {
				s.log.Error("ea link failed", "account_id", req.AccountID, "persona_id", req.PersonaID, "err", err)
			} else {
				s.log.Info("ea link refused", "account_id", req.AccountID, "persona_id", req.PersonaID, "reason", err.Error())
			}
			http.Error(w, strings.TrimPrefix(err.Error(), "ealink: "), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(res)
	})
}
