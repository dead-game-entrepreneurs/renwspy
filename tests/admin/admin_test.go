package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/internal/admin"
	"github.com/dead-game-entrepreneurs/renwspy/internal/admin/news"
	"github.com/dead-game-entrepreneurs/renwspy/internal/catalog"
	"github.com/dead-game-entrepreneurs/renwspy/internal/games/blkhwkdnps2"
	"github.com/dead-game-entrepreneurs/renwspy/internal/games/kombat"
	"github.com/dead-game-entrepreneurs/renwspy/internal/games/mkarmps2"
	"github.com/dead-game-entrepreneurs/renwspy/internal/games/mkdeceptionps2"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

const token = "test-token-0123456789abcdef-0123456789"

type fixture struct {
	store *storage.Memory
	api   http.Handler
	site  http.Handler
	logs  *bytes.Buffer
}

// setup registers the Mortal Kombat games' and Black Hawk Down's news, as
// the server does, and serves the games' own news routes from the same store.
func setup(t *testing.T, tok string) *fixture {
	t.Helper()
	f := &fixture{store: storage.NewMemory(), logs: &bytes.Buffer{}}
	reg := admin.NewRegistry(catalog.MustLoad())
	for _, features := range []map[int]*news.Posts{
		mkarmps2.Game.NewsFeatures(f.store), mkdeceptionps2.Game.NewsFeatures(f.store), blkhwkdnps2.NewsFeatures(f.store),
	} {
		for id, feat := range features {
			require.NoError(t, reg.Add(id, news.Feature, feat))
		}
	}
	require.Error(t, reg.Add(mkarmps2.GameID, news.Feature, mkarmps2.Game.NewsFeatures(f.store)[mkarmps2.GameID]), "twice")
	log := slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.api = admin.NewHandler(tok, "renwspy", reg, log)
	f.site = web.NewMux(nil, web.DefaultRoutes(web.Handlers{Extra: []web.Route{
		{Name: "news", Hosts: blkhwkdnps2.NewsHosts, Handler: blkhwkdnps2.NewNews(nil, f.store)},
		{Name: "mkarmps2", Hosts: web.GameStatsHosts, Prefixes: mkarmps2.Game.PrefixList(),
			Handler: kombat.NewSite(mkarmps2.Game, nil, f.store, nil)},
	}})...)
	return f
}

type answer struct {
	code   int
	header http.Header
	raw    string
	json   map[string]any
}

// errorOf is an error answer's code and field.
func (a answer) errorOf() (string, string) {
	e, _ := a.json["error"].(map[string]any)
	code, _ := e["code"].(string)
	field, _ := e["field"].(string)
	return code, field
}

func (a answer) message() string {
	e, _ := a.json["error"].(map[string]any)
	m, _ := e["message"].(string)
	return m
}

func (a answer) items() []map[string]any {
	var out []map[string]any
	for _, it := range a.json["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

// call sends a request from loopback with the token and an actor; headers
// override or (with "") drop them.
func (f *fixture) call(t *testing.T, method, path, body string, headers ...string) answer {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:18120"+admin.Base+path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:40000"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Revival-Actor", "editor-one")
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i+1] == "" {
			req.Header.Del(headers[i])
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	a := answer{code: rec.Code, header: rec.Header(), raw: rec.Body.String()}
	if rec.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &a.json), rec.Body.String())
	}
	if rec.Code != http.StatusNoContent {
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	}
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	return a
}

// game fetches a path from the games' own routes, as a console does.
func (f *fixture) game(t *testing.T, url string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "GameSpyHTTP/1.0")
	rec := httptest.NewRecorder()
	f.site.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Body)
	return rec.Code, string(body)
}

func TestOffWithoutToken(t *testing.T) {
	f := setup(t, "")
	for _, path := range []string{"/capabilities", "/games/mkarmps2/news", "/nope", ""} {
		a := f.call(t, http.MethodGet, path, "")
		require.Equal(t, http.StatusNotFound, a.code, path)
		code, _ := a.errorOf()
		require.Equal(t, "not_found", code)
	}
}

