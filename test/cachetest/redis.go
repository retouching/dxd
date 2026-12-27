//go:build integration || e2e

package cachetest

import (
	"context"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
)

const redisAddress = "127.0.0.1:56379"

// RedisURL is the database of Redis for the tests of one package. test/compose.yaml runs the server.
const RedisURL = "redis://" + redisAddress + "/0"

// Empty returns the URL of a database of Redis, after deleting what it holds. Two tests must not use the same number.
func Empty(t testing.TB, number int) string {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: redisAddress, DB: number})
	defer func() { _ = client.Close() }()
	if err := client.FlushDB(t.Context()).Err(); err != nil {
		t.Fatalf("empty redis, is test/compose.yaml running? %v", err)
	}
	return "redis://" + redisAddress + "/" + strconv.Itoa(number)
}

// Proxy passes connections to Redis until it stops.
type Proxy struct {
	address string

	mu          sync.Mutex
	listener    net.Listener
	connections []net.Conn
	group       sync.WaitGroup
}

// NewProxy starts a proxy on a free port.
func NewProxy(t testing.TB) *Proxy {
	t.Helper()
	p := &Proxy{address: "127.0.0.1:0"}
	p.Start(t)
	t.Cleanup(p.Stop)
	return p
}

// URL returns the address of a database of Redis through the proxy.
func (p *Proxy) URL(number int) string { return "redis://" + p.address + "/" + strconv.Itoa(number) }

// Start accepts connections, always on the same port.
func (p *Proxy) Start(t testing.TB) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", p.address)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listener, p.address = listener, listener.Addr().String()
	p.group.Go(func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			p.group.Go(func() { p.pass(client) })
		}
	})
}

func (p *Proxy) pass(client net.Conn) {
	defer func() { _ = client.Close() }()
	server, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", redisAddress)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	p.mu.Lock()
	p.connections = append(p.connections, client, server)
	stopped := p.listener == nil
	p.mu.Unlock()
	if stopped {
		return
	}
	var group sync.WaitGroup
	group.Go(func() { _, _ = io.Copy(server, client); _ = server.Close() })
	group.Go(func() { _, _ = io.Copy(client, server); _ = client.Close() })
	group.Wait()
}

// Stop closes the port and every connection.
func (p *Proxy) Stop() {
	p.mu.Lock()
	if p.listener != nil {
		_ = p.listener.Close()
		p.listener = nil
	}
	for _, connection := range p.connections {
		_ = connection.Close()
	}
	p.connections = nil
	p.mu.Unlock()
	p.group.Wait()
}
