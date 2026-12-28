package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/apierror"
)

func newRequest(t testing.TB, url, kind, body string) *request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
	r.Header.Set("Content-Type", kind)
	return &request{Request: r, writer: httptest.NewRecorder()}
}

// fieldOf returns the place of the first invalid value, such as body.name.
func fieldOf(t testing.TB, err error) string {
	t.Helper()
	refused, ok := errors.AsType[*apierror.Error](err)
	if !ok || refused.Code != apierror.CodeValidationFailed {
		return ""
	}
	fields, ok := refused.Data.(map[string][]apierror.Field)
	if !ok || len(fields["errors"]) == 0 {
		t.Fatalf("error data = %v; want the invalid fields", refused.Data)
	}
	return strings.Join(fields["errors"][0].Loc, ".")
}

func TestDecode(t *testing.T) {
	t.Parallel()
	const jsonType = "application/json"
	tests := map[string]struct {
		kind, body string
		field      string // of the error
	}{
		"object":         {jsonType, `{"name": "a", "size": 5}`, ""},
		"charset":        {jsonType + "; charset=utf-8", `{}`, ""},
		"spaces":         {jsonType, " {} \n", ""},
		"form":           {"application/x-www-form-urlencoded", `{}`, "header.Content-Type"},
		"no type":        {"", `{}`, "header.Content-Type"},
		"empty":          {jsonType, "", "body"},
		"cut":            {jsonType, `{"name": "a`, "body"},
		"two objects":    {jsonType, `{} {}`, "body"},
		"unknown field":  {jsonType, `{"other": 1}`, "body"},
		"wrong type":     {jsonType, `{"name": 1}`, "body.name"},
		"wrong optional": {jsonType, `{"size": "5"}`, "body"},
	}
	for name, tt := range tests {
		var body struct {
			Name string          `json:"name"`
			Size optional[int64] `json:"size"`
		}
		err := newRequest(t, "/", tt.kind, tt.body).decode(&body)
		if (err != nil) != (tt.field != "") || err != nil && fieldOf(t, err) != tt.field {
			t.Errorf("%s: decode() error = %v; want an error on %q", name, err, tt.field)
		}
	}
	err := newRequest(t, "/", jsonType, `{"name": "`+strings.Repeat("a", maxBody)+`"}`).decode(&struct{ Name string }{})
	if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); !ok || tooLarge.Limit != maxBody {
		t.Errorf("decode() of a large body error = %v; want a MaxBytesError", err)
	}
}

func TestOptional(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]struct{ set, null bool }{`{}`: {false, true}, `{"size": null}`: {true, true}, `{"size": 0}`: {true, false}} {
		var body struct {
			Size optional[int64] `json:"size"`
		}
		if err := newRequest(t, "/", "application/json", text).decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Size.set != want.set || (body.Size.value == nil) != want.null {
			t.Errorf("%s = %+v; want %+v", text, body.Size, want)
		}
	}
}

func TestPage(t *testing.T) {
	t.Parallel()
	for query, want := range map[string][2]int64{"": {1, 50}, "?page=3&per_page=100": {3, 100}, "?page=1000000": {1_000_000, 50}} {
		page, err := newRequest(t, "/"+query, "", "").page()
		if err != nil || page.Number != want[0] || page.Size != want[1] {
			t.Errorf("page(%q) = %+v, %v; want %v", query, page, err, want)
		}
	}
	for query, field := range map[string]string{
		"?page=0": "query.page", "?page=-1": "query.page", "?page=1000001": "query.page", "?page=1.5": "query.page", "?per_page=101": "query.per_page", "?per_page=x": "query.per_page",
	} {
		if _, err := newRequest(t, "/"+query, "", "").page(); fieldOf(t, err) != field {
			t.Errorf("page(%q) error = %v; want an error on %s", query, err, field)
		}
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{"": "", "?q=": "", "?q=%C3%A9t%C3%A9+2026&page=1": "été 2026", "?q=" + strings.Repeat("%C3%A9", 100): strings.Repeat("é", 100)} {
		if page, err := newRequest(t, "/"+query, "", "").search(); err != nil || page.Search != want || page.Size != 50 {
			t.Errorf("search(%q) = %+v, %v; want %q", query, page, err, want)
		}
	}
	for query, field := range map[string]string{"?q=" + strings.Repeat("a", 101): "query.q", "?q=a%00": "query.q", "?q=%FF": "query.q", "?q=a&page=0": "query.page"} {
		if _, err := newRequest(t, "/"+query, "", "").search(); fieldOf(t, err) != field {
			t.Errorf("search(%q) error = %v; want an error on %s", query, err, field)
		}
	}
}

func TestOwner(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{"": "", "?account=": "", "?account=k2m9x4qd7a&page=2": "k2m9x4qd7a"} {
		if owner, err := newRequest(t, "/"+query, "", "").owner(); err != nil || owner != want {
			t.Errorf("owner(%q) = %q, %v; want %q", query, owner, err, want)
		}
	}
	for _, query := range []string{"?account=a%00", "?account=%FF"} {
		if _, err := newRequest(t, "/"+query, "", "").owner(); fieldOf(t, err) != "query.account" {
			t.Errorf("owner(%q) error = %v; want an error on query.account", query, err)
		}
	}
}

func TestUntil(t *testing.T) {
	t.Parallel()
	h := &Handler{Options: Options{Now: func() time.Time { return time.Unix(1000, 0) }}}
	for text, want := range map[string]struct {
		until int64
		valid bool
	}{
		`{"until": null}`: {0, true}, `{"until": 1001}`: {1001, true}, `{"until": 1000}`: {1000, false}, `{"until": 0}`: {0, false}, `{}`: {0, false},
	} {
		var body struct {
			Until optional[int64] `json:"until"`
		}
		if err := newRequest(t, "/", "application/json", text).decode(&body); err != nil {
			t.Fatal(err)
		}
		var c checks
		if got := h.until(&c, body.Until); got != want.until || (c.err() == nil) != want.valid {
			t.Errorf("until(%s) = %d, %v; want %d, valid %v", text, got, c.err(), want.until, want.valid)
		}
	}
}
