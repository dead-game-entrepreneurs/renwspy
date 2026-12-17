package nas_test

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/accounts"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/nas"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/gp"
	wire "github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/nas"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/sslv3"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/sslv3test"
)

var testNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// chain makes a signing certificate and a leaf it signs, as an operator's
// NAS chain is built (docs/services/nas.md#certificate); PEM, leaf first.
func chain(t *testing.T) (certPEM, keyPEM []byte) {
	t.Helper()
	signerKey, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	signerTmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "signer.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	signerDER, err := x509.CreateCertificate(rand.Reader, signerTmpl, signerTmpl, &signerKey.PublicKey, signerKey)
	require.NoError(t, err)
	leafKey, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	leafTmpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "nas.nintendowifi.net"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, signerTmpl, &leafKey.PublicKey, signerKey)
	require.NoError(t, err)
	certPEM = append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: signerDER})...)
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(leafKey)})
	return certPEM, keyPEM
}

type harness struct {
	// prefix is written before the SSL handshake (a PROXY line).
	prefix   string
	addr     string
	store    *storage.Memory
	accounts *accounts.Service
	chainLen int
}

// serve runs the NAS behind SSL 3.0 on loopback, over real accounts.
func serve(t *testing.T) *harness {
	t.Helper()
	certPEM, keyPEM := chain(t)
	cfg, err := sslv3.NewConfig(certPEM, keyPEM)
	require.NoError(t, err)
	return serveWith(t, nas.ListenerOptions{SSL: cfg})
}

// serveWith runs the NAS with listener options.
func serveWith(t *testing.T, opts nas.ListenerOptions) *harness {
	t.Helper()
	store := storage.NewMemory()
	acct, err := accounts.New(store, servicetest.Logger(), accounts.Options{Now: func() time.Time { return testNow }})
	require.NoError(t, err)
	svc := nas.New(servicetest.Runtime(t, "nas", store), nas.Deps{Accounts: acct, Store: store},
		nas.Options{Now: func() time.Time { return testNow }})
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http.Server{Handler: svc, ReadHeaderTimeout: 5 * time.Second}
	srv.SetKeepAlivesEnabled(false)
	go srv.Serve(nas.NewListener(ln, opts))
	t.Cleanup(func() { srv.Close() })
	return &harness{addr: ln.Addr().String(), store: store, accounts: acct, chainLen: len(opts.SSL.Certificates)}
}

// post sends one form over SSL 3.0 with the Host header twice, as DWC does,
// and returns the status and decoded reply.
func (h *harness) post(t *testing.T, path string, form map[string]string) (int, map[string]string) {
	t.Helper()
	raw, err := net.Dial("tcp4", h.addr)
	require.NoError(t, err)
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(5 * time.Second))
	if h.prefix != "" {
		_, err = io.WriteString(raw, h.prefix)
		require.NoError(t, err)
	}
	c, err := sslv3test.Dial(raw, sslv3test.Options{Suites: []uint16{sslv3.SuiteRC4MD5}})
	require.NoError(t, err)
	require.Equal(t, sslv3.SuiteRC4MD5, c.Suite)
	require.Len(t, c.Certificates, h.chainLen, "the whole chain is sent")
	var body []string
	for k, v := range form {
		body = append(body, k+"="+url.QueryEscape(wire.EncodeValue([]byte(v))))
	}
	b := strings.Join(body, "&")
	_, err = io.WriteString(c, "POST "+path+" HTTP/1.1\r\nHost: nas.nintendowifi.net\r\nUser-Agent: Nintendo DS\r\n"+
		"Host: nas.nintendowifi.net\r\nContent-Type: application/x-www-form-urlencoded\r\n"+
		"Content-Length: "+itoa(len(b))+"\r\n\r\n"+b)
	require.NoError(t, err)
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	require.NoError(t, err)
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	require.Equal(t, "text/plain", res.Header.Get("Content-Type"))
	require.Equal(t, byte(0), data[len(data)-1], "replies end with a NUL")
	reply, err := wire.DecodeReply(data)
	require.NoError(t, err)
	return res.StatusCode, reply
}

func itoa(n int) string { return big.NewInt(int64(n)).String() }

// dsLogin is a DS login form; ingamesn and devname are UTF-16LE.
func dsLogin(userid, gsbrcd, ingamesn string) map[string]string {
	return map[string]string{
		"action": "login", "userid": userid, "passwd": "123", "gsbrcd": gsbrcd, "gamecd": gsbrcd[:4],
		"makercd": "01", "unitcd": "0", "macadr": "0009bf000000", "lang": "01", "birth": "0101",
		"devtime": "261216120000", "devname": string(wire.EncodeUTF16("DS-Lite", false)),
		"ingamesn": string(wire.EncodeUTF16(ingamesn, false)), "sdkver": "001000",
	}
}

