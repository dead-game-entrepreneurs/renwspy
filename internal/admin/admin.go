// Package admin serves the revival admin API (docs/admin-api.md) on the
// loopback HTTP listener: it checks the token and the actor, routes each call
// to a feature a game module registered, and logs every change. Features own
// their descriptors, validation and storage.
package admin

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dead-game-entrepreneurs/renwspy/internal/catalog"
	"github.com/dead-game-entrepreneurs/renwspy/internal/storage"
)

// Contract constants (docs/admin-api.md#transport).
const (
	Base        = "/api/admin/v1"
	Schema      = "revival-admin/v1"
	ActorHeader = "X-Revival-Actor"
	MinToken    = 32
	MaxBody     = 64 << 10
	MaxActor    = 254
)

// Error is a non-2xx answer: its status, code, and the message and field the
// hub shows the admin.
type Error struct {
	Status  int
	Code    string
	Message string
	Field   string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Invalid is a 422: the game's rules reject field.
func Invalid(field, format string, args ...any) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "invalid", Message: fmt.Sprintf(format, args...), Field: field}
}

// NotFound is a 404 for an unknown game, feature or item.
func NotFound(what string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "not_found", Message: what + " not found."}
}

// NotAllowed is a 405: the feature does not support the call.
func NotAllowed(message string) *Error {
	return &Error{Status: http.StatusMethodNotAllowed, Code: "not_allowed", Message: message}
}

// BadRequest is a 400.
func BadRequest(message string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "bad_request", Message: message}
}

// Write is one change request: who makes it and its JSON body.
type Write struct {
	Actor string
	body  []byte
}

// Decode reads the body into v; malformed JSON, unknown fields and trailing
// data are a 400.
func (w Write) Decode(v any) error {
	dec := json.NewDecoder(strings.NewReader(string(w.body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return BadRequest("The request body is not valid JSON for this call: " + err.Error())
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return BadRequest("The request body has data after its JSON object.")
	}
	return nil
}

// Feature is one game's implementation of a feature, such as its news.
// Create returns the new item's ID (for the log) and the item.
type Feature interface {
	Descriptor() any
	List(ctx context.Context) (any, error)
	Create(ctx context.Context, w Write) (id string, item any, err error)
	Replace(ctx context.Context, id string, w Write) (any, error)
	Delete(ctx context.Context, id string, w Write) error
}

// Registry holds the features game modules contribute, by catalog game.
type Registry struct {
	cat   *catalog.Catalog
	games map[string]map[string]Feature // slug, feature name
}

// NewRegistry returns an empty registry over cat.
func NewRegistry(cat *catalog.Catalog) *Registry {
	return &Registry{cat: cat, games: map[string]map[string]Feature{}}
}

// Add registers a game's feature by its catalog game ID.
func (r *Registry) Add(gameID int, name string, f Feature) error {
	g, ok := r.cat.ByID(gameID)
	if !ok {
		return fmt.Errorf("admin: game %d is not in the catalog", gameID)
	}
	if r.games[g.Name] == nil {
		r.games[g.Name] = map[string]Feature{}
	}
	if _, dup := r.games[g.Name][name]; dup {
		return fmt.Errorf("admin: %s %s registered twice", g.Name, name)
	}
	r.games[g.Name][name] = f
	return nil
}

// Capabilities is the GET /capabilities document.
type Capabilities struct {
	Schema  string `json:"schema"`
	Service string `json:"service"`
	Games   []Game `json:"games"`
}

// Game is one game's entry; slug, name and platform as in the stats document.
type Game struct {
	Slug     string         `json:"slug"`
	Name     string         `json:"name"`
	Platform string         `json:"platform"`
	Features map[string]any `json:"features"`
}

// Capabilities lists every registered game, by slug.
func (r *Registry) Capabilities(service string) Capabilities {
	doc := Capabilities{Schema: Schema, Service: service, Games: []Game{}}
	for _, slug := range slices.Sorted(maps.Keys(r.games)) {
		g, _ := r.cat.ByName(slug)
		entry := Game{Slug: slug, Name: g.DisplayName(), Platform: g.Platform().Label, Features: map[string]any{}}
		for name, f := range r.games[slug] {
			entry.Features[name] = f.Descriptor()
		}
		doc.Games = append(doc.Games, entry)
	}
	return doc
}

// LoadToken reads a token file: surrounding whitespace trimmed, at least
// MinToken characters.
func LoadToken(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(b))
	if utf8.RuneCountInString(token) < MinToken {
		return "", fmt.Errorf("the token in %s is shorter than %d characters", path, MinToken)
	}
	return token, nil
}

// Handler serves everything under Base. With no token every path is a 404.
type Handler struct {
	token    []byte
	service  string
	registry *Registry
	log      *slog.Logger
}

// NewHandler returns the API for registry; an empty token turns it off.
func NewHandler(token, service string, registry *Registry, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{token: []byte(token), service: service, registry: registry, log: log}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if len(h.token) == 0 || err != nil || !peer.Addr().Unmap().IsLoopback() {
		writeError(w, NotFound("Path"))
		return
	}
	if !h.authorized(r) {
		writeError(w, &Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "The admin token is missing or wrong."})
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, Base+"/")
	if !ok {
		writeError(w, NotFound("Path"))
		return
	}
	parts := strings.Split(rest, "/")
	if len(parts) == 1 && parts[0] == "capabilities" {
		if r.Method != http.MethodGet {
			writeError(w, NotAllowed("Capabilities are read with GET."))
			return
		}
		writeJSON(w, http.StatusOK, h.registry.Capabilities(h.service))
		return
	}
	if (len(parts) != 3 && len(parts) != 4) || parts[0] != "games" || slices.Contains(parts, "") {
		writeError(w, NotFound("Path"))
		return
	}
	slug, name := parts[1], parts[2]
	features, ok := h.registry.games[slug]
	if !ok {
		writeError(w, NotFound("Game"))
		return
	}
	f, ok := features[name]
	if !ok {
		writeError(w, NotFound("Feature"))
		return
	}
	call := route{method: r.Method, item: len(parts) == 4}
	if call.item {
		call.id = parts[3]
	}
	if !call.valid() {
		writeError(w, NotAllowed("This call is not part of the admin API."))
		return
	}
	var change Write
	if call.method != http.MethodGet {
		var bad *Error
		if change, bad = readWrite(w, r); bad != nil {
			writeError(w, bad)
			return
		}
	}
	h.serve(w, r.Context(), f, call, change, slug, name)
}

