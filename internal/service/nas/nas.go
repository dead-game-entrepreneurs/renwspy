// Package nas is Nintendo Wi-Fi Connection's account server (NAS) and
// connection test, which DS games call before GameSpy: they create a console
// account, then trade it for a GP pre-auth token; docs/services/nas.md.
package nas

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dead-game-entrepreneurs/renwspy/internal/service"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/accounts"
	"github.com/dead-game-entrepreneurs/renwspy/internal/service/web"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
	wire "github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/nas"
)

// Return codes (returncd) the service sends.
const (
	codeLogin      = "001"
	codeAcctCreate = "002"
	codeSvcLoc     = "007"
	codeWords      = "000"
	codeBadRequest = "103"
)

// Accounts is what the service needs from the accounts service.
type Accounts interface {
	Register(ctx context.Context, r accounts.Registration) (storage.User, storage.Profile, error)
	NewProfile(ctx context.Context, userID int64, nick, uniquenick string, namespaceID int) (storage.Profile, error)
	GenNASTicket(ctx context.Context, profileID int64) (token, challenge string, err error)
}

// Deps are the service's collaborators.
type Deps struct {
	Accounts Accounts
	Store    storage.NAS
}

// Options configure the service.
type Options struct {
	// NamespaceID and PartnerCode scope the GameSpy profiles of consoles
	// (default namespace 16, partner 0).
	NamespaceID, PartnerCode int
	// ServiceToken is svcloc's token (default "renwspy").
	ServiceToken string
	// MaxBody limits request bodies (default 16 KiB).
	MaxBody int64
	// Now is the clock (default time.Now).
	Now func() time.Time
}

// Service is the NAS http.Handler.
type Service struct {
	rt   *service.Runtime
	deps Deps
	opts Options
}

// New returns the service.
func New(rt *service.Runtime, deps Deps, opts Options) *Service {
	if opts.NamespaceID == 0 {
		opts.NamespaceID = 16
	}
	if opts.ServiceToken == "" {
		opts.ServiceToken = "renwspy"
	}
	if opts.MaxBody == 0 {
		opts.MaxBody = 16 << 10
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{rt: rt, deps: deps, opts: opts}
}

// request is a decoded form; values are raw bytes as strings.
type request struct {
	fields map[string]string
	ip     string
}

func (r request) get(k string) string { return r.fields[k] }

// ds reports a DS client: unitcd 0 (a Wii sends 1).
func (r request) ds() bool { return r.get("unitcd") == "0" }

// name decodes a UTF-16 name field.
func (r request) name(k string) string { return wire.UTF16([]byte(r.get(k)), !r.ds()) }

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || (r.URL.Path != "/ac" && r.URL.Path != "/pr") {
		http.NotFound(w, r)
		return
	}
	req, ok := s.parse(w, r)
	if !ok {
		return
	}
	var reply map[string]string
	var status int
	if r.URL.Path == "/pr" {
		reply = s.words(req)
	} else {
		switch action := strings.ToLower(req.get("action")); action {
		case "acctcreate":
			reply, status = s.acctCreate(r.Context(), req)
		case "login":
			reply, status = s.login(r.Context(), req)
		case "svcloc":
			reply = s.svcLoc(req)
		default:
			s.rt.Log.Debug("nas unknown action", "ip", req.ip, "action", action)
			http.Error(w, "unknown action", http.StatusBadRequest)
			return
		}
	}
	if status != 0 {
		http.Error(w, http.StatusText(status), status)
		return
	}
	reply["datetime"] = wire.DateTime(s.opts.Now())
	body := wire.EncodeReply(reply)
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Write(body)
}

// parse decodes the form; keys starting with '_' are dropped (another
// server's extensions).
func (s *Service) parse(w http.ResponseWriter, r *http.Request) (request, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.opts.MaxBody)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return request{}, false
	}
	req := request{fields: map[string]string{}, ip: web.ClientIP(r)}
	for k, vs := range r.PostForm {
		if strings.HasPrefix(k, "_") || len(vs) == 0 {
			continue
		}
		b, err := wire.DecodeValue(vs[0])
		if err != nil {
			s.rt.Log.Debug("nas field undecodable", "ip", req.ip, "field", k)
			http.Error(w, "bad field", http.StatusBadRequest)
			return request{}, false
		}
		req.fields[k] = string(b)
	}
	return req, true
}

func (s *Service) allowed(ip string) bool {
	return s.rt.Access == nil || s.rt.Access.AllowAuthentication(ip)
}

