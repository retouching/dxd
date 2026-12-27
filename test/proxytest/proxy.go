//go:build integration || e2e

// Package proxytest gives a proxy that cuts the connections to a service.
package proxytest

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
)

// Proxy passes connections to a service until it stops.
type Proxy struct {
	target  string
	address string

	mu       sync.Mutex
	listener net.Listener
	clients  []net.Conn
	servers  []net.Conn
	keep     bool // a closed client does not close its connection to the service
	group    sync.WaitGroup
}

// New starts a proxy to an address, on a free port.
func New(t testing.TB, target string) *Proxy {
	t.Helper()
	p := &Proxy{target: target, address: "127.0.0.1:0"}
	p.Start(t)
	t.Cleanup(p.Stop)
	return p
}

// Address returns the host and the port of the proxy.
func (p *Proxy) Address() string { return p.address }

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
	server, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", p.target)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	p.mu.Lock()
	p.clients, p.servers = append(p.clients, client), append(p.servers, server)
	stopped := p.listener == nil
	p.mu.Unlock()
	if stopped {
		return
	}
	var group sync.WaitGroup
	group.Go(func() {
		_, _ = io.Copy(server, client)
		p.mu.Lock()
		defer p.mu.Unlock()
		if !p.keep {
			_ = server.Close()
		}
	})
	group.Go(func() { _, _ = io.Copy(client, server); _ = client.Close() })
	group.Wait()
}

// Lose closes the connections of the clients only, as after a network failure: the service does not know that they are gone.
func (p *Proxy) Lose() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keep = true
	for _, connection := range p.clients {
		_ = connection.Close()
	}
	p.clients = nil
}

// Stop closes the port and every connection.
func (p *Proxy) Stop() {
	p.mu.Lock()
	if p.listener != nil {
		_ = p.listener.Close()
		p.listener = nil
	}
	for _, connection := range append(p.clients, p.servers...) {
		_ = connection.Close()
	}
	p.clients, p.servers = nil, nil
	p.mu.Unlock()
	p.group.Wait()
}