func TestToken(t *testing.T) {
	f := setup(t, token)
	for name, auth := range map[string]string{"none": "", "wrong": "Bearer " + strings.Repeat("x", len(token)),
		"prefix": "Bearer " + token[:len(token)-1], "not bearer": "Basic " + token} {
		a := f.call(t, http.MethodGet, "/capabilities", "", "Authorization", auth)
		require.Equal(t, http.StatusUnauthorized, a.code, name)
		code, _ := a.errorOf()
		require.Equal(t, "unauthorized", code, name)
	}
	require.Equal(t, http.StatusUnauthorized, f.call(t, http.MethodGet, "/games/nosuchgame/news", "", "Authorization", "").code,
		"the token is checked before anything is revealed")
	require.Equal(t, http.StatusOK, f.call(t, http.MethodGet, "/capabilities", "").code)

	req := httptest.NewRequest(http.MethodGet, admin.Base+"/capabilities", nil)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code, "only loopback clients, whatever the bind address")
}

func TestLoadToken(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		path := dir + "/token"
		require.NoError(t, writeFile(path, s))
		return path
	}
	got, err := admin.LoadToken(write("  " + token + "\n"))
	require.NoError(t, err)
	require.Equal(t, token, got, "trimmed")
	_, err = admin.LoadToken(write(strings.Repeat("a", 31) + "\n"))
	require.Error(t, err, "shorter than 32")
	_, err = admin.LoadToken(dir + "/missing")
	require.Error(t, err)
}

func TestCapabilities(t *testing.T) {
	f := setup(t, token)
	a := f.call(t, http.MethodGet, "/capabilities", "")
	require.Equal(t, http.StatusOK, a.code)
	require.Equal(t, "revival-admin/v1", a.json["schema"])
	require.Equal(t, "renwspy", a.json["service"])
	var slugs []string
	games := map[string]map[string]any{}
	for _, g := range a.json["games"].([]any) {
		g := g.(map[string]any)
		slugs = append(slugs, g["slug"].(string))
		games[g["slug"].(string)] = g
		require.Equal(t, "PS2", g["platform"])
		require.Equal(t, []string{"news"}, keys(g["features"].(map[string]any)))
	}
	require.Equal(t, []string{"blkhwkdnps2", "blkhwkdntsps2", "mkarmpalps2", "mkarmps2", "mkdeceppalps2", "mkdeceptionps2"}, slugs)

	mk := games["mkarmps2"]["features"].(map[string]any)["news"]
	require.JSONEq(t, `{"kind":"posts","locales":[],"max_items":0,"dated":true,
		"headline":{"source":"first_line","max":19},"body":{"max":4096,"charset":"latin1","multiline":true},
		"shown":10,"help":"`+kombat.NewsModule.Descriptor.Help+`"}`, marshal(t, mk))
	bhd := games["blkhwkdntsps2"]["features"].(map[string]any)["news"]
	require.JSONEq(t, `{"kind":"posts","locales":["english","french","german","italian","spanish","russian","japanese"],
		"max_items":0,"dated":true,"headline":null,"body":{"max":20480,"charset":"latin1","multiline":true},
		"shown":32,"help":"`+blkhwkdnps2.NewsModule.Descriptor.Help+`"}`, marshal(t, bhd))
	require.Equal(t, "Mortal Kombat: Armageddon", games["mkarmps2"]["name"], "as in the stats document")
}