// acctCreate hands out a fresh NWC user ID; the account is stored at its
// first login, as the console sends its password only then.
func (s *Service) acctCreate(ctx context.Context, req request) (map[string]string, int) {
	if !s.allowed(req.ip) {
		s.rt.Log.Warn("nas acctcreate throttled", "ip", req.ip)
		return nil, http.StatusServiceUnavailable
	}
	for range 8 {
		id := randomUserID()
		_, err := s.deps.Store.NASUser(ctx, id)
		if errors.Is(err, storage.ErrNotFound) {
			s.rt.Log.Info("nas account id issued", "ip", req.ip, "nas_userid", id, "gamecd", req.get("gamecd"))
			return map[string]string{"retry": "0", "returncd": codeAcctCreate, "userid": strconv.FormatInt(id, 10)}, 0
		}
		if err != nil {
			s.rt.Log.Warn("nas acctcreate failed", "ip", req.ip, "err", err)
			return nil, http.StatusInternalServerError
		}
	}
	return nil, http.StatusInternalServerError
}

// randomUserID is a random ID from 1 to MaxUserID.
func randomUserID() int64 {
	var b [8]byte
	rand.Read(b[:])
	return int64(binary.LittleEndian.Uint64(b[:])%wire.MaxUserID) + 1
}

// login is a console's sign-in for one game: the NWC account and the game's
// profile are created on first use, then a pre-auth token is issued.
func (s *Service) login(ctx context.Context, req request) (map[string]string, int) {
	bad := map[string]string{"retry": "0", "returncd": codeBadRequest}
	l, reason := s.loginFields(req)
	if reason != "" {
		s.rt.Log.Info("nas login rejected", "ip", req.ip, "nas_userid", req.get("userid"), "gamecd", req.get("gamecd"),
			"reason", reason)
		return bad, 0
	}
	if !s.allowed(req.ip) {
		s.rt.Log.Warn("nas login throttled", "ip", req.ip, "nas_userid", l.id)
		return nil, http.StatusServiceUnavailable
	}
	profileID, created, err := s.profile(ctx, l)
	if errors.Is(err, errPassword) {
		s.rt.Log.Info("nas login rejected", "ip", req.ip, "nas_userid", l.id, "gamecd", l.gamecd, "reason", "password")
		return bad, 0
	}
	var token, challenge string
	if err == nil {
		token, challenge, err = s.deps.Accounts.GenNASTicket(ctx, profileID)
	}
	if err != nil {
		s.rt.Log.Warn("nas login failed", "ip", req.ip, "nas_userid", l.id, "gamecd", l.gamecd, "err", err)
		return nil, http.StatusInternalServerError
	}
	s.rt.Log.Info("nas login", "ip", req.ip, "nas_userid", l.id, "gamecd", l.gamecd, "gsbrcd", l.gsbrcd,
		"profile_id", profileID, "nick", l.nick, "new_profile", created)
	return map[string]string{"retry": "0", "returncd": codeLogin, "locator": "gamespy.com",
		"challenge": challenge, "token": token}, 0
}

// loginFields are a login's checked fields.
type loginFields struct {
	id                         int64
	gamecd, gsbrcd, uniquenick string
	nick, passwordHash         string
}

// loginFields checks a login's fields, or returns why they are refused.
func (s *Service) loginFields(req request) (loginFields, string) {
	var l loginFields
	id, err := strconv.ParseInt(req.get("userid"), 10, 64)
	if err != nil || id < 1 || id > wire.MaxUserID {
		return l, "userid"
	}
	l.id = id
	l.gamecd = req.get("gamecd")
	if len(l.gamecd) != 4 || !printable(l.gamecd) {
		return l, "gamecd"
	}
	if req.get("unitcd") == "" {
		return l, "unitcd"
	}
	// A missing branch code is the game code's first three letters and J.
	l.gsbrcd = req.get("gsbrcd")
	if l.gsbrcd == "" {
		l.gsbrcd = l.gamecd[:3] + "J"
	}
	l.uniquenick = wire.Base32(uint64(id)) + l.gsbrcd
	if len(l.gsbrcd) < 4 || !printable(l.gsbrcd) || !accounts.ValidUniquenick(l.uniquenick, s.opts.NamespaceID) {
		return l, "gsbrcd"
	}
	if req.ds() && req.get("devname") == "" {
		return l, "devname"
	}
	l.nick = nick(req.name("ingamesn"))
	if l.nick == "" {
		l.nick = nick(req.name("devname"))
	}
	if l.nick == "" {
		l.nick = l.uniquenick
	}
	if pw := req.get("passwd"); pw != "" {
		sum := sha256.Sum256([]byte(pw))
		l.passwordHash = hex.EncodeToString(sum[:])
	}
	return l, ""
}