func TestAccountCreateAndLogin(t *testing.T) {
	h := serve(t)
	ctx := context.Background()

	status, reply := h.post(t, "/ac", map[string]string{"action": "acctcreate", "gamecd": "AMCE", "unitcd": "0"})
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "002", reply["returncd"])
	require.Equal(t, "0", reply["retry"])
	require.Equal(t, "20261216120000", reply["datetime"])
	userid := reply["userid"]
	require.NotEmpty(t, userid)

	status, reply = h.post(t, "/ac", dsLogin(userid, "AMCEJ6ry", "Méo"))
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "001", reply["returncd"])
	require.Equal(t, "gamespy.com", reply["locator"])
	require.Regexp(t, `^[A-Z]{8}$`, reply["challenge"])
	token := reply["token"]
	require.NotEmpty(t, token)

	// GP accepts the token with the challenge as the password (docs/services/nas.md#tokens).
	proof := func(token, challenge string) accounts.Challenge {
		return accounts.Challenge{Client: "clientchal", Server: "SERVERCHAL",
			Response: gp.Proof(gp.MD5Hex(challenge), token, "clientchal", "SERVERCHAL")}
	}
	login, err := h.accounts.ProofPreAuth(ctx, token, proof(token, reply["challenge"]), "gp")
	require.NoError(t, err)
	require.Equal(t, "Méo", login.Profile.Nick)
	id, err := wire.DecodeValue(wire.EncodeValue([]byte(userid)))
	require.NoError(t, err)
	n, ok := new(big.Int).SetString(string(id), 10)
	require.True(t, ok)
	require.Equal(t, wire.Base32(n.Uint64())+"AMCEJ6ry", login.Profile.Uniquenick)
	require.Equal(t, 16, login.Profile.NamespaceID)
	_, err = h.accounts.ProofPreAuth(ctx, token, proof(token, "AAAAAAAA"), "gp")
	require.ErrorIs(t, err, accounts.ErrInvalidCredentials)

	// The same game again: the same profile, a new token.
	_, again := h.post(t, "/ac", dsLogin(userid, "AMCEJ6ry", "Méo"))
	require.Equal(t, "001", again["returncd"])
	login2, err := h.accounts.ProofPreAuth(ctx, again["token"], proof(again["token"], again["challenge"]), "gp")
	require.NoError(t, err)
	require.Equal(t, login.Profile.ID, login2.Profile.ID)

	// Another game: a second profile of the same GameSpy user.
	_, other := h.post(t, "/ac", dsLogin(userid, "ADAEJ3l2", "Dawn"))
	require.Equal(t, "001", other["returncd"])
	login3, err := h.accounts.ProofPreAuth(ctx, other["token"], proof(other["token"], other["challenge"]), "gp")
	require.NoError(t, err)
	require.NotEqual(t, login.Profile.ID, login3.Profile.ID)
	require.Equal(t, login.User.ID, login3.User.ID)

	// Another console's password for this user ID is refused.
	f := dsLogin(userid, "AMCEJ6ry", "Méo")
	f["passwd"] = "999"
	_, reply = h.post(t, "/ac", f)
	require.Equal(t, "103", reply["returncd"])
	require.Empty(t, reply["token"])
}

func TestLoginFromAnotherServer(t *testing.T) {
	// A console that signed up elsewhere keeps its user ID: the account is
	// made at its first login here.
	h := serve(t)
	_, reply := h.post(t, "/ac", dsLogin("4398046511103", "AMCEJ6ry", "Old"))
	require.Equal(t, "001", reply["returncd"])
	nu, err := h.store.NASUser(context.Background(), 4398046511103)
	require.NoError(t, err)
	require.NotEmpty(t, nu.PasswordHash)
}

