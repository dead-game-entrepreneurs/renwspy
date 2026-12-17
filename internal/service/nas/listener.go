package nas

import (
	"bufio"
	"bytes"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service"
	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/sslv3"
)

// maxHead bounds the request head read before the Host fix-up.
const maxHead = 16 << 10

// proxyTimeout bounds the wait for a PROXY line.
const proxyTimeout = 10 * time.Second

// ListenerOptions shape NewListener's connections.
type ListenerOptions struct {
	// SSL wraps connections in SSL 3.0; nil serves plain HTTP.
	SSL *sslv3.Config
	// Admit admits the client address; nil admits all.
	Admit service.Admit
	// ProxyProtocol reads a PROXY protocol v1 line first, from a local
	// proxy such as nginx stream; the client address is the line's.
	ProxyProtocol bool
}

// NewListener drops DWC's second Host header from each connection's first
// request head; serve it without keep-alives (docs/services/nas.md).
func NewListener(inner net.Listener, opts ListenerOptions) net.Listener {
	return &listener{Listener: inner, opts: opts}
}

type listener struct {
	net.Listener
	opts ListenerOptions
}

// Accept does no I/O: the PROXY line and admission wait for the first
// RemoteAddr or Read, on the connection's own goroutine.
func (l *listener) Accept() (net.Conn, error) {
	raw, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	p := &peerConn{Conn: raw, opts: l.opts}
	if l.opts.ProxyProtocol {
		p.r = bufio.NewReaderSize(raw, 256)
	}
	var c net.Conn = p
	if l.opts.SSL != nil {
		c = sslv3.Server(p, l.opts.SSL)
	}
	return &conn{Conn: c}, nil
}

var errRefused = errors.New("nas: connection refused")

// peerConn is the raw connection with its client address resolved once.
type peerConn struct {
	net.Conn
	opts    ListenerOptions
	r       *bufio.Reader
	once    sync.Once
	addr    net.Addr
	err     error
	release func()
	closed  sync.Once
}

func (p *peerConn) resolve() error {
	p.once.Do(func() {
		p.addr = p.Conn.RemoteAddr()
		if p.r != nil {
			p.Conn.SetReadDeadline(time.Now().Add(proxyTimeout))
			addr, err := readProxyLine(p.r)
			p.Conn.SetReadDeadline(time.Time{})
			if err != nil {
				p.err = err
				return
			}
			if addr != nil {
				p.addr = addr
			}
		}
		if p.opts.Admit != nil {
			host, _, _ := net.SplitHostPort(p.addr.String())
			release, ok := p.opts.Admit(host)
			if !ok {
				p.err = errRefused
				return
			}
			p.release = release
		}
	})
	return p.err
}

func (p *peerConn) RemoteAddr() net.Addr {
	p.resolve()
	return p.addr
}

func (p *peerConn) Read(b []byte) (int, error) {
	if err := p.resolve(); err != nil {
		return 0, err
	}
	if p.r != nil {
		return p.r.Read(b)
	}
	return p.Conn.Read(b)
}

func (p *peerConn) Close() error {
	p.closed.Do(func() {
		if p.release != nil {
			p.release()
		}
	})
	return p.Conn.Close()
}

// readProxyLine reads "PROXY TCP4|TCP6 src dst sport dport\r\n"; UNKNOWN
// returns a nil address (keep the peer's).
func readProxyLine(r *bufio.Reader) (net.Addr, error) {
	if b, err := r.Peek(6); err != nil || string(b) != "PROXY " {
		return nil, errors.New("nas: no PROXY protocol line")
	}
	line, err := r.ReadSlice('\n')
	if err != nil || len(line) > 107 || !bytes.HasSuffix(line, []byte("\r\n")) {
		return nil, errors.New("nas: no PROXY protocol line")
	}
	f := strings.Fields(string(line))
	if len(f) >= 2 && f[0] == "PROXY" && f[1] == "UNKNOWN" {
		return nil, nil
	}
	if len(f) != 6 || f[0] != "PROXY" || (f[1] != "TCP4" && f[1] != "TCP6") {
		return nil, errors.New("nas: malformed PROXY protocol line")
	}
	ap, err := netip.ParseAddrPort(net.JoinHostPort(f[2], f[4]))
	if err != nil {
		return nil, errors.New("nas: malformed PROXY protocol address")
	}
	return net.TCPAddrFromAddrPort(ap), nil
}

// conn rewrites the first request head on its way in.
type conn struct {
	net.Conn
	fixed   bool
	pending []byte
}

func (c *conn) Read(b []byte) (int, error) {
	if !c.fixed {
		c.fixed = true
		head, err := c.readHead()
		c.pending = dropRepeatedHost(head)
		if len(c.pending) == 0 && err != nil {
			return 0, err
		}
	}
	if len(c.pending) > 0 {
		n := copy(b, c.pending)
		c.pending = c.pending[n:]
		return n, nil
	}
	return c.Conn.Read(b)
}

// readHead reads up to the blank line ending the head (or maxHead bytes);
// what follows it in the last read is kept.
func (c *conn) readHead() ([]byte, error) {
	buf := make([]byte, 0, 1024)
	tmp := make([]byte, 1024)
	for len(buf) < maxHead && !bytes.Contains(buf, []byte("\r\n\r\n")) {
		n, err := c.Conn.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			return buf, err
		}
	}
	return buf, nil
}

// dropRepeatedHost removes Host header lines after the first from the head
// in b; the body after the head is untouched.
func dropRepeatedHost(b []byte) []byte {
	end := bytes.Index(b, []byte("\r\n\r\n"))
	if end < 0 {
		return b
	}
	lines := bytes.Split(b[:end], []byte("\r\n"))
	out := make([]byte, 0, len(b))
	seen := false
	for i, line := range lines {
		if i > 0 && len(line) > 5 && bytes.EqualFold(line[:5], []byte("host:")) {
			if seen {
				continue
			}
			seen = true
		}
		out = append(out, line...)
		out = append(out, '\r', '\n')
	}
	return append(out, b[end+2:]...)
}
