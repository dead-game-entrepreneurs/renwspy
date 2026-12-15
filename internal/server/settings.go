package server

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/app"
)

// settings reads the service-specific REOPENEDSPY_* variables during wiring; the
// first invalid one is kept in err (docs/configuration.md lists them all).
type settings struct {
	getenv func(string) (string, bool)
	err    error
}

func (s *settings) raw(name string) (string, bool) {
	v, ok := s.getenv(name)
	return strings.TrimSpace(v), ok && strings.TrimSpace(v) != ""
}

func (s *settings) fail(name, want, got string) {
	if s.err == nil {
		s.err = fmt.Errorf("%s must be %s, not %q", name, want, got)
	}
}

func (s *settings) str(name, def string) string {
	if v, ok := s.raw(name); ok {
		return v
	}
	return def
}

func (s *settings) duration(name string, def time.Duration) time.Duration {
	v, ok := s.raw(name)
	if !ok {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		s.fail(name, "a positive duration such as 90s or 10m", v)
		return def
	}
	return d
}

func (s *settings) integer(name string, def, lo, hi int) int {
	v, ok := s.raw(name)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		s.fail(name, fmt.Sprintf("a number from %d to %d", lo, hi), v)
		return def
	}
	return n
}

func (s *settings) boolean(name string, def bool) bool {
	v, ok := s.raw(name)
	if !ok {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		s.fail(name, "true or false", v)
		return def
	}
	return b
}

// ip reads an optional IPv4 address; the zero Addr means unset.
func (s *settings) ip(name string, def netip.Addr) netip.Addr {
	v, ok := s.raw(name)
	if !ok {
		return def
	}
	a, err := app.ParseIPv4(name, v)
	if err != nil {
		s.fail(name, "an IPv4 address", v)
		return def
	}
	return a
}

// intMap reads "key:value" pairs separated by commas, such as "17:-tk,7:_x";
// nil when unset.
func (s *settings) intMap(name string) map[int]string {
	v, ok := s.raw(name)
	if !ok {
		return nil
	}
	out := map[int]string{}
	for _, pair := range strings.Split(v, ",") {
		k, val, found := strings.Cut(strings.TrimSpace(pair), ":")
		n, err := strconv.Atoi(k)
		if !found || err != nil || n < 0 || val == "" {
			s.fail(name, "comma-separated number:text pairs such as 17:-tk", v)
			return nil
		}
		out[n] = val
	}
	return out
}

// file reads a text file named by a setting, or "" when unset.
func (s *settings) file(name string) string {
	path, ok := s.raw(name)
	if !ok {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		s.fail(name, "a readable file", path)
		return ""
	}
	return string(b)
}
