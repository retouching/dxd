package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/retouching/dxd.moe/internal/apierror"
)

// serveAPI answers every request on the address of the API.
func (h *Handler) serveAPI(w http.ResponseWriter, r *http.Request, target string) {
	if h.allowSite(w, r, "GET, POST, PUT, PATCH, DELETE", "Authorization, Content-Type, DPoP") {
		return
	}
	// The database refuses a text with a null byte, so nothing has such a name or ID.
	if path.Clean(target) != target || strings.Contains(target, "\x00") {
		h.fail(w, r, apierror.NotFound("Route"))
		return
	}
	inside := r.Clone(r.Context())
	inside.URL.Path, inside.URL.RawPath = target, ""
	handler, pattern := h.mux.Handler(inside)
	if pattern == "" {
		h.failRoute(w, inside, handler)
		return
	}
	h.mux.ServeHTTP(w, inside)
}

// allowSite lets the site send requests from its own address, with these methods and headers.
// It returns true when the request only asked for this permission.
func (h *Handler) allowSite(w http.ResponseWriter, r *http.Request, methods, headers string) bool {
	header := w.Header()
	header.Add("Vary", "Origin")
	if r.Header.Get("Origin") != h.Config.Site.Origin() {
		return false
	}
	header.Set("Access-Control-Allow-Origin", h.Config.Site.Origin())
	header.Set("Access-Control-Expose-Headers", "Content-Disposition, Content-Range, ETag, Retry-After, WWW-Authenticate, X-Request-ID")
	if r.Method != http.MethodOptions || r.Header.Get("Access-Control-Request-Method") == "" {
		return false
	}
	header.Set("Access-Control-Allow-Methods", methods)
	header.Set("Access-Control-Allow-Headers", headers)
	header.Set("Access-Control-Max-Age", "7200")
	w.WriteHeader(http.StatusNoContent)
	return true
}

// failRoute gives the 404 and 405 of the router the format of the API.
func (h *Handler) failRoute(w http.ResponseWriter, r *http.Request, handler http.Handler) {
	probe := &statusProbe{header: http.Header{}}
	handler.ServeHTTP(probe, r)
	if probe.status == http.StatusMethodNotAllowed {
		h.fail(w, r, apierror.New(apierror.CodeMethodNotAllowed, "Method not allowed").WithHeader("Allow", probe.header.Get("Allow")))
		return
	}
	h.fail(w, r, apierror.NotFound("Route"))
}

type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header          { return p.header }
func (*statusProbe) Write(data []byte) (int, error) { return len(data), nil }
func (p *statusProbe) WriteHeader(status int)       { p.status = status }

type envelope struct {
	Data any   `json:"data"`
	Meta *meta `json:"meta,omitempty"`
}

func (h *Handler) write(w http.ResponseWriter, r *http.Request, result *answer) {
	if result.data == nil {
		extend(w, answerTimeout, answerTimeout)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(result.status)
		return
	}
	h.writeJSON(w, r, result.status, envelope{Data: result.data, Meta: result.meta})
}

func (h *Handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		h.Log.ErrorContext(r.Context(), "answer not encoded", slog.Any("error", err))
		plainError(w, http.StatusInternalServerError, "Internal error")
		return
	}
	extend(w, answerTimeout, answerTimeout)
	header := w.Header()
	header.Set("Content-Type", "application/json")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes()) // the client left
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code   apierror.Code `json:"code"`
	Detail string        `json:"detail"`
	Data   any           `json:"data,omitempty"`
}

// hangUp closes the connection when the client left. Without an answer, net/http would send an empty 200.
func hangUp(ctx context.Context, err error) {
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		panic(http.ErrAbortHandler)
	}
}

// fail writes an error. Unexpected ones are logged here, once.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	hangUp(ctx, err)
	answer := toAPIError(err)
	if answer.Code.Status() >= http.StatusInternalServerError && answer.Code != apierror.CodeStorageFull && !errors.Is(err, errPanic) {
		h.Log.ErrorContext(ctx, "request failed", slog.Any("error", err))
	}
	for name, values := range answer.Header {
		w.Header()[name] = values
	}
	if answer.Code.Status() == http.StatusUnauthorized && answer.Header.Get("WWW-Authenticate") == "" {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	h.writeJSON(w, r, answer.Code.Status(), errorEnvelope{Error: errorBody{Code: answer.Code, Detail: answer.Detail, Data: answer.Data}})
}
