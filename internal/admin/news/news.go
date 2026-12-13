// Package news is the admin API's news feature (docs/admin-api.md#news-items)
// for games whose news is a list of posts in the news table. Each game module
// supplies a Module: its descriptor and any rules beyond it.
package news

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dead-game-entrepreneurs/reopenedspy/internal/admin"
	"github.com/dead-game-entrepreneurs/reopenedspy/internal/storage"
)

// Feature is the feature's name in capabilities and paths.
const Feature = "news"

// Kinds and charsets of a Descriptor.
const (
	KindPosts     = "posts"
	KindMOTD      = "motd"
	CharsetUTF8   = "utf-8"
	CharsetLatin1 = "latin1"
	CharsetASCII  = "ascii"
	FirstLine     = "first_line"
)

// Descriptor is the news descriptor in GET /capabilities.
type Descriptor struct {
	Kind     string    `json:"kind"`
	Locales  []string  `json:"locales"`
	MaxItems int       `json:"max_items"`
	Dated    bool      `json:"dated"`
	Headline *Headline `json:"headline"`
	Body     Body      `json:"body"`
	Shown    int       `json:"shown"`
	Help     string    `json:"help"`
}

// Headline is a headline the game takes from the body.
type Headline struct {
	Source string `json:"source"`
	Max    int    `json:"max"`
}

// Body is what the game can display.
type Body struct {
	Max       int    `json:"max"`
	Charset   string `json:"charset"`
	Multiline bool   `json:"multiline"`
}

// Module is one game family's news rules; Check, when set, runs after the
// descriptor's own checks.
type Module struct {
	Descriptor Descriptor
	Check      func(locale, body string) error
}

// Item is one news item as the API shows it.
type Item struct {
	ID        string  `json:"id"`
	Locale    string  `json:"locale"`
	Published *string `json:"published"`
	Body      string  `json:"body"`
	UpdatedAt string  `json:"updated_at"`
	UpdatedBy *string `json:"updated_by"`
}

// List is the answer to GET .../news.
type List struct {
	Items []Item `json:"items"`
}

// input is a POST or PUT body; a nil field was not given.
type input struct {
	Published *string `json:"published"`
	Locale    *string `json:"locale"`
	Body      *string `json:"body"`
}

// Store is the news table (storage.News satisfies it).
type Store interface {
	NewsMessages(ctx context.Context, gameID int) ([]storage.NewsMessage, error)
	NewsMessage(ctx context.Context, gameID int, id int64) (storage.NewsMessage, error)
	AddNews(ctx context.Context, m storage.NewsMessage) (storage.NewsMessage, error)
	UpdateNews(ctx context.Context, m storage.NewsMessage) (storage.NewsMessage, error)
	DeleteNews(ctx context.Context, gameID int, id int64) error
}

// Posts is one game's posts, an admin.Feature; Now defaults to time.Now.
type Posts struct {
	Module Module
	GameID int
	Store  Store
	Now    func() time.Time
}

// Descriptor is the game's news descriptor.
func (p *Posts) Descriptor() any { return p.Module.Descriptor }

// List lists every item, newest published first, then newest ID.
func (p *Posts) List(ctx context.Context) (any, error) {
	msgs, err := p.Store.NewsMessages(ctx, p.GameID)
	if err != nil {
		return nil, err
	}
	out := List{Items: make([]Item, 0, len(msgs))}
	for _, m := range msgs {
		out.Items = append(out.Items, p.item(m))
	}
	return out, nil
}

// Create adds a post; published defaults to today (UTC), locale to "".
func (p *Posts) Create(ctx context.Context, w admin.Write) (string, any, error) {
	var in input
	if err := w.Decode(&in); err != nil {
		return "", nil, err
	}
	m := storage.NewsMessage{GameID: p.GameID, Published: p.today(), UpdatedBy: w.Actor}
	if err := p.apply(&m, in); err != nil {
		return "", nil, err
	}
	m, err := p.Store.AddNews(ctx, m)
	if err != nil {
		return "", nil, err
	}
	return strconv.FormatInt(m.ID, 10), p.item(m), nil
}

// Replace replaces a post's published, locale and body; a field left out
// keeps its value. An unknown ID is a 404: posts are created with POST.
func (p *Posts) Replace(ctx context.Context, id string, w admin.Write) (any, error) {
	n, ok := parseID(id)
	if !ok {
		return nil, admin.NotFound("Item")
	}
	var in input
	if err := w.Decode(&in); err != nil {
		return nil, err
	}
	for range 5 { // a write between the read and the update: apply in to the new state
		m, err := p.Store.NewsMessage(ctx, p.GameID, n)
		if err != nil {
			return nil, err
		}
		m.UpdatedBy = w.Actor
		if err := p.apply(&m, in); err != nil {
			return nil, err
		}
		m, err = p.Store.UpdateNews(ctx, m)
		if !errors.Is(err, storage.ErrStale) {
			if err != nil {
				return nil, err
			}
			return p.item(m), nil
		}
	}
	return nil, storage.ErrStale
}