func TestActorRequired(t *testing.T) {
	f := setup(t, token)
	for _, actor := range []string{"", "   ", strings.Repeat("a", 255), "two\nlines"} {
		for _, c := range []struct{ method, path string }{
			{http.MethodPost, "/games/mkarmps2/news"}, {http.MethodPut, "/games/mkarmps2/news/1"},
			{http.MethodDelete, "/games/mkarmps2/news/1"},
		} {
			a := f.call(t, c.method, c.path, `{"body":"HELLO"}`, "X-Revival-Actor", actor)
			require.Equal(t, http.StatusBadRequest, a.code, "%s %q", c.method, actor)
			code, _ := a.errorOf()
			require.Equal(t, "bad_request", code)
		}
	}
	msgs, _ := f.store.NewsMessages(context.Background(), mkarmps2.GameID)
	require.Empty(t, msgs)
	require.Equal(t, http.StatusOK, f.call(t, http.MethodGet, "/games/mkarmps2/news", "", "X-Revival-Actor", "").code,
		"reads need no actor")
	require.Equal(t, http.StatusCreated, f.call(t, http.MethodPost, "/games/mkarmps2/news", `{"body":"HELLO"}`,
		"X-Revival-Actor", strings.Repeat("a", 254)).code)
}

func TestRequestErrors(t *testing.T) {
	f := setup(t, token)
	for _, c := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodPost, "/games/mkarmps2/news", `{"body":"HELLO","color":"red"}`, 400, "bad_request"},
		{http.MethodPost, "/games/mkarmps2/news", `{"body":`, 400, "bad_request"},
		{http.MethodPost, "/games/mkarmps2/news", `{"body":"A"} {"body":"B"}`, 400, "bad_request"},
		{http.MethodPost, "/games/mkarmps2/news", `{"body":"` + strings.Repeat("a", admin.MaxBody) + `"}`, 400, "bad_request"},
		{http.MethodGet, "/games/nosuchgame/news", "", 404, "not_found"},
		{http.MethodGet, "/games/ut2004/news", "", 404, "not_found"},
		{http.MethodGet, "/games/mkarmps2/bans", "", 404, "not_found"},
		{http.MethodGet, "/games/mkarmps2/news/extra/path", "", 404, "not_found"},
		{http.MethodGet, "/games/mkarmps2/news/1", "", 405, "not_allowed"},
		{http.MethodPatch, "/games/mkarmps2/news/1", `{}`, 405, "not_allowed"},
		{http.MethodPut, "/games/mkarmps2/news", `{}`, 405, "not_allowed"},
		{http.MethodPost, "/capabilities", `{}`, 405, "not_allowed"},
	} {
		a := f.call(t, c.method, c.path, c.body)
		require.Equal(t, c.status, a.code, "%s %s", c.method, c.path)
		code, _ := a.errorOf()
		require.Equal(t, c.code, code, "%s %s", c.method, c.path)
		require.NotEmpty(t, a.message())
	}
	msgs, _ := f.store.NewsMessages(context.Background(), mkarmps2.GameID)
	require.Empty(t, msgs, "nothing stored")
}

