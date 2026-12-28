package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/retouching/dxd.moe/internal/apierror"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/database"
)

const (
	maxBody = 64 * 1024
	maxPage = 1024 * 1024 // body of a request that edits a page

	defaultPerPage = 50
	maxPerPage     = 100
	maxSearch      = 100 // characters
)

// access tells who can use a route.
type access int

const (
	// public routes need no token, or read it themselves.
	public access = iota
	// anonymous accepts anonymous sessions only.
	anonymous
	// visitor accepts anonymous sessions that solved the captcha of the site, to start a login or to create an account. The next steps of a login
	// have their own token.
	visitor
	// sender accepts every session, anonymous ones too, and API keys, which can only upload.
	sender
	// signedIn accepts every account, even an admin without TOTP.
	signedIn
	// member accepts accounts, except admins without TOTP.
	member
	// admin accepts admins with TOTP.
	admin
)

// route describes one endpoint.
type route struct {
	pattern string
	access  access
	sudo    bool
	free    bool // not counted in the general limit
	handle  func(ctx context.Context, r *request) (*answer, error)
}

// request is a request that passed the checks of its route.
type request struct {
	*http.Request

	writer   http.ResponseWriter
	identity *auth.Identity // nil on public routes
	address  netip.Addr
	client   string // identifies the IP address in counters
}

func (r *request) account() *database.Account { return r.identity.Account }

// answer is what a handler returns. Without data, clients read {"data": null}.
type answer struct {
	status int
	data   any
	meta   *meta
}

type meta struct {
	Page    int64 `json:"page"`
	PerPage int64 `json:"per_page"`
	Total   int64 `json:"total"`
}

func ok(data any) *answer      { return &answer{status: http.StatusOK, data: data} }
func created(data any) *answer { return &answer{status: http.StatusCreated, data: data} }
func empty() *answer           { return ok(nil) }

func list(data any, page database.Page, total int64) *answer {
	return &answer{status: http.StatusOK, data: data, meta: &meta{Page: page.Number, PerPage: page.Size, Total: total}}
}

func requestLimit() cache.Limit {
	return cache.Limit{Name: "requests", Max: 300, Window: time.Minute}
}

// serveRoute runs a route and writes its answer or its error.
func (h *Handler) serveRoute(w http.ResponseWriter, r *http.Request, route *route) {
	address := clientAddress(r, h.Config.Server.TrustedProxies)
	checked := &request{Request: r, writer: w, address: address, client: h.Signer.ClientKey(address)}
	result, err := h.run(r.Context(), checked, route)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.write(w, r, result)
}

func (h *Handler) run(ctx context.Context, r *request, route *route) (*answer, error) {
	failure := h.authenticate(ctx, r, route.access)
	if !route.free {
		key := r.client
		if r.identity != nil && r.identity.Account != nil {
			key = r.identity.Account.ID
		}
		if err := h.Cache.Take(ctx, requestLimit(), key); err != nil {
			return nil, err
		}
	}
	if failure != nil {
		return nil, failure
	}
	if err := h.authorize(ctx, r, route); err != nil {
		return nil, err
	}
	return route.handle(ctx, r)
}

func (h *Handler) authenticate(ctx context.Context, r *request, level access) (err error) {
	switch level {
	case public:
		return nil
	case anonymous, visitor:
		r.identity, err = h.Auth.Visitor(bearer(r.Request))
	case sender:
		r.identity, err = h.Auth.Session(ctx, bearer(r.Request))
		if errors.Is(err, auth.ErrUnauthenticated) {
			r.identity, err = h.Auth.APIKey(ctx, bearer(r.Request))
		}
	case signedIn, member, admin:
		r.identity, err = h.Auth.Session(ctx, bearer(r.Request))
	}
	return err
}

func (h *Handler) authorize(ctx context.Context, r *request, route *route) error {
	switch {
	case route.access == visitor:
		return h.Captcha.CheckSession(ctx, r.identity.Visitor)
	case route.access == public || route.access == anonymous || route.access == sender && r.identity.Account == nil:
		return nil
	}
	who := r.identity.Account
	if who == nil || route.access == admin && !who.IsAdmin() {
		return apierror.New(apierror.CodePermissionMissing, "This account cannot do this")
	}
	if route.access != signedIn && who.IsAdmin() && !who.HasTOTP() {
		return apierror.New(apierror.CodeTwoFactorRequired, "Set up two-factor authentication first")
	}
	if route.sudo && !h.Auth.InSudo(r.identity.Session) {
		return apierror.New(apierror.CodeSudoRequired, "Confirm your identity first")
	}
	return nil
}

