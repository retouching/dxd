// Package httpapi serves the site, the API, the files and the pages of private files over HTTP.
package httpapi

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/album"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/captcha"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/download"
	"github.com/retouching/dxd.moe/internal/files"
	"github.com/retouching/dxd.moe/internal/site"
	"github.com/retouching/dxd.moe/internal/token"
	"github.com/retouching/dxd.moe/internal/upload"
)

const (
	// answerTimeout is the time to read a small request, then to write its answer.
	answerTimeout = 30 * time.Second
	// transferTimeout is how long a transfer can stay without moving.
	transferTimeout = time.Minute
)

// Options are the parts that a Handler needs.
type Options struct {
	Config    *config.Config
	Website   fs.FS // the built site
	Signer    *token.Signer
	Cache     *cache.Cache
	Site      *site.Service
	Auth      *auth.Service
	Accounts  *account.Service
	Files     *files.Service
	Albums    *album.Service
	Uploads   *upload.Service
	Downloads *download.Service
	Captcha   *captcha.Checker // nil without a captcha
	Wake      func()           // starts the background work without waiting for its next run
	Log       *slog.Logger
	Now       func() time.Time
}

// Handler serves the addresses of the site, of the API, of the files and of the private files.
type Handler struct {
	Options

	mux         *http.ServeMux
	areas       []area
	privatePage page
	website     *website
}

// area is one of the configured addresses.
type area struct {
	address config.Address
	serve   func(w http.ResponseWriter, r *http.Request, path string)
}

// New returns the handler of every request.
func New(ctx context.Context, options Options) (*Handler, error) {
	website, err := newWebsite(options.Website, options.Config)
	if err != nil {
		return nil, err
	}
	if !website.built() {
		options.Log.WarnContext(ctx, "the site is not in this program: build it, then build dxd again")
	}
	h := &Handler{Options: options, mux: http.NewServeMux(), privatePage: newPrivatePage(options.Config.API), website: website}
	for _, route := range h.routes() {
		h.mux.HandleFunc(route.pattern, func(w http.ResponseWriter, r *http.Request) { h.serveRoute(w, r, &route) })
	}
	h.areas = []area{
		{address: options.Config.API, serve: h.serveAPI},
		{address: options.Config.Files, serve: h.serveFile},
		{address: options.Config.Private, serve: h.servePrivate},
		{address: options.Config.Site, serve: h.serveSite},
	}
	// The most precise path comes first.
	slices.SortStableFunc(h.areas, func(a, b area) int { return cmp.Compare(len(b.address.Path), len(a.address.Path)) })
	return h, nil
}

type requestIDKey struct{}

// LogHandler adds the ID of the request to each log line.
func LogHandler(next slog.Handler) slog.Handler { return &logHandler{Handler: next} }

type logHandler struct {
	slog.Handler
}

func (h *logHandler) Handle(ctx context.Context, record slog.Record) error {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		record.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, record)
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &logHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	return &logHandler{Handler: h.Handler.WithGroup(name)}
}

// ServeHTTP finds the address of a request and logs its result.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, start := rand.Text(), time.Now()
	w.Header().Set("X-Request-ID", id)
	ctx := context.WithValue(r.Context(), requestIDKey{}, id)
	r = r.WithContext(ctx)
	recorded := &recorder{ResponseWriter: w}
	defer func() {
		failure := recover()
		if failure != nil && failure != http.ErrAbortHandler { //nolint:errorlint // a panic value is not a wrapped error
			h.Log.ErrorContext(ctx, "panic in a handler", slog.Any("panic", failure))
			if recorded.status == 0 {
				h.fail(recorded, r, errPanic)
				failure = nil
			}
		}
		// The query is never logged: it can hold a download token.
		attributes := []slog.Attr{
			slog.String("method", r.Method), slog.String("path", r.URL.Path), slog.Int("status", recorded.status),
			slog.Int64("bytes", recorded.bytes), slog.Duration("duration", time.Since(start)),
		}
		if !h.knows(r.Host) {
			attributes = append(attributes, slog.String("unknown_host", r.Host)) // explains the 404
		}
		h.Log.LogAttrs(ctx, slog.LevelInfo, "request", attributes...)
		if failure != nil {
			panic(http.ErrAbortHandler)
		}
	}()
	extend(recorded, answerTimeout, answerTimeout)
	if r.ContentLength == 0 {
		liftReadDeadline(recorded)
	}
	r.Body = &requestBody{ReadCloser: r.Body, writer: recorded}
	h.dispatch(recorded, r)
}

var errPanic = errors.New("panic")

// knows tells whether a host is the one of a configured address.
func (h *Handler) knows(host string) bool {
	return slices.ContainsFunc([]config.Address{h.Config.Site, h.Config.API, h.Config.Files, h.Config.Private}, func(address config.Address) bool {
		return config.NormalizeHost(address.Scheme, host) == address.Host
	})
}

func (h *Handler) dispatch(w http.ResponseWriter, r *http.Request) {
	for i := range h.areas {
		address := h.areas[i].address
		if config.NormalizeHost(address.Scheme, r.Host) != address.Host {
			continue
		}
		rest, inside := strings.CutPrefix(r.URL.Path, address.Path)
		if !inside || (rest != "" && rest[0] != '/') {
			continue
		}
		h.areas[i].serve(w, r, "/"+strings.TrimPrefix(rest, "/"))
		return
	}
	plainError(w, http.StatusNotFound, "Not found")
}

func plainError(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, text, status)
}

// recorder keeps the status and the size of an answer.
type recorder struct {
	http.ResponseWriter

	status int
	bytes  int64
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 && status >= http.StatusOK {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(data)
	r.bytes += int64(n)
	return n, err
}

// Unwrap gives access to the deadlines of the connection.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// requestBody lifts the read deadline once the whole body has arrived.
type requestBody struct {
	io.ReadCloser

	writer http.ResponseWriter
}

func (b *requestBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		liftReadDeadline(b.writer)
	}
	return n, err
}

// liftReadDeadline lets a handler run longer than the time to read its request. After the body, net/http keeps reading the
// connection to see the client leave. A deadline that expires there cancels this request and the next ones of the connection.
func liftReadDeadline(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{}) // tests use a writer without deadlines
}

// extend moves the deadlines of the connection. Zero leaves a deadline as it is.
func extend(w http.ResponseWriter, read, write time.Duration) {
	controller := http.NewResponseController(w)
	if read > 0 {
		_ = controller.SetReadDeadline(time.Now().Add(read)) // tests use a writer without deadlines
	}
	if write > 0 {
		_ = controller.SetWriteDeadline(time.Now().Add(write))
	}
}