func TestLoginRejectsBadFields(t *testing.T) {
	h := serve(t)
	for name, edit := range map[string]func(map[string]string){
		"no userid":          func(f map[string]string) { delete(f, "userid") },
		"userid too big":     func(f map[string]string) { f["userid"] = "8796093022208" },
		"short gamecd":       func(f map[string]string) { f["gamecd"] = "AMC" },
		"no unitcd":          func(f map[string]string) { delete(f, "unitcd") },
		"DS without devname": func(f map[string]string) { delete(f, "devname") },
		"bad gsbrcd":         func(f map[string]string) { f["gsbrcd"] = `AM\E` },
		"long gsbrcd":        func(f map[string]string) { f["gsbrcd"] = "AMCEJ6ryAMCEJ6ryAMCE" },
	} {
		t.Run(name, func(t *testing.T) {
			f := dsLogin("1234567890123", "AMCEJ6ry", "Méo")
			edit(f)
			status, reply := h.post(t, "/ac", f)
			require.Equal(t, http.StatusOK, status)
			require.Equal(t, "103", reply["returncd"])
		})
	}
	// No branch code: the game code's first three letters and J.
	f := dsLogin("1234567890123", "AMCEJ6ry", "Méo")
	delete(f, "gsbrcd")
	_, reply := h.post(t, "/ac", f)
	require.Equal(t, "001", reply["returncd"])
	_, err := h.store.NASProfile(context.Background(), 1234567890123, "AMCJ")
	require.NoError(t, err)
}

func TestServiceLocatorAndWords(t *testing.T) {
	h := serve(t)
	_, reply := h.post(t, "/ac", map[string]string{"action": "SVCLOC", "svc": "0000", "userid": "1"})
	require.Equal(t, "007", reply["returncd"])
	require.Equal(t, "Y", reply["statusdata"])
	require.Equal(t, "n/a", reply["svchost"])
	require.NotEmpty(t, reply["servicetoken"])
	_, reply = h.post(t, "/ac", map[string]string{"action": "svcloc", "svc": "9000"})
	require.Equal(t, "dls1.nintendowifi.net", reply["svchost"])
	require.NotEmpty(t, reply["token"])

	words := string(wire.EncodeUTF16("one\ttwo\tthree", false))
	_, reply = h.post(t, "/pr", map[string]string{"words": words, "unitcd": "0"})
	require.Equal(t, "000", reply["returncd"])
	require.Equal(t, "000", reply["prwords"])
	require.Equal(t, "000", reply["prwordsJ"])

	status, _ := h.post(t, "/ac", map[string]string{"action": "logincheck"})
	require.Equal(t, http.StatusBadRequest, status)
}

func TestConntest(t *testing.T) {
	mux := web.NewMux(servicetest.Logger(), web.DefaultRoutes(web.Handlers{
		Conntest: nas.NewConntest(servicetest.Runtime(t, "web", nil)),
	})...)
	get := func(host string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	res := get("conntest.nintendowifi.net")
	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "Nintendo", res.Header().Get("X-Organization"))
	require.Equal(t, "text/html", res.Header().Get("Content-Type"))
	require.Contains(t, res.Body.String(), "This is test.html page")
	require.Equal(t, http.StatusNotFound, get("nas.nintendowifi.net").Code)
}

// Behind nginx stream the client address comes from the PROXY line, and
// admission sees it (docs/services/nas.md#listener-and-transport).
func TestProxyProtocol(t *testing.T) {
	certPEM, keyPEM := chain(t)
	cfg, err := sslv3.NewConfig(certPEM, keyPEM)
	require.NoError(t, err)
	var mu sync.Mutex
	var admitted []string
	refuse := "203.0.113.9"
	admit := func(ip string) (func(), bool) {
		mu.Lock()
		defer mu.Unlock()
		admitted = append(admitted, ip)
		return func() {}, ip != refuse
	}
	h := serveWith(t, nas.ListenerOptions{SSL: cfg, Admit: admit, ProxyProtocol: true})

	h.prefix = "PROXY TCP4 198.51.100.7 127.0.0.1 40000 443\r\n"
	_, reply := h.post(t, "/ac", map[string]string{"action": "acctcreate", "unitcd": "0"})
	require.Equal(t, "002", reply["returncd"])
	mu.Lock()
	require.Equal(t, []string{"198.51.100.7"}, admitted)
	mu.Unlock()

	// A refused address and a missing PROXY line both end the connection.
	for _, prefix := range []string{"PROXY TCP4 " + refuse + " 127.0.0.1 40001 443\r\n", ""} {
		raw, err := net.Dial("tcp4", h.addr)
		require.NoError(t, err)
		raw.SetDeadline(time.Now().Add(5 * time.Second))
		if prefix != "" {
			_, err = io.WriteString(raw, prefix)
			require.NoError(t, err)
		}
		_, err = sslv3test.Dial(raw, sslv3test.Options{})
		require.Error(t, err, "prefix %q", prefix)
		raw.Close()
	}
}
