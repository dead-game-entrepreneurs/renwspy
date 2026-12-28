package ealink_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/accounts"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/ealink"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

const token = "synthetic-link-token-0123456789abcdef"

type ticketAccounts struct{ *accounts.Service }

func (a ticketAccounts) GenAuthTicket(ctx context.Context, profileID int64) (string, string, error) {
	return a.Service.GenAuthTicket(ctx, profileID, 0)
}

// flakyEA fails the next link write of each kind it is told to.
type flakyEA struct {
	storage.EA
	failUser, failPersona bool
}

func (f *flakyEA) CreateEAUser(ctx context.Context, u storage.EAUser) (storage.EAUser, error) {
	if f.failUser {
		f.failUser = false
		return storage.EAUser{}, errors.New("synthetic storage failure")
	}
	return f.EA.CreateEAUser(ctx, u)
}

func (f *flakyEA) CreateEAPersona(ctx context.Context, p storage.EAPersona) (storage.EAPersona, error) {
	if f.failPersona {
		f.failPersona = false
		return storage.EAPersona{}, errors.New("synthetic storage failure")
	}
	return f.EA.CreateEAPersona(ctx, p)
}

type harness struct {
	url   string
	acct  *accounts.Service
	store *storage.Memory
	ea    *flakyEA
}

func newHarness(t *testing.T) harness {
	store := storage.NewMemory()
	acct, err := accounts.New(store, servicetest.Logger(), accounts.Options{})
	require.NoError(t, err)
	ea := &flakyEA{EA: store}
	svc := ealink.New(ticketAccounts{acct}, ea, servicetest.Logger())
	srv := httptest.NewServer(svc.Handler(token))
	t.Cleanup(srv.Close)
	return harness{url: srv.URL + ealink.Path, acct: acct, store: store, ea: ea}
}