func TestMortalKombatNews(t *testing.T) {
	f := setup(t, token)
	today := time.Now().UTC().Format(time.DateOnly)
	a := f.call(t, http.MethodPost, "/games/mkarmps2/news", `{"body":"  TOURNAMENT\r\nFriday at the Café.  "}`)
	require.Equal(t, http.StatusCreated, a.code, a.raw)
	first := a.json
	require.Equal(t, "TOURNAMENT\nFriday at the Café.", first["body"], "normalized")
	require.Equal(t, today, first["published"], "today by default")
	require.Equal(t, "", first["locale"])
	require.Equal(t, "editor-one", first["updated_by"])
	_, err := time.Parse(time.RFC3339, first["updated_at"].(string))
	require.NoError(t, err)
	id1 := first["id"].(string)

	a = f.call(t, http.MethodPost, "/games/mkarmps2/news", `{"published":"2026-12-01","locale":"","body":"OLDER NEWS"}`)
	require.Equal(t, http.StatusCreated, a.code, a.raw)
	id2 := a.json["id"].(string)
	// A row written by renwspy-news: no locale, no admin.
	cli, err := f.store.AddNews(context.Background(), storage.NewsMessage{GameID: mkarmps2.GameID,
		Published: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Body: "FROM THE CLI"})
	require.NoError(t, err)

	items := f.call(t, http.MethodGet, "/games/mkarmps2/news", "").items()
	require.Len(t, items, 3)
	require.Equal(t, []any{id1, itoa(cli.ID), id2}, []any{items[0]["id"], items[1]["id"], items[2]["id"]},
		"newest published first, then newest id")
	require.Nil(t, items[1]["updated_by"], "the CLI's row")
	require.Empty(t, f.call(t, http.MethodGet, "/games/mkarmpalps2/news", "").items(), "PAL is its own game")

	// The game sees each change at once.
	_, idx := f.game(t, "http://gamestats.gamespy.com/mkarmps2//news/news.html")
	require.Contains(t, idx, `subject="TOURNAMENT"`)
	require.Contains(t, idx, `file="msg`+id1+`.txt"`)
	code, body := f.game(t, "http://gamestats.gamespy.com/mkarmps2/news/msg"+id1+".txt")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "TOURNAMENT\nFriday at the Caf\xe9.", body, "Latin-1 bytes")

	a = f.call(t, http.MethodPut, "/games/mkarmps2/news/"+id1, `{"published":"2026-12-24","body":"FINALS\nSaturday."}`,
		"X-Revival-Actor", "editor-two")
	require.Equal(t, http.StatusOK, a.code, a.raw)
	require.Equal(t, "2026-12-24", a.json["published"])
	require.Equal(t, "FINALS\nSaturday.", a.json["body"])
	require.Equal(t, "editor-two", a.json["updated_by"])
	_, idx = f.game(t, "http://gamestats.gamespy.com/mkarmps2//news/news.html")
	require.Contains(t, idx, `subject="FINALS" date="12/24/26"`)
	_, body = f.game(t, "http://gamestats.gamespy.com/mkarmps2/news/msg"+id1+".txt")
	require.Equal(t, "FINALS\nSaturday.", body)

	a = f.call(t, http.MethodPut, "/games/mkarmps2/news/"+itoa(cli.ID), `{"body":"CLI ROW EDITED"}`)
	require.Equal(t, http.StatusOK, a.code, "a CLI row is edited like any other")
	require.Equal(t, "2026-12-01", a.json["published"], "a field left out keeps its value")

	// Posts are created with POST only: PUT never creates.
	for _, id := range []string{"999", "0", "-1", "01", "abc", id1 + "x"} {
		a = f.call(t, http.MethodPut, "/games/mkarmps2/news/"+id, `{"body":"NEW"}`)
		require.Equal(t, http.StatusNotFound, a.code, id)
	}
	require.Equal(t, http.StatusNotFound, f.call(t, http.MethodPut, "/games/mkarmpalps2/news/"+id1, `{"body":"X"}`).code,
		"another game's item")
	require.Equal(t, http.StatusNotFound, f.call(t, http.MethodDelete, "/games/mkarmpalps2/news/"+id1, "").code)

	a = f.call(t, http.MethodDelete, "/games/mkarmps2/news/"+id1, "")
	require.Equal(t, http.StatusNoContent, a.code)
	require.Empty(t, a.raw)
	require.Equal(t, http.StatusNotFound, f.call(t, http.MethodDelete, "/games/mkarmps2/news/"+id1, "").code)
	code, _ = f.game(t, "http://gamestats.gamespy.com/mkarmps2/news/msg"+id1+".txt")
	require.Equal(t, http.StatusNotFound, code)

	for _, id := range []string{id2, itoa(cli.ID)} {
		require.Equal(t, http.StatusNoContent, f.call(t, http.MethodDelete, "/games/mkarmps2/news/"+id, "").code)
	}
	_, idx = f.game(t, "http://gamestats.gamespy.com/mkarmps2//news/news.html")
	require.Contains(t, idx, `file="msg0.txt"`, "no items: the built-in welcome")
}

