//go:build integration || e2e

package cachetest

import (
	"strconv"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/retouching/dxd.moe/test/proxytest"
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

// Proxy is a Redis that can stop and come back.
type Proxy struct{ *proxytest.Proxy }

// NewProxy starts a proxy to Redis.
func NewProxy(t testing.TB) *Proxy {
	t.Helper()
	return &Proxy{proxytest.New(t, redisAddress)}
}

// URL returns the address of a database of Redis through the proxy.
func (p *Proxy) URL(number int) string { return "redis://" + p.Address() + "/" + strconv.Itoa(number) }