func bearer(r *http.Request) string {
	scheme, text, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(text)
}

// optional tells a missing value from a null one.
type optional[T any] struct {
	set   bool
	value *T
}

// UnmarshalJSON is called only when the value is in the request.
func (o *optional[T]) UnmarshalJSON(data []byte) error {
	o.set = true
	return json.Unmarshal(data, &o.value)
}

// assign copies a value that is in the request and not null.
func (o *optional[T]) assign(target *T) {
	if o.value != nil {
		*target = *o.value
	}
}

// decode reads a small JSON body.
func (r *request) decode(target any) error { return r.decodeUpTo(target, maxBody) }

func (r *request) decodeUpTo(target any, limit int64) error {
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		return invalid("content_type", "The body must be JSON", "header", "Content-Type")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(r.writer, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return bodyError(err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return bodyError(err)
	}
	return nil
}

func bodyError(err error) error {
	if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return tooLarge
	}
	if mismatch, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && mismatch.Field != "" {
		return invalid("type", "Wrong type", append([]string{"body"}, strings.Split(mismatch.Field, ".")...)...)
	}
	return invalid("json", "Invalid JSON or unknown field", "body")
}

func invalid(kind, message string, loc ...string) *apierror.Error {
	return apierror.Validation(apierror.Field{Type: kind, Loc: loc, Msg: message})
}

// checks collects the invalid values of a request.
type checks struct {
	fields []apierror.Field
}

// body adds an error on a field of the body when a condition is false.
func (c *checks) body(valid bool, field, kind, message string) {
	if !valid {
		c.fields = append(c.fields, apierror.Field{Type: kind, Loc: []string{"body", field}, Msg: message})
	}
}

// noNull refuses the null characters that JSON accepts in a text and that the database refuses.
func (c *checks) noNull(text, field string) {
	c.body(!strings.Contains(text, "\x00"), field, "format", "Must not have null characters")
}

func (c *checks) query(valid bool, field, message string) {
	if !valid {
		c.fields = append(c.fields, apierror.Field{Type: "range", Loc: []string{"query", field}, Msg: message})
	}
}

func (c *checks) err() error {
	if len(c.fields) == 0 {
		return nil
	}
	return apierror.Validation(c.fields...)
}

func (r *request) page() (database.Page, error) {
	var c checks
	number := func(name string, fallback, highest int64) int64 {
		text := r.URL.Query().Get(name)
		if text == "" {
			return fallback
		}
		value, err := strconv.ParseInt(text, 10, 64)
		c.query(err == nil && value >= 1 && value <= highest, name, "Must be from 1 to "+strconv.FormatInt(highest, 10))
		return value
	}
	page := database.Page{Number: number("page", 1, 1_000_000), Size: number("per_page", defaultPerPage, maxPerPage)}
	return page, c.err()
}

// search reads a page of a list, with the words that the names must have.
func (r *request) search() (database.Page, error) {
	page, err := r.page()
	if err != nil {
		return page, err
	}
	page.Search = r.URL.Query().Get("q")
	var c checks
	c.query(utf8.ValidString(page.Search) && utf8.RuneCountInString(page.Search) <= maxSearch && !strings.Contains(page.Search, "\x00"), "q",
		"Must have "+strconv.Itoa(maxSearch)+" characters at most, without null characters")
	return page, c.err()
}

// owner reads the ID of the account that a list for admins is about. It is empty for the list of everyone.
func (r *request) owner() (string, error) {
	id := r.URL.Query().Get("account")
	var c checks
	c.query(utf8.ValidString(id) && !strings.Contains(id, "\x00"), "account", "Must be the ID of an account")
	return id, c.err()
}

// until reads the end of a ban or a block: a future Unix time, or null for a permanent one.
func (h *Handler) until(c *checks, value optional[int64]) int64 {
	c.body(value.set, "until", "missing", "Required, null for a permanent one")
	if value.value == nil {
		return 0
	}
	c.body(*value.value > h.Now().Unix(), "until", "range", "Must be in the future")
	return *value.value
}
