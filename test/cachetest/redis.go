//go:build integration || e2e

package cachetest

import (
	"errors"
	"strconv"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/retouching/dxd.moe/test/proxytest"
	"github.com/retouching/dxd.moe/test/servicetest"
)

const redisAddress = "127.0.0.1:56379"

// RedisURL is the database of Redis for the tests of one package. test/compose.yaml runs the server.
const RedisURL = "redis://" + redisAddress + "/0"

// Empty returns the URL of a database of Redis, after deleting what it holds. Two tests must not use the same number.
func Empty(t testing.TB, number int) string {
	t.Helper()
	servicetest.Need(t)
	client := redis.NewClient(&redis.Options{Addr: redisAddress, DB: number})
	defer func() { _ = client.Close() }()
	if err := client.FlushDB(t.Context()).Err(); err != nil {
		t.Fatalf("empty redis, is test/compose.yaml running? %v", err)
	}
	return "redis://" + redisAddress + "/" + strconv.Itoa(number)
}

// Content returns every key of a database of Redis with its value.
func Content(t testing.TB, number int) map[string]string {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: redisAddress, DB: number})
	defer func() { _ = client.Close() }()
	content := map[string]string{}
	keys := client.Scan(t.Context(), 0, "*", 0).Iterator()
	for key := range keys.Vals(t.Context()) {
		value, err := client.Get(t.Context(), key).Result()
		if err != nil && !errors.Is(err, redis.Nil) { // the key can expire in the meantime
			t.Fatal(err)
		}
		content[key] = value
	}
	if err := keys.Err(); err != nil {
		t.Fatal(err)
	}
	return content
}

// Proxy is a Redis that can stop and come back.
type Proxy struct{ *proxytest.Proxy }

// NewProxy starts a proxy to Redis.
func NewProxy(t testing.TB) *Proxy {
	t.Helper()
	servicetest.Need(t)
	return &Proxy{proxytest.New(t, redisAddress)}
}

// URL returns the address of a database of Redis through the proxy.
func (p *Proxy) URL(number int) string { return "redis://" + p.Address() + "/" + strconv.Itoa(number) }
