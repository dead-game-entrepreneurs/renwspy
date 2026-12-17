package nas

import (
	"net/http"
	"strconv"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web"
)

// conntestPage is the page consoles fetch; they check the status and the
// X-Organization header (docs/services/nas.md#connection-test).
const conntestPage = `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
<title>HTML Page</title>
</head>
<body bgcolor="#FFFFFF">
This is test.html page
</body>
</html>
`

// Conntest answers the connection test a console runs before any game.
type Conntest struct{ rt *service.Runtime }

// NewConntest returns the handler.
func NewConntest(rt *service.Runtime) *Conntest { return &Conntest{rt: rt} }

func (c *Conntest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	c.rt.Log.Debug("nas connection test", "ip", web.ClientIP(r), "path", r.URL.Path)
	w.Header().Set("Content-Type", "text/html")
	w.Header().Set("X-Organization", "Nintendo")
	w.Header().Set("Content-Length", strconv.Itoa(len(conntestPage)))
	if r.Method == http.MethodGet {
		w.Write([]byte(conntestPage))
	}
}
