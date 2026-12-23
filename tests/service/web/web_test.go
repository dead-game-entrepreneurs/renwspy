package web_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web/commerce"
	"github.com/dead-game-entrepreneurs/renwspy/tests/service/web/webtest"
	"github.com/dead-game-entrepreneurs/renwspy/tests/support/servicetest"
)

type named string

func (n named) ServeHTTP(w http.ResponseWriter, r *http.Request) { io.WriteString(w, string(n)) }

type prefixed struct{ named }

func (prefixed) Prefixes() []string { return []string{"/thug/", "/mkdeceptionps2/"} }

func hostGet(t *testing.T, url, host, path string) string {
	req, err := http.NewRequest(http.MethodGet, url+path, nil)
	require.NoError(t, err)
	req.Host = host
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusNotFound {
		return "404"
	}
	return string(b)
}

func TestMuxRoutesByHostAndPath(t *testing.T) {
	mux := web.NewMux(servicetest.Logger(), web.DefaultRoutes(web.Handlers{
		Auth: named("auth"), Commerce: named("commerce"), Competition: named("comp"), Sake: named("sake"),
		Stella: named("stella"), GSA: named("gsa"), GameStats: prefixed{"stats"},
	})...)
	url := webtest.Serve(t, mux)
	for _, c := range []struct{ host, path, want string }{
		{"gamename.auth.pubsvs.gamespy.com", "/AuthService/AuthService.asmx", "auth"},
		{"GAMENAME.D2G.PUBSVS.GAMESPY.COM:80", "/", "commerce"},
		{"gamename.comp.pubsvs.gamespy.com", "/ATLAS/x", "comp"},
		{"gamename.sake.gamespy.com", "/SakeStorageServer/StorageServer.asmx", "sake"},
		{"stella.prod.gamespy.com", "/getplayerinfo.aspx", "stella"},
		{"motd.gamespy.com", "/motd/motd.asp", "gsa"},
		{"thugps2.motd.gamespy.com", "/thug/hs_at.txt", "stats"},
		{"www.gamespyarcade.com", "/mkdeceptionps2/GetHOFStats.asp", "stats"},
		{"www.gamespyarcade.com", "/software/services/index.aspx", "gsa"},
		{"gamestats.gamespy.com", "/mkdeceptionps2/GetServerInfo.asp", "stats"},
		{"mkdeceptionps2.gamestats.gamespy.com", "/mkdeceptionps2/GetPlayerStats.asp", "stats"},
		{"auth.pubsvs.gamespy.com", "/", "404"},
		{"unknown.example", "/", "404"},
	} {
		require.Equal(t, c.want, hostGet(t, url, c.host, c.path), c.host+c.path)
	}
}

// renwspy-client and patched executables swap gamespy.com for renwspy.com
// in URLs, so the Host header names renwspy.com.
func TestMuxDomainAliases(t *testing.T) {
	aliases, err := web.ParseDomainAliases(web.DefaultDomainAliases)
	require.NoError(t, err)
	require.Equal(t, []web.DomainAlias{{From: "renwspy.com", To: "gamespy.com"}}, aliases)
	mux := web.NewMux(servicetest.Logger(), web.DefaultRoutes(web.Handlers{
		Auth: named("auth"), Sake: named("sake"), GSA: named("gsa"), GameStats: prefixed{"stats"},
		Conntest: named("conntest"),
	})...).Alias(aliases...)
	url := webtest.Serve(t, mux)
	for _, c := range []struct{ host, path, want string }{
		{"motd.renwspy.com", "/motd/motd.asp", "gsa"},
		{"MOTD.RENWSPY.COM:80", "/thug/hs_at.txt", "stats"},
		{"gamename.auth.pubsvs.renwspy.com", "/AuthService/AuthService.asmx", "auth"},
		{"gamename.sake.renwspy.com", "/SakeStorageServer/StorageServer.asmx", "sake"},
		{"motd.gamespy.com", "/motd/motd.asp", "gsa"},
		{"renwspy.com", "/", "404"},
		{"motd.notrenwspy.com", "/motd/motd.asp", "404"},
		{"conntest.nintendowifi.net", "/", "conntest"},
	} {
		require.Equal(t, c.want, hostGet(t, url, c.host, c.path), c.host+c.path)
	}

	for _, v := range []string{"", "off", "OFF"} {
		aliases, err := web.ParseDomainAliases(v)
		require.NoError(t, err, v)
		require.Empty(t, aliases, v)
	}
	aliases, err = web.ParseDomainAliases(" Example.NET = gamespy.com. , renwspy.com=gamespy.com")
	require.NoError(t, err)
	require.Equal(t, []web.DomainAlias{{From: "example.net", To: "gamespy.com"}, {From: "renwspy.com", To: "gamespy.com"}}, aliases)
	for _, bad := range []string{"renwspy.com", "renwspy.com=", "com=gamespy.com", "gamespy.com=gamespy.com", "renwspy.com=gamespy.com,",
		"renwspy.com=gamespy.com=x.net", "a b.com=gamespy.com", "renwspy..com=gamespy.com", "-renwspy.com=gamespy.com"} {
		_, err := web.ParseDomainAliases(bad)
		require.Error(t, err, bad)
	}
}

func TestClientIP(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	r.Header.Set("X-Real-IP", "192.0.2.7")
	require.Equal(t, "192.0.2.7", web.ClientIP(r))
	r.Header.Del("X-Real-IP")
	r.Header.Set("X-Forwarded-For", "198.51.100.1, 192.0.2.8")
	require.Equal(t, "192.0.2.8", web.ClientIP(r))
	r.RemoteAddr = "203.0.113.9:5000"
	require.Equal(t, "203.0.113.9", web.ClientIP(r), "headers from non-proxy peers are ignored")
}

func TestCommerce(t *testing.T) {
	url := webtest.Serve(t, commerce.New(servicetest.Runtime(t, "web", nil), commerce.Options{}))
	body := `<?xml version="1.0"?><SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body/></SOAP-ENV:Envelope>`
	head := `<?xml version='1.0' encoding='utf8'?>` + "\n" + `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/" xmlns:ns1="http://gamespy.net/commerce/"><SOAP-ENV:Body>`
	res := webtest.SOAP(t, url, strings.Trim(commerce.ActionStoreAvailability, `"`), body)
	require.Equal(t, head+`<ns1:GetStoreAvailabilityResponse><ns1:GetStoreAvailabilityResult><ns1:status><ns1:code>0</ns1:code></ns1:status>`+
		`<ns1:storestatusid>10</ns1:storestatusid></ns1:GetStoreAvailabilityResult></ns1:GetStoreAvailabilityResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`, res.Body)
	res = webtest.SOAP(t, url, strings.Trim(commerce.ActionPurchaseHistory, `"`), body)
	require.Equal(t, head+`<ns1:GetPurchaseHistoryResponse><ns1:GetPurchaseHistoryResult><ns1:status><ns1:code>0</ns1:code></ns1:status>`+
		`<ns1:orderpurchases><ns1:count>0</ns1:count></ns1:orderpurchases></ns1:GetPurchaseHistoryResult></ns1:GetPurchaseHistoryResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`, res.Body)
	require.Equal(t, http.StatusBadRequest, webtest.SOAP(t, url, "http://gamespy.net/commerce/Other", body).Status)
	require.Equal(t, http.StatusInternalServerError, webtest.SOAP(t, url, strings.Trim(commerce.ActionPurchaseHistory, `"`), "<bad").Status)
}