// Delete removes a post.
func (p *Posts) Delete(ctx context.Context, id string, _ admin.Write) error {
	n, ok := parseID(id)
	if !ok {
		return admin.NotFound("Item")
	}
	return p.Store.DeleteNews(ctx, p.GameID, n)
}

// apply validates in and copies it onto m.
func (p *Posts) apply(m *storage.NewsMessage, in input) error {
	d := p.Module.Descriptor
	if in.Published != nil {
		t, err := Published(*in.Published)
		if err != nil {
			return err
		}
		m.Published = t
	}
	if in.Locale != nil {
		if err := CheckLocale(d, *in.Locale); err != nil {
			return err
		}
		m.Locale = *in.Locale
	}
	body := ""
	if in.Body != nil {
		body = *in.Body
	} else if m.ID != 0 {
		body = m.Body
	}
	body = Normalize(body)
	if err := CheckBody(d, body); err != nil {
		return err
	}
	if p.Module.Check != nil {
		if err := p.Module.Check(m.Locale, body); err != nil {
			return err
		}
	}
	m.Body = body
	return nil
}

func (p *Posts) today() time.Time {
	if p.Now == nil {
		return time.Now().UTC()
	}
	return p.Now().UTC()
}

func (p *Posts) item(m storage.NewsMessage) Item {
	it := Item{ID: strconv.FormatInt(m.ID, 10), Locale: m.Locale, Body: m.Body,
		UpdatedAt: m.UpdatedAt.UTC().Truncate(time.Second).Format(time.RFC3339)}
	if p.Module.Descriptor.Dated {
		d := m.Published.Format(time.DateOnly)
		it.Published = &d
	}
	if m.UpdatedBy != "" {
		by := m.UpdatedBy
		it.UpdatedBy = &by
	}
	return it
}

func parseID(id string) (int64, bool) {
	n, err := strconv.ParseInt(id, 10, 64)
	return n, err == nil && n > 0 && strconv.FormatInt(n, 10) == id
}

// Normalize is the contract's normalization: CRLF to LF, surrounding
// whitespace trimmed.
func Normalize(body string) string {
	return strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
}

// Published reads a YYYY-MM-DD date from 2000 on, the range the news table
// and Black Hawk Down's list accept.
func Published(v string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return time.Time{}, admin.Invalid("published", "The date %q is not YYYY-MM-DD.", v)
	}
	if t.Year() < 2000 {
		return time.Time{}, admin.Invalid("published", "The date must be in 2000 or later.")
	}
	return t, nil
}

// CheckLocale accepts "" (every language) or one of the descriptor's locales.
func CheckLocale(d Descriptor, locale string) error {
	if locale == "" {
		return nil
	}
	for _, l := range d.Locales {
		if l == locale {
			return nil
		}
	}
	if len(d.Locales) == 0 {
		return admin.Invalid("locale", "This game shows one text to every language; leave the language empty.")
	}
	return admin.Invalid("locale", "This game has no language %q; use one of: %s.", locale, strings.Join(d.Locales, ", "))
}

// CheckBody applies the descriptor to a normalized body: not empty, at most
// Body.Max characters, only characters of its charset, no control characters
// but line breaks (when multiline), and a headline that fits.
func CheckBody(d Descriptor, body string) error {
	if body == "" {
		return admin.Invalid("body", "The message is empty.")
	}
	if n := utf8.RuneCountInString(body); d.Body.Max > 0 && n > d.Body.Max {
		return admin.Invalid("body", "The message is %d characters; this game shows %d.", n, d.Body.Max)
	}
	for _, r := range body {
		switch {
		case r == '\n' && !d.Body.Multiline:
			return admin.Invalid("body", "This game shows one line; remove the line breaks.")
		case r == '\n':
		case r == utf8.RuneError:
			return admin.Invalid("body", "The message is not valid UTF-8.")
		case unicode.IsControl(r):
			return admin.Invalid("body", "The message contains the control character %U, which this game cannot show.", r)
		case d.Body.Charset == CharsetLatin1 && r > 0xff:
			return admin.Invalid("body", "The message contains %s, which this game cannot show: it shows Latin-1 characters only.", describe(r))
		case d.Body.Charset == CharsetASCII && r > 0x7e:
			return admin.Invalid("body", "The message contains %s, which this game cannot show: it shows ASCII characters only.", describe(r))
		}
	}
	if h := d.Headline; h != nil && h.Source == FirstLine && h.Max > 0 {
		line, _, _ := strings.Cut(body, "\n")
		if n := utf8.RuneCountInString(strings.TrimSpace(line)); n > h.Max {
			return admin.Invalid("body", "The headline is %d characters; this game shows %d.", n, h.Max)
		}
	}
	return nil
}

// describe names a character for the admin: “€” (U+20AC).
func describe(r rune) string {
	if unicode.IsPrint(r) {
		return fmt.Sprintf("“%c” (%U)", r, r)
	}
	return fmt.Sprintf("%U", r)
}
