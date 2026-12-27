//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/test/authtest"
	"github.com/retouching/dxd.moe/test/waittest"
)

const (
	partSize = 8 << 20
	oneDay   = 24 * 60 * 60
)

type object map[string]any

type reply struct {
	status int
	header http.Header
	body   []byte
}

func (r *reply) must(t *testing.T, status int) *reply {
	t.Helper()
	if r.status != status {
		t.Fatalf("status = %d, body %s; want %d", r.status, r.body, status)
	}
	return r
}

func (r *reply) refused(t *testing.T, status int, code string) {
	t.Helper()
	if r.status != status || !bytes.Contains(r.body, []byte(`"code":"`+code+`"`)) {
		t.Errorf("answer = %d %s; want %d %s", r.status, r.body, status, code)
	}
}

// data reads the values of an answer.
func (r *reply) data(t *testing.T) map[string]any {
	t.Helper()
	var body struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(r.body, &body); err != nil {
		t.Fatalf("answer %q: %v", r.body, err)
	}
	return body.Data
}

func (r *reply) text(t *testing.T, name string) string {
	t.Helper()
	text, ok := r.data(t)[name].(string)
	if !ok {
		t.Fatalf("answer %s has no text %q", r.body, name)
	}
	return text
}

// person is a visitor with a browser, logged in or not.
type person struct {
	*app

	name    string
	browser *authtest.Browser
	token   string
	refresh string
}

func (a *app) visitor(t *testing.T, name string) *person {
	t.Helper()
	return &person{app: a, name: name, browser: authtest.NewBrowser(t)}
}

func (p *person) send(t *testing.T, method, url, token, kind string, body io.Reader) *reply {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if kind != "" {
		request.Header.Set("Content-Type", kind)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if strings.Contains(url, "/auth/") {
		request.Header.Set("DPoP", p.browser.Proof(t, url, time.Now()))
	}
	response, err := p.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(url, p.api+"/") && (response.Header.Get("Content-Type") != "application/json" || !json.Valid(content)) {
		t.Errorf("%s %s = %d %q; want JSON", method, url, response.StatusCode, content)
	}
	return &reply{status: response.StatusCode, header: response.Header, body: content}
}

func (p *person) get(t *testing.T, url string) *reply {
	t.Helper()
	return p.send(t, http.MethodGet, url, "", "", http.NoBody)
}

func (p *person) call(t *testing.T, method, path string, body object) *reply {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return p.send(t, method, p.api+"/v1"+path, p.token, "application/json", bytes.NewReader(data))
}

// visit sends JSON to a route that needs an anonymous session, with a new one.
func (p *person) visit(t *testing.T, path string, body object) *reply {
	t.Helper()
	visitor := *p
	visitor.token = visitor.openAnonymous(t)
	return visitor.call(t, "POST", path, body)
}

func (p *person) openAnonymous(t *testing.T) string {
	t.Helper()
	return p.secret(t, p.call(t, "POST", "/auth/anonymous", nil).must(t, http.StatusCreated).text(t, "access_token"))
}

func (p *person) login(t *testing.T, password string) *reply {
	t.Helper()
	return p.visit(t, "/auth/login", object{"username": p.name, "password": password})
}

// open keeps the tokens of a new session.
func (p *person) open(t *testing.T, answer *reply) {
	t.Helper()
	p.token = p.secret(t, answer.text(t, "access_token"))
	p.refresh = p.secret(t, answer.text(t, "refresh_token"))
}

// member registers an account and logs in. Registration must be open.
func (a *app) member(t *testing.T, name string) *person {
	t.Helper()
	p := a.visitor(t, name)
	p.visit(t, "/auth/register", object{"username": name, "password": userPassword}).must(t, http.StatusCreated)
	p.open(t, p.login(t, userPassword).must(t, http.StatusOK))
	return p
}

type sending struct {
	*person

	id, token string
	data      []byte
}

func (p *person) begin(t *testing.T, name string, data []byte, extra object) *sending {
	t.Helper()
	body := object{"name": name, "size": len(data), "visibility": "public", "duration": oneDay}
	maps.Copy(body, extra)
	answer := p.call(t, "POST", "/uploads", body).must(t, http.StatusCreated)
	return &sending{person: p, id: answer.text(t, "id"), token: p.secret(t, answer.text(t, "upload_token")), data: data}
}

func (s *sending) url(action string) string { return s.api + "/v1/uploads/" + s.id + action }

func (s *sending) part(t *testing.T, number int) {
	t.Helper()
	data := s.data[(number-1)*partSize : min(number*partSize, len(s.data))]
	s.send(t, http.MethodPut, s.url(fmt.Sprintf("/parts/%d", number)), s.token, "", bytes.NewReader(data)).must(t, http.StatusOK)
}

// stored is an uploaded file. Only anonymous files have a deletion code.
type stored struct{ id, url, code string }

func (s *sending) complete(t *testing.T) stored {
	t.Helper()
	answer := s.send(t, http.MethodPost, s.url("/complete"), s.token, "", http.NoBody).must(t, http.StatusCreated)
	file := stored{id: answer.text(t, "id"), url: answer.text(t, "url")}
	if link, found := answer.data(t)["deletion_url"].(string); found {
		_, code, _ := strings.Cut(link, "#")
		file.code = s.secret(t, code)
	}
	return file
}

func (p *person) upload(t *testing.T, name string, data []byte, extra object) stored {
	t.Helper()
	upload := p.begin(t, name, data, extra)
	for number := 1; (number-1)*partSize < max(1, len(data)); number++ {
		upload.part(t, number)
	}
	return upload.complete(t)
}

func (p *person) wantFile(t *testing.T, url string, content []byte) {
	t.Helper()
	if got := p.get(t, url).must(t, http.StatusOK); !bytes.Equal(got.body, content) {
		t.Errorf("GET %s gives %d bytes that are not the %d uploaded ones", url, len(got.body), len(content))
	}
}

// wantLocked checks that the address of the content of a private file leads to its page.
func (p *person) wantLocked(t *testing.T, id, url string) {
	t.Helper()
	if got := p.get(t, url); got.status != http.StatusFound || got.header.Get("Location") != p.private+id {
		t.Errorf("GET %s = %d to %q; want %s", url, got.status, got.header.Get("Location"), p.private+id)
	}
}

// wantGone waits for the background work to delete a file.
func (p *person) wantGone(t *testing.T, url string) {
	t.Helper()
	waittest.Until(t, "the file is deleted", func() bool { return p.get(t, url).status == http.StatusNotFound })
}

func (p *person) wantNothing(t *testing.T, url string) {
	t.Helper()
	if got := p.get(t, url); got.status != http.StatusNotFound {
		t.Errorf("GET %s = %d; want 404", url, got.status)
	}
}
