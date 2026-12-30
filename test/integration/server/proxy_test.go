//go:build integration

package server_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/retouching/dxd/v2/internal/database"
	"github.com/retouching/dxd/v2/test/databasetest"
	"github.com/retouching/dxd/v2/test/servicetest"
	"github.com/retouching/dxd/v2/test/waittest"
)

const (
	// hurry divides the timeouts of the server: 6 seconds for an answer instead of 30, and 12 for a transfer that does not move.
	hurry = 5
	// pause is longer than the time to answer. The 5 seconds that are left before the end of the transfer are for a busy machine.
	pause = 7 * time.Second
	// clientBuffer keeps the content that the client did not read yet in the server. Linux can keep 32 MiB of it in the client: the server is
	// then done long before the client, and closes the connection as an unused one.
	clientBuffer = 256 << 10
)

// hurriedListener gives connections whose deadlines come sooner. It counts them, and the bytes that they send.
type hurriedListener struct {
	net.Listener

	accepted, sent atomic.Int64
}

func (l *hurriedListener) Accept() (net.Conn, error) {
	connection, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.accepted.Add(1)
	return &hurriedConn{Conn: connection, listener: l}, nil
}

type hurriedConn struct {
	net.Conn

	listener *hurriedListener
}

func (c *hurriedConn) Write(data []byte) (int, error) {
	n, err := c.Conn.Write(data)
	c.listener.sent.Add(int64(n))
	return n, err
}

func (c *hurriedConn) SetDeadline(deadline time.Time) error {
	return c.Conn.SetDeadline(sooner(deadline))
}

func (c *hurriedConn) SetReadDeadline(deadline time.Time) error {
	return c.Conn.SetReadDeadline(sooner(deadline))
}

func (c *hurriedConn) SetWriteDeadline(deadline time.Time) error {
	return c.Conn.SetWriteDeadline(sooner(deadline))
}

// sooner keeps a missing deadline, and one in the past, which net/http uses to stop a read.
func sooner(deadline time.Time) time.Time {
	left := time.Until(deadline)
	if deadline.IsZero() || left <= 0 {
		return deadline
	}
	return time.Now().Add(left / hurry)
}

// oneAddress sends the requests of every domain on the same connection. Each process of nginx keeps its own connections to dxd, and
// a second connection of the client can reach another process.
type oneAddress struct {
	http.RoundTripper

	address string
}

func (o oneAddress) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.URL.Host = o.address // the Host header stays
	return o.RoundTripper.RoundTrip(request)
}

// dialSmall opens a connection that holds little content.
func dialSmall(ctx context.Context, network, address string) (net.Conn, error) {
	connection, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	if tcp, ok := connection.(*net.TCPConn); ok {
		err = tcp.SetReadBuffer(clientBuffer)
	}
	return connection, err
}

// TestLongDownloadBehindAProxy pauses a download for longer than the time to answer, then sends other requests through the same proxy.
// A proxy can send the requests of several people on one connection, so a download must leave it in a good state.
func TestLongDownloadBehindAProxy(t *testing.T) {
	t.Parallel()
	servicetest.Need(t)
	for name, proxy := range map[string]struct {
		upstream string // port of the test server in test/proxies
		address  string // address of the proxy in test/compose.yaml
		reuses   bool   // the proxy sends several requests on one connection
	}{
		"nginx":                        {"28080", "127.0.0.1:55480", false},
		"nginx with an upstream block": {"28081", "127.0.0.1:55481", true},
		"caddy":                        {"28082", "127.0.0.1:55482", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// The containers reach the host through another address than 127.0.0.1.
			port, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "0.0.0.0:"+proxy.upstream)
			if err != nil {
				t.Fatal(err)
			}
			listener := &hurriedListener{Listener: port}
			url := databasetest.Engines()[0].NewURL(t)
			databasetest.Migrate(t, url)
			f := newFixture(t, url, "memory://")
			f.listener = listener
			f.start(t)
			owner, other := f.member(t, database.RoleUser), f.member(t, database.RoleUser)
			data := randomBytes(64 * megabyte) // more than the buffers between the server and the client
			file, small := owner.upload(t, "video.bin", data, nil), other.upload(t, "a.txt", []byte("hello"), nil)

			transport := &http.Transport{DialContext: dialSmall}
			t.Cleanup(transport.CloseIdleConnections)
			client := &http.Client{Transport: oneAddress{transport, proxy.address}}
			other.proxy = client
			accepted, sent, start := listener.accepted.Load(), listener.sent.Load(), time.Now()
			response, err := client.Do(newRequest(t, "GET", strings.Replace(file.url, "https:", "http:", 1), http.NoBody))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = response.Body.Close() }()
			waittest.Until(t, "the time to answer has passed", func() bool { return time.Since(start) > pause })
			if listener.sent.Load()-sent >= int64(len(data)) {
				t.Fatal("the server already sent the whole file; want a download that lasts longer")
			}
			if got, err := io.ReadAll(response.Body); err != nil || response.StatusCode != http.StatusOK || !bytes.Equal(got, data) {
				t.Errorf("download = %d, %d bytes, %v; want 200 and the %d bytes of the file", response.StatusCode, len(got), err, len(data))
			}

			if got := other.call(t, "GET", "/v1/me", nil).must(t, http.StatusOK).text(t, "data.username"); got != other.name {
				t.Errorf("username = %q; want %q", got, other.name)
			}
			if got := other.call(t, "PATCH", "/v1/files/"+small.id, object{"name": "b.txt"}).must(t, http.StatusOK).text(t, "data.name"); got != "b.txt" {
				t.Errorf("name = %q; want b.txt", got)
			}
			if got := other.download(t, small.url).must(t, http.StatusOK); string(got.body) != "hello" {
				t.Errorf("second download = %q; want hello", got.body)
			}
			want := int64(4)
			if proxy.reuses {
				want = 1
			}
			if got := listener.accepted.Load() - accepted; got != want {
				t.Errorf("the proxy opened %d connections for 4 requests; want %d", got, want)
			}
		})
	}
}

func TestProxiesFollowTheDocs(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile("../../../docs/installation.md")
	if err != nil {
		t.Fatal(err)
	}
	for language, test := range map[string]struct {
		file    string
		changes []string // what the containers need, without HTTPS
	}{
		"nginx": {"nginx.conf", []string{
			"listen 443 ssl;", "listen 80;", "example.com files.example.com", "example.com api.example.com files.example.com",
			"127.0.0.1:8080", "host.docker.internal:28080",
		}},
		"caddyfile": {"Caddyfile", []string{
			"example.com, files.example.com", "http://example.com, http://api.example.com, http://files.example.com",
			"127.0.0.1:8080", "host.docker.internal:28082",
		}},
	} {
		config, err := os.ReadFile("../../proxies/" + test.file)
		if err != nil {
			t.Fatal(err)
		}
		_, block, found := strings.Cut(string(page), "```"+language+"\n")
		block, _, _ = strings.Cut(block, "```")
		if block = strings.NewReplacer(test.changes...).Replace(block); !found || !strings.Contains(string(config), block) {
			t.Errorf("test/proxies/%s does not have the block of docs/installation.md:\n%s", test.file, block)
		}
	}
}