func TestMortalKombatRules(t *testing.T) {
	f := setup(t, token)
	for _, c := range []struct {
		body, field, message string
	}{
		{`{"body":"` + strings.Repeat("H", 20) + `\nrest"}`, "body", "The headline is 20 characters; this game shows 19."},
		{`{"body":"PRICE\nOnly 5 €."}`, "body", "“€” (U+20AC)"},
		{`{"body":"MOJI\n` + "\U0001F600" + `"}`, "body", "U+1F600"},
		{`{"body":"TAB\there"}`, "body", "U+0009"},
		{`{"body":"  \r\n "}`, "body", "empty"},
		{`{}`, "body", "empty"},
		{`{"body":"` + strings.Repeat("a", 4097) + `"}`, "body", "4097 characters"},
		{`{"body":"HELLO","locale":"french"}`, "locale", "one text"},
		{`{"body":"HELLO","published":"24/12/2026"}`, "published", "YYYY-MM-DD"},
		{`{"body":"HELLO","published":"1999-12-31"}`, "published", "2000"},
	} {
		a := f.call(t, http.MethodPost, "/games/mkdeceptionps2/news", c.body)
		require.Equal(t, http.StatusUnprocessableEntity, a.code, c.body)
		code, field := a.errorOf()
		require.Equal(t, "invalid", code)
		require.Equal(t, c.field, field, c.body)
		require.Contains(t, a.message(), c.message)
	}
	msgs, _ := f.store.NewsMessages(context.Background(), mkdeceptionps2.GameID)
	require.Empty(t, msgs)

	a := f.call(t, http.MethodPost, "/games/mkdeceptionps2/news", `{"body":"`+strings.Repeat("H", 19)+`\nÿ fits"}`)
	require.Equal(t, http.StatusCreated, a.code, "19 Latin-1 characters fit")
	a = f.call(t, http.MethodPut, "/games/mkdeceptionps2/news/"+a.json["id"].(string), `{"body":"€"}`)
	require.Equal(t, http.StatusUnprocessableEntity, a.code, "edits are checked too")
}