func (h harness) post(t *testing.T, auth string, body string) (int, string) {
	req, err := http.NewRequest(http.MethodPost, h.url, strings.NewReader(body))
	require.NoError(t, err)
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (h harness) link(t *testing.T, r ealink.Request) ealink.Response {
	var buf bytes.Buffer
	require.NoError(t, json.NewEncoder(&buf).Encode(r))
	status, body := h.post(t, token, buf.String())
	require.Equal(t, http.StatusOK, status, body)
	var out ealink.Response
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	return out
}

func TestTransport(t *testing.T) {
	h := newHarness(t)
	status, _ := h.post(t, "", `{"account_id":1,"account":"synthacct"}`)
	require.Equal(t, http.StatusUnauthorized, status)
	status, _ = h.post(t, "wrong-token-0123456789abcdef0123456789", `{"account_id":1,"account":"synthacct"}`)
	require.Equal(t, http.StatusUnauthorized, status)
	status, _ = h.post(t, token, `{"account_id":1,"account":"synthacct","extra":1}`)
	require.Equal(t, http.StatusBadRequest, status, "unknown fields are refused")
	status, _ = h.post(t, token, `{"account_id":0,"account":"synthacct"}`)
	require.Equal(t, http.StatusUnprocessableEntity, status)
	status, _ = h.post(t, token, `{"account_id":1,"account":"synthacct","persona_id":3}`)
	require.Equal(t, http.StatusUnprocessableEntity, status, "a persona ID needs its name")
	status, _ = h.post(t, token, `{"account_id":1,"account":"synthacct"}{"account_id":2,"account":"other"}`)
	require.Equal(t, http.StatusBadRequest, status, "one JSON value only")
	status, _ = h.post(t, token, `{"account_id":1,"account":"synthacct"}`+strings.Repeat("x", 5000))
	require.Equal(t, http.StatusRequestEntityTooLarge, status, "over 4 KiB")
	status, _ = h.post(t, token, `null`)
	require.Equal(t, http.StatusBadRequest, status, "not an object")
	status, _ = h.post(t, token, `{"account_id":1,"account":"synthacct"}  `+"\n")
	require.Equal(t, http.StatusOK, status, "trailing whitespace is fine")

	res, err := http.Get(h.url)
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, http.StatusUnauthorized, res.StatusCode, "the token is checked before the method")

	off := httptest.NewServer(ealink.New(nil, nil, servicetest.Logger()).Handler(""))
	defer off.Close()
	res, err = http.Post(off.URL+ealink.Path, "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, http.StatusNotFound, res.StatusCode, "no token: off")
}

func TestLinkAndTicket(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	acct := h.link(t, ealink.Request{AccountID: 7, Account: "SynthAcct"})
	again := h.link(t, ealink.Request{AccountID: 7, Account: "SynthAcct"})
	require.Equal(t, acct, again, "a second link finds the first")
	u, err := h.acct.User(ctx, acct.UserID)
	require.NoError(t, err)
	require.Equal(t, ealink.PartnerCode, u.PartnerCode)
	p, err := h.acct.Profile(ctx, acct.ProfileID)
	require.NoError(t, err)
	require.Equal(t, "SynthAcct", p.Uniquenick)
	require.Equal(t, ealink.AccountNamespace, p.NamespaceID)

	soldier := h.link(t, ealink.Request{AccountID: 7, Account: "SynthAcct", PersonaID: 70, Persona: "SynthSoldier", Ticket: true})
	require.Equal(t, acct.UserID, soldier.UserID)
	require.NotEqual(t, acct.ProfileID, soldier.ProfileID)
	require.NotEmpty(t, soldier.Ticket)
	require.NotEmpty(t, soldier.Challenge)
	sp, err := h.acct.Profile(ctx, soldier.ProfileID)
	require.NoError(t, err)
	require.Equal(t, "SynthSoldier", sp.Uniquenick)
	require.Equal(t, ealink.PersonaNamespace, sp.NamespaceID)

	// GP's pre-auth login accepts the ticket for the persona's profile.
	gu, gp, _, err := h.acct.TestPreAuth(ctx, soldier.Ticket, soldier.Challenge, "gp")
	require.NoError(t, err)
	require.Equal(t, acct.UserID, gu.ID)
	require.Equal(t, soldier.ProfileID, gp.ID)

	again = h.link(t, ealink.Request{AccountID: 7, Account: "SynthAcct", PersonaID: 70, Persona: "SynthSoldier"})
	require.Equal(t, soldier.ProfileID, again.ProfileID)
	require.Empty(t, again.Ticket, "no ticket unless asked")

	// Another account cannot claim the persona ID.
	var buf bytes.Buffer
	require.NoError(t, json.NewEncoder(&buf).Encode(ealink.Request{AccountID: 8, Account: "OtherAcct", PersonaID: 70, Persona: "SynthSoldier"}))
	status, _ := h.post(t, token, buf.String())
	require.Equal(t, http.StatusUnprocessableEntity, status)
}

func TestReusedPersonaNames(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	first := h.link(t, ealink.Request{AccountID: 7, Account: "SynthAcct", PersonaID: 70, Persona: "SynthSoldier"})

	// Deleted and made again by the same account: the profile moves over.
	same := h.link(t, ealink.Request{AccountID: 7, Account: "SynthAcct", PersonaID: 71, Persona: "SynthSoldier"})
	require.Equal(t, first.ProfileID, same.ProfileID)
	_, err := h.store.EAPersona(ctx, 70)
	require.ErrorIs(t, err, storage.ErrNotFound)

	// Taken by another account after deletion: the old profile is retired.
	other := h.link(t, ealink.Request{AccountID: 8, Account: "OtherAcct", PersonaID: 80, Persona: "SynthSoldier"})
	require.NotEqual(t, first.ProfileID, other.ProfileID)
	_, err = h.acct.Profile(ctx, first.ProfileID)
	require.Error(t, err, "the old profile is deleted")

	// A name held by a profile Rei Nation did not make is refused.
	u, _, err := h.acct.Register(ctx, accounts.Registration{Email: "x@ea", Password: "synthetic", PartnerCode: ealink.PartnerCode,
		Nick: "Squatter", Uniquenick: "Squatter", NamespaceID: ealink.PersonaNamespace})
	require.NoError(t, err)
	require.NotZero(t, u.ID)
	var buf bytes.Buffer
	require.NoError(t, json.NewEncoder(&buf).Encode(ealink.Request{AccountID: 8, Account: "OtherAcct", PersonaID: 81, Persona: "Squatter"}))
	status, _ := h.post(t, token, buf.String())
	require.Equal(t, http.StatusConflict, status)
}

// A link write that fails undoes the GameSpy record it was for, so the retry
// can make it again instead of finding the name held.
func TestFailedLinkWriteRetries(t *testing.T) {
	h := newHarness(t)
	body := func(r ealink.Request) string {
		b, err := json.Marshal(r)
		require.NoError(t, err)
		return string(b)
	}
	acctReq := ealink.Request{AccountID: 9, Account: "SynthRetry"}
	h.ea.failUser = true
	status, _ := h.post(t, token, body(acctReq))
	require.Equal(t, http.StatusInternalServerError, status)
	acct := h.link(t, acctReq)

	soldierReq := ealink.Request{AccountID: 9, Account: "SynthRetry", PersonaID: 90, Persona: "SynthRetrySoldier"}
	h.ea.failPersona = true
	status, _ = h.post(t, token, body(soldierReq))
	require.Equal(t, http.StatusInternalServerError, status)
	soldier := h.link(t, soldierReq)
	require.Equal(t, acct.UserID, soldier.UserID)

	profiles, err := h.acct.ProfilesOfUser(context.Background(), acct.UserID, -1)
	require.NoError(t, err)
	require.Len(t, profiles, 2, "the undone soldier profile is not listed")
}

// racingAccounts makes the soldier's profile just before AddProfile runs, as a
// GP rename landing between the name check and the create would.
type racingAccounts struct{ ticketAccounts }

func (a racingAccounts) AddProfile(ctx context.Context, userID int64, nick, uniquenick string, ns int) (storage.Profile, bool, error) {
	if _, err := a.Service.NewProfile(ctx, userID, nick, uniquenick, ns); err != nil {
		return storage.Profile{}, false, err
	}
	return a.Service.AddProfile(ctx, userID, nick, uniquenick, ns)
}

// A failed link write undoes only a profile this attempt made, never one the
// user already had.
func TestFailedLinkWriteKeepsExistingProfile(t *testing.T) {
	store := storage.NewMemory()
	acct, err := accounts.New(store, servicetest.Logger(), accounts.Options{})
	require.NoError(t, err)
	ea := &flakyEA{EA: store}
	svc := ealink.New(racingAccounts{ticketAccounts{acct}}, ea, servicetest.Logger())
	ctx := context.Background()
	u, err := svc.Link(ctx, ealink.Request{AccountID: 11, Account: "SynthRace"})
	require.NoError(t, err)
	ea.failPersona = true
	_, err = svc.Link(ctx, ealink.Request{AccountID: 11, Account: "SynthRace", PersonaID: 110, Persona: "SynthRaceSoldier"})
	require.Error(t, err)
	_, held, err := acct.UniquenickInUse(ctx, "SynthRaceSoldier", ealink.PersonaNamespace, ealink.PartnerCode)
	require.NoError(t, err)
	require.True(t, held, "the profile that already existed is kept")
	profiles, err := acct.ProfilesOfUser(ctx, u.UserID, -1)
	require.NoError(t, err)
	require.Len(t, profiles, 2)
}
