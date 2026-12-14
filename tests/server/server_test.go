package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/app"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/server"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/storage"
	"github.com/dead-game-entrepreneurs/reopenedspy/tests/support/servicetest"
)

// freePorts finds n consecutive port numbers free for both TCP and UDP.
func freePorts(t *testing.T, n int) int {
	t.Helper()
	for range 200 {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		require.NoError(t, err)
		base := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		if base+n > 65535 {
			continue
		}
		ok := true
		for p := base; p < base+n && ok; p++ {
			tl, err1 := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(p))
			ul, err2 := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p})
			ok = err1 == nil && err2 == nil
			if tl != nil {
				tl.Close()
			}
			if ul != nil {
				ul.Close()
			}
		}
		if ok {
			return base
		}
	}
	t.Fatal("no free ports")
	return 0
}

type running struct {
	env map[string]string
}

func (r running) addr(name string) string { return "127.0.0.1:" + r.env[name] }

func start(t *testing.T, extra ...string) running {
	t.Helper()
	env := map[string]string{
		"REOPENEDSPY_ADVERTISE_IP": "127.0.0.1", "REOPENEDSPY_BIND_IP": "127.0.0.1", "REOPENEDSPY_DATABASE_URL": "memory",
		"REOPENEDSPY_RELAY_ADVERTISE_IP": "127.0.0.1",
	}
	names := []string{"REOPENEDSPY_HTTP_PORT", "REOPENEDSPY_WEB_PORT"}
	for _, p := range app.Ports {
		names = append(names, p.Env)
	}
	base := freePorts(t, len(names)+2)
	for i, name := range names {
		env[name] = strconv.Itoa(base + i)
	}
	env["REOPENEDSPY_RELAY_FIRST_PORT"] = strconv.Itoa(base + len(names))
	env["REOPENEDSPY_RELAY_LAST_PORT"] = strconv.Itoa(base + len(names) + 1)
	for i := 0; i+1 < len(extra); i += 2 {
		env[extra[i]] = extra[i+1]
	}
	cfg, err := app.LoadConfig(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- server.Run(ctx, server.Options{Config: cfg, Catalog: servicetest.Catalog(), Store: storage.NewMemory(),
			Log: servicetest.Logger(), Ready: func() { close(ready) }})
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("server stopped: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("server did not start")
	}
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return running{env}
}

func TestServerServesEveryService(t *testing.T) {
	r := start(t)

	resp, err := http.Get("http://" + r.addr("REOPENEDSPY_HTTP_PORT") + "/healthz")
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	assert.Equal(t, "ok", string(body))

	// QR2 availability check for the catalog's test game.
	qr := servicetest.Dial(t, "udp4", r.addr("REOPENEDSPY_QR_PORT"))
	_, err = qr.Write(append([]byte{0x09, 0, 0, 0, 0}, "gmtest\x00"...))
	require.NoError(t, err)
	buf := make([]byte, 64)
	n, err := qr.Read(buf)
	require.NoError(t, err)
	assert.Equal(t, []byte{0xfe, 0xfd, 0x09, 0, 0, 0, 0}, buf[:n])

	// GP greets with a login challenge.
	gp := servicetest.Dial(t, "tcp4", r.addr("REOPENEDSPY_GP_PORT"))
	var greeting []byte
	for !strings.HasSuffix(string(greeting), `\final\`) {
		n, err := gp.Read(buf)
		require.NoError(t, err)
		greeting = append(greeting, buf[:n]...)
	}
	assert.True(t, strings.HasPrefix(string(greeting), `\lc\1\challenge\`), string(greeting))

	// Peerchat answers USRIP before registration.
	pc := servicetest.Dial(t, "tcp4", r.addr("REOPENEDSPY_PEERCHAT_PORT"))
	_, err = pc.Write([]byte("USRIP\r\n"))
	require.NoError(t, err)
	reply, err := bufio.NewReader(pc).ReadString('\n')
	require.NoError(t, err)
	assert.Contains(t, reply, "302")

	// The UT master opens with its challenge frame.
	ut := servicetest.Dial(t, "tcp4", r.addr("REOPENEDSPY_UTMASTER_PORT"))
	n, err = ut.Read(buf)
	require.NoError(t, err)
	assert.Positive(t, n)

	// The web listener routes by Host header; an unknown host is not served.
	req, _ := http.NewRequest("GET", "http://"+r.addr("REOPENEDSPY_WEB_PORT")+"/", nil)
	req.Host = "nowhere.example"
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	req.Host = "motd.gamespy.com"
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Less(t, resp.StatusCode, 500)

	// Search, gstats and both server-browsing ports accept connections.
	for _, name := range []string{"REOPENEDSPY_SEARCH_PORT", "REOPENEDSPY_GSTATS_PORT", "REOPENEDSPY_SB_V1_PORT", "REOPENEDSPY_SB_V2_PORT"} {
		servicetest.Dial(t, "tcp4", r.addr(name))
	}
}

// The prober binds REOPENEDSPY_QR_PROBER_IP, so its probes come from an
// address the game never contacted (docs/services/qr.md#prober).
// searchAsk sends one search request and reads the reply up to \final\.
func searchAsk(t *testing.T, r running, req string) string {
	t.Helper()
	c := servicetest.Dial(t, "tcp4", r.addr("REOPENEDSPY_SEARCH_PORT"))
	_, err := c.Write([]byte(req + `\final\`))
	require.NoError(t, err)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var b strings.Builder
	br := bufio.NewReader(c)
	for !strings.HasSuffix(b.String(), `\final\`) {
		ch, err := br.ReadByte()
		require.NoError(t, err, b.String())
		b.WriteByte(ch)
	}
	return strings.TrimSuffix(b.String(), `\final\`)
}

func TestAutoProfileSettings(t *testing.T) {
	r := start(t, "REOPENEDSPY_PROFILE_NICK_SUFFIXES", "17:-tk")
	reply := searchAsk(t, r, `\newuser\\email\tails@mail\nick\tails-tk\pass\secret1\uniquenick\tails-tk\namespaceid\17`)
	require.True(t, strings.HasPrefix(reply, `\nur\0`), reply)
	require.Equal(t, `\nr\0\nick\tails\uniquenick\tails\ndone\`,
		searchAsk(t, r, `\nicks\\email\tails@mail\pass\secret1\namespaceid\1\gamename\gslive`), "on by default")

	r = start(t, "REOPENEDSPY_AUTO_PROFILES", "false")
	searchAsk(t, r, `\newuser\\email\tails@mail\nick\tails\pass\secret1\namespaceid\17`)
	require.Equal(t, `\nr\0\ndone\`, searchAsk(t, r, `\nicks\\email\tails@mail\pass\secret1\namespaceid\1`))

	env := map[string]string{"REOPENEDSPY_ADVERTISE_IP": "127.0.0.1", "REOPENEDSPY_DATABASE_URL": "memory",
		"REOPENEDSPY_SERVICES": "search", "REOPENEDSPY_HTTP_PORT": strconv.Itoa(freePorts(t, 1)),
		"REOPENEDSPY_SEARCH_PORT": strconv.Itoa(freePorts(t, 1)), "REOPENEDSPY_PROFILE_NICK_SUFFIXES": "17"}
	cfg, err := app.LoadConfig(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.NoError(t, err)
	err = server.Run(context.Background(), server.Options{Config: cfg, Catalog: servicetest.Catalog(), Store: storage.NewMemory(),
		Log: servicetest.Logger()})
	require.ErrorContains(t, err, "REOPENEDSPY_PROFILE_NICK_SUFFIXES")
}

func TestProberBindsItsOwnAddress(t *testing.T) {
	r := start(t, "REOPENEDSPY_QR_PROBER_IP", "127.0.0.2")
	port, err := strconv.Atoi(r.env["REOPENEDSPY_QR_PROBER_PORT"])
	require.NoError(t, err)
	_, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2), Port: port})
	require.Error(t, err, "the prober holds the second address")
	free, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	require.NoError(t, err, "and leaves the master's address alone")
	free.Close()
}

func TestStatsDocumentMatchesSchema(t *testing.T) {
	r := start(t)
	resp, err := http.Get("http://" + r.addr("REOPENEDSPY_HTTP_PORT") + "/api/v1/stats")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	var doc any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&doc))
	c := jsonschema.NewCompiler()
	schema, err := c.Compile("testdata/stats-v1.schema.json")
	require.NoError(t, err)
	require.NoError(t, schema.Validate(doc))
	assert.Equal(t, "reopenedspy", doc.(map[string]any)["service"])
}

// Mortal Kombat: Armageddon's and Deception's folders are their own sites
// (docs/games/mkarmps2/README.md#stats-site); each setting brings back
// OpenSpy's stubs for its game alone.
func TestMKSites(t *testing.T) {
	get := func(r running, path string) (int, string) {
		req, _ := http.NewRequest("GET", "http://"+r.addr("REOPENEDSPY_WEB_PORT")+path, nil)
		req.Host = "gamestats.gamespy.com"
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	r := start(t)
	code, body := get(r, "/mkarmps2/GetPlayerStats.asp?profile_id=77&lang=eng")
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, body, `<PLAYER profile_id="77"`)
	code, body = get(r, "/mkarmpalps2//news/news.html")
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, body, `articles="10"`)
	code, body = get(r, "/mkdeceptionps2/GetPlayerStats.asp?profile_id=78")
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, body, `<PLAYER profile_id="78"`)
	assert.Contains(t, body, `column_0="CHESS KOMBAT"`)
	code, body = get(r, "/mkdeceppalps2/news/news.html")
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, body, `articles="10"`)

	off := start(t, "REOPENEDSPY_MKA_STATS", "false")
	_, body = get(off, "/mkarmps2/GetPlayerStats.asp?profile_id=77")
	assert.Contains(t, body, `profile_id="10000"`, "off: OpenSpy's stub again")
	_, body = get(off, "/mkdeceptionps2/GetPlayerStats.asp?profile_id=78")
	assert.Contains(t, body, `<PLAYER profile_id="78"`, "Deception keeps its site")
	off = start(t, "REOPENEDSPY_MKD_STATS", "false")
	_, body = get(off, "/mkdeceptionps2/GetPlayerStats.asp?profile_id=78")
	assert.Contains(t, body, `profile_id="10000"`)
	_, body = get(off, "/mkarmps2/GetPlayerStats.asp?profile_id=77")
	assert.Contains(t, body, `<PLAYER profile_id="77"`)
}

// The admin API (docs/admin-api.md) is on the health listener only, off
// without a token, and lists only games whose news the server serves.
func TestAdminAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin_token")
	tok := strings.Repeat("0123456789abcdef", 4)
	require.NoError(t, os.WriteFile(path, []byte(tok+"\n"), 0o400))
	capabilities := func(r running, port string) (int, map[string]any) {
		req, _ := http.NewRequest("GET", "http://"+r.addr(port)+"/api/admin/v1/capabilities", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		var doc map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&doc) // the web listener's answer is not JSON
		return resp.StatusCode, doc
	}
	slugs := func(doc map[string]any) []string {
		var out []string
		for _, g := range doc["games"].([]any) {
			out = append(out, g.(map[string]any)["slug"].(string))
		}
		return out
	}

	r := start(t, "REOPENEDSPY_ADMIN_TOKEN_FILE", path)
	code, doc := capabilities(r, "REOPENEDSPY_HTTP_PORT")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, []string{"blkhwkdnps2", "blkhwkdntsps2", "mkarmpalps2", "mkarmps2", "mkdeceppalps2", "mkdeceptionps2"}, slugs(doc))
	if os.Getenv("REOPENEDSPY_TEST_LOG") != "" {
		b, _ := json.MarshalIndent(doc, "", "  ")
		t.Log(string(b))
	}
	code, _ = capabilities(r, "REOPENEDSPY_WEB_PORT")
	require.NotEqual(t, http.StatusOK, code, "never on the web services listener")

	off := start(t, "REOPENEDSPY_ADMIN_TOKEN_FILE", path, "REOPENEDSPY_MKA_STATS", "false", "REOPENEDSPY_BHD_NEWS", "false")
	_, doc = capabilities(off, "REOPENEDSPY_HTTP_PORT")
	require.Equal(t, []string{"mkdeceppalps2", "mkdeceptionps2"}, slugs(doc), "switched-off games are not listed")
	off = start(t, "REOPENEDSPY_ADMIN_TOKEN_FILE", path, "REOPENEDSPY_SERVICES", "qr,sb")
	_, doc = capabilities(off, "REOPENEDSPY_HTTP_PORT")
	require.Empty(t, doc["games"], "no web services, no news")

	code, doc = capabilities(start(t), "REOPENEDSPY_HTTP_PORT")
	require.Equal(t, http.StatusNotFound, code, "off without REOPENEDSPY_ADMIN_TOKEN_FILE")
	require.Equal(t, "not_found", doc["error"].(map[string]any)["code"])

	short := filepath.Join(t.TempDir(), "short")
	require.NoError(t, os.WriteFile(short, []byte("too-short"), 0o400))
	env := map[string]string{"REOPENEDSPY_ADVERTISE_IP": "127.0.0.1", "REOPENEDSPY_DATABASE_URL": "memory",
		"REOPENEDSPY_SERVICES": "qr", "REOPENEDSPY_HTTP_PORT": strconv.Itoa(freePorts(t, 1)),
		"REOPENEDSPY_QR_PORT": strconv.Itoa(freePorts(t, 1)), "REOPENEDSPY_QR_PROBER_PORT": "0",
		"REOPENEDSPY_ADMIN_TOKEN_FILE": short}
	cfg, err := app.LoadConfig(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	require.NoError(t, err)
	err = server.Run(context.Background(), server.Options{Config: cfg, Catalog: servicetest.Catalog(), Store: storage.NewMemory(),
		Log: servicetest.Logger()})
	require.ErrorContains(t, err, "REOPENEDSPY_ADMIN_TOKEN_FILE")
}