func TestBlackHawkDownLanguages(t *testing.T) {
	f := setup(t, token)
	post := func(game, body string) string {
		a := f.call(t, http.MethodPost, "/games/"+game+"/news", body)
		require.Equal(t, http.StatusCreated, a.code, a.raw)
		return a.json["id"].(string)
	}
	list := func(lang string) string {
		code, body := f.game(t, "http://www.novalogic.com/rebellion/"+lang+"/bhdannounce.txt")
		require.Equal(t, http.StatusOK, code)
		return body
	}
	all := post("blkhwkdnps2", `{"published":"2026-12-20","body":"SERVER NIGHT\nEveryone welcome."}`)
	require.Contains(t, list("en"), ",msg"+all+".txt\r\n", "the server ends lines with CRLF itself")

	fr := post("blkhwkdnps2", `{"published":"2026-12-21","locale":"french","body":"SOIRÉE\nTout le monde."}`)
	for _, lang := range []string{"fr"} {
		body := list(lang)
		require.Contains(t, body, "msg"+fr+".txt", lang)
		require.NotContains(t, body, "msg"+all+".txt", "a language with its own posts sees only those")
	}
	for _, lang := range []string{"en", "am", "ge", "it", "sp", "ru", "jp", "xx"} {
		body := list(lang)
		require.Contains(t, body, "msg"+all+".txt", lang)
		require.NotContains(t, body, "msg"+fr+".txt", lang)
	}
	en := post("blkhwkdnps2", `{"published":"2026-12-22","locale":"english","body":"ENGLISH ONLY"}`)
	require.Contains(t, list("am"), "msg"+en+".txt", "am is American English")
	require.NotContains(t, list("ge"), "msg"+en+".txt")

	code, body := f.game(t, "http://www.novalogic.com/rebellion/fr/msg"+fr+".txt")
	require.Equal(t, http.StatusOK, code)
	require.Contains(t, body, "\xff\xfe", "UTF-16LE with a byte order mark")

	// Team Sabre is its own game; with nothing stored it shows the welcome.
	code, body = f.game(t, "http://www.novalogic.com/rebellion/teamsabre/fr/msglist.txt")
	require.Equal(t, http.StatusOK, code)
	require.Contains(t, body, "msg0.txt")

	// Moving the French post to every language: French falls back to the default.
	a := f.call(t, http.MethodPut, "/games/blkhwkdnps2/news/"+fr, `{"locale":""}`)
	require.Equal(t, http.StatusOK, a.code, a.raw)
	require.Equal(t, "SOIRÉE\nTout le monde.", a.json["body"])
	require.Contains(t, list("fr"), "msg"+all+".txt")
	require.Contains(t, list("ge"), "msg"+fr+".txt")

	for _, c := range []struct{ body, field string }{
		{`{"body":"HELLO","locale":"klingon"}`, "locale"},
		{`{"body":"HELLO","locale":"en"}`, "locale"},
		{`{"body":"LINE\rBREAK"}`, "body"},
		{`{"body":"ПРИВЕТ"}`, "body"},
		{`{"body":"` + strings.Repeat("a", blkhwkdnps2.MaxBody+1) + `"}`, "body"},
	} {
		a := f.call(t, http.MethodPost, "/games/blkhwkdntsps2/news", c.body)
		require.Equal(t, http.StatusUnprocessableEntity, a.code, c.body)
		_, field := a.errorOf()
		require.Equal(t, c.field, field, c.body)
	}
	a = f.call(t, http.MethodPost, "/games/blkhwkdntsps2/news", `{"body":"`+strings.Repeat("A", 40)+` LONG FIRST LINE"}`)
	require.Equal(t, http.StatusCreated, a.code, "no headline limit: the list shows the start of the body")
}

func TestChangesAreLoggedWithoutText(t *testing.T) {
	f := setup(t, token)
	const secret = "UNIQUE-BODY-TEXT"
	a := f.call(t, http.MethodPost, "/games/blkhwkdnps2/news", `{"body":"`+secret+` ONE"}`)
	require.Equal(t, http.StatusCreated, a.code)
	id := a.json["id"].(string)
	require.Equal(t, http.StatusOK, f.call(t, http.MethodPut, "/games/blkhwkdnps2/news/"+id, `{"body":"`+secret+` TWO"}`).code)
	require.Equal(t, http.StatusUnprocessableEntity, f.call(t, http.MethodPut, "/games/blkhwkdnps2/news/"+id, `{"body":"`+secret+` €"}`).code)
	require.Equal(t, http.StatusNoContent, f.call(t, http.MethodDelete, "/games/blkhwkdnps2/news/"+id, "").code)
	f.call(t, http.MethodGet, "/games/blkhwkdnps2/news", "")

	require.NotContains(t, f.logs.String(), secret)
	var actions []string
	for line := range strings.SplitSeq(strings.TrimSpace(f.logs.String()), "\n") {
		var rec map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &rec))
		require.Equal(t, "admin change", rec["msg"])
		require.Equal(t, "INFO", rec["level"])
		require.Equal(t, "editor-one", rec["actor"])
		require.Equal(t, "blkhwkdnps2", rec["game"])
		require.Equal(t, "news", rec["feature"])
		require.Equal(t, id, rec["id"])
		actions = append(actions, rec["action"].(string))
	}
	require.Equal(t, []string{"create", "update", "delete"}, actions, "one line per change; refused ones and reads log nothing")
}

func writeFile(path, s string) error { return os.WriteFile(path, []byte(s), 0o600) }

func keys(m map[string]any) []string { return slices.Sorted(maps.Keys(m)) }

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