// printable reports visible ASCII without the characters GP lists split on.
func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' || s[i] == '\\' || s[i] == ',' {
			return false
		}
	}
	return true
}

// nick makes a console name a valid GP nick: control characters and
// backslashes become '?', and it is cut to accounts.MaxNick bytes.
func nick(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r < ' ' || r == 0x7f || r == '\\' || r == utf8.RuneError {
			r = '?'
		}
		if b.Len()+utf8.RuneLen(r) > accounts.MaxNick {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

var errPassword = errors.New("nas: password does not match the account")

// profile finds or creates the console's account and the game's profile.
func (s *Service) profile(ctx context.Context, l loginFields) (profileID int64, created bool, err error) {
	nu, err := s.deps.Store.NASUser(ctx, l.id)
	if errors.Is(err, storage.ErrNotFound) {
		return s.createAccount(ctx, l)
	}
	if err != nil {
		return 0, false, err
	}
	if nu.PasswordHash != "" && subtle.ConstantTimeCompare([]byte(nu.PasswordHash), []byte(l.passwordHash)) != 1 {
		return 0, false, errPassword
	}
	np, err := s.deps.Store.NASProfile(ctx, l.id, l.gsbrcd)
	if err == nil {
		return np.ProfileID, false, nil
	}
	if !errors.Is(err, storage.ErrNotFound) {
		return 0, false, err
	}
	p, err := s.deps.Accounts.NewProfile(ctx, nu.UserID, l.nick, l.uniquenick, s.opts.NamespaceID)
	if err != nil {
		return 0, false, err
	}
	return s.link(ctx, l, p.ID)
}

// createAccount makes the GameSpy user and first profile, then the account.
// The GameSpy password is random: consoles sign in to GP with tokens only.
func (s *Service) createAccount(ctx context.Context, l loginFields) (int64, bool, error) {
	var secret [16]byte
	rand.Read(secret[:])
	u, p, err := s.deps.Accounts.Register(ctx, accounts.Registration{
		Email: wire.Base32(uint64(l.id)) + "@nds", PasswordMD5: hex.EncodeToString(secret[:]),
		PartnerCode: s.opts.PartnerCode, Nick: l.nick, Uniquenick: l.uniquenick, NamespaceID: s.opts.NamespaceID,
	})
	if err != nil {
		return 0, false, err
	}
	if _, err := s.deps.Store.CreateNASUser(ctx, storage.NASUser{ID: l.id, UserID: u.ID, PasswordHash: l.passwordHash}); err != nil {
		return 0, false, err
	}
	return s.link(ctx, l, p.ID)
}

func (s *Service) link(ctx context.Context, l loginFields, profileID int64) (int64, bool, error) {
	np, err := s.deps.Store.CreateNASProfile(ctx, storage.NASProfile{NASUserID: l.id, GSBrCD: l.gsbrcd, ProfileID: profileID})
	if errors.Is(err, storage.ErrConflict) {
		// Another login of the same console won the race.
		np, err = s.deps.Store.NASProfile(ctx, l.id, l.gsbrcd)
		return np.ProfileID, false, err
	}
	return np.ProfileID, err == nil, err
}

// svcLoc locates a service: 9000 and 9001 are the download server, which
// renwspy does not run yet; the host is still named so games carry on.
func (s *Service) svcLoc(req request) map[string]string {
	reply := map[string]string{"retry": "0", "returncd": codeSvcLoc, "statusdata": "Y"}
	switch svc := req.get("svc"); svc {
	case "9000":
		reply["token"], reply["svchost"] = s.opts.ServiceToken, "dls1.nintendowifi.net"
	case "9001":
		reply["servicetoken"], reply["svchost"] = s.opts.ServiceToken, "dls1.nintendowifi.net"
	default:
		reply["servicetoken"], reply["svchost"] = s.opts.ServiceToken, "n/a"
	}
	s.rt.Log.Debug("nas svcloc", "ip", req.ip, "svc", req.get("svc"), "gamecd", req.get("gamecd"))
	return reply
}

// words is the profanity check (/pr): every word passes.
func (s *Service) words(req request) map[string]string {
	n := 0
	if w := req.name("words"); w != "" {
		n = strings.Count(w, "\t") + 1
	}
	flags := strings.Repeat("0", n)
	reply := map[string]string{"returncd": codeWords, "prwords": flags}
	for _, region := range []string{"A", "C", "E", "J", "K", "P"} {
		reply["prwords"+region] = flags
	}
	s.rt.Log.Debug("nas word check", "ip", req.ip, "words", n)
	return reply
}
