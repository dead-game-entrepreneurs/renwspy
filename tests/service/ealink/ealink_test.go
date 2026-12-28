package ealink_test

import (
	"bytes"
	"context"
	"encoding/json"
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

type harness struct {
	url   string
	acct  *accounts.Service
	store *storage.Memory
}

func newHarness(t *testing.T) harness {
	store := storage.NewMemory()
	acct, err := accounts.New(store, servicetest.Logger(), accounts.Options{})
	require.NoError(t, err)
	svc := ealink.New(ticketAccounts{acct}, store, servicetest.Logger())
	srv := httptest.NewServer(svc.Handler(token))
	t.Cleanup(srv.Close)
	return harness{url: srv.URL + ealink.Path, acct: acct, store: store}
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