// route is one call on a feature: a list (GET, POST) or an item (PUT, DELETE).
type route struct {
	method string
	item   bool
	id     string
}

func (c route) valid() bool {
	if c.item {
		return c.method == http.MethodPut || c.method == http.MethodDelete
	}
	return c.method == http.MethodGet || c.method == http.MethodPost
}

func (h *Handler) serve(w http.ResponseWriter, ctx context.Context, f Feature, call route, change Write, slug, name string) {
	var (
		status = http.StatusOK
		item   any
		err    error
		action string
		id     = call.id
	)
	switch call.method {
	case http.MethodGet:
		item, err = f.List(ctx)
	case http.MethodPost:
		action, status = "create", http.StatusCreated
		id, item, err = f.Create(ctx, change)
	case http.MethodPut:
		action = "update"
		item, err = f.Replace(ctx, id, change)
	case http.MethodDelete:
		action, status = "delete", http.StatusNoContent
		err = f.Delete(ctx, id, change)
	}
	var apiErr *Error
	switch {
	case errors.As(err, &apiErr):
		writeError(w, apiErr)
		return
	case errors.Is(err, storage.ErrNotFound):
		writeError(w, NotFound("Item"))
		return
	case err != nil:
		h.log.Error("admin call failed", "game", slug, "feature", name, "action", call.method, "id", id, "err", err.Error())
		writeError(w, &Error{Status: http.StatusInternalServerError, Code: "internal", Message: "The service could not complete the call."})
		return
	}
	if action != "" {
		h.log.Info("admin change", "actor", change.Actor, "game", slug, "feature", name, "action", action, "id", id)
	}
	if status == http.StatusNoContent {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		return
	}
	writeJSON(w, status, item)
}

func (h *Handler) authorized(r *http.Request) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), h.token) == 1
}

// readWrite checks the actor and reads at most MaxBody bytes of body.
func readWrite(w http.ResponseWriter, r *http.Request) (Write, *Error) {
	actor := strings.TrimSpace(r.Header.Get(ActorHeader))
	switch {
	case actor == "":
		return Write{}, BadRequest("Changes need the " + ActorHeader + " header naming the admin.")
	case utf8.RuneCountInString(actor) > MaxActor || strings.ContainsFunc(actor, func(c rune) bool { return c < 0x20 || c == 0x7f }):
		return Write{}, BadRequest(ActorHeader + " must be one line of at most 254 characters.")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return Write{}, BadRequest("The request body is larger than 64 KiB.")
	case err != nil:
		return Write{}, BadRequest("The request body could not be read.")
	}
	return Write{Actor: actor, body: body}, nil
}

type errorBody struct {
	Error errorFields `json:"error"`
}

type errorFields struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func writeError(w http.ResponseWriter, e *Error) {
	writeJSON(w, e.Status, errorBody{errorFields{Code: e.Code, Message: e.Message, Field: e.Field}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		status, body = http.StatusInternalServerError, []byte(`{"error":{"code":"internal","message":"The answer could not be encoded."}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(body)
}
