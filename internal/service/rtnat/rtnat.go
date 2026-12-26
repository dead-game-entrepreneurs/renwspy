// Package rtnat tells games using the RT network library (rt_comm) their
// public address, on UDP 10070. docs/services/rtnat.md describes it.
package rtnat

import (
	"context"
	"encoding/binary"
	"errors"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service"
)

// Port is the UDP port the library's clients ask.
const Port = 10070

const (
	requestLen = 4
	// lookup is a request's third byte, keepalive its fourth; clients never
	// write the other bytes, so they hold any value.
	lookup    = 0xe4
	keepalive = 0xd4
)

// Service is the address lookup service of one runtime.
type Service struct {
	rt *service.Runtime
}

// New returns the service.
func New(rt *service.Runtime) *Service { return &Service{rt: rt} }

// Name is the listener's name.
func (s *Service) Name() string { return "rtnat" }

// Handle is the service's UDPHandler: a lookup gets the sender's IPv4 address
// and big-endian port, a keepalive nothing.
func (s *Service) Handle(_ context.Context, d service.Datagram) error {
	switch {
	case len(d.Data) != requestLen:
		return errors.New("bad length")
	case d.Data[2] == lookup:
	case d.Data[3] == keepalive:
		return nil
	default:
		return errors.New("unknown request")
	}
	if !d.From.Addr().Is4() {
		return errors.New("not an IPv4 client")
	}
	ip := d.From.Addr().As4()
	s.rt.Log.Debug("address lookup answered", "ip", d.From.Addr().String(), "port", int(d.From.Port()))
	return d.Reply(binary.BigEndian.AppendUint16(ip[:], d.From.Port()))
}
