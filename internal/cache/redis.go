package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/logging"
)

const (
	keyPrefix    = "dxd:"
	redisTimeout = time.Second
)

// takeScript counts and sets the expiry in one step: two commands could leave a counter that never expires.
const takeScript = `
local count = redis.call('INCR', KEYS[1])
if count == 1 or (ARGV[3] == '1' and count == tonumber(ARGV[2])) then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return {count, redis.call('PTTL', KEYS[1])}`

const refundScript = `
if tonumber(redis.call('GET', KEYS[1]) or '0') > 0 then
	return redis.call('DECR', KEYS[1])
end
return 0`

type redisBackend struct {
	client        *redis.Client
	takeOne, give *redis.Script
}

// QuietRedis turns off the log of the Redis client, since Cache reports its failures. Call it once, before Open.
func QuietRedis() { redis.SetLogger(&logging.VoidLogger{}) }

func openRedis(ctx context.Context, url string) (*redisBackend, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, errors.New("invalid redis URL") // the cause can hold the password
	}
	options.DialTimeout, options.ReadTimeout, options.WriteTimeout = redisTimeout, redisTimeout, redisTimeout
	options.MaxRetries, options.DialerRetries = 1, 1 // the cache in memory takes over quickly
	client := redis.NewClient(options)
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, errors.Join(err, client.Close())
	}
	return &redisBackend{client: client, takeOne: redis.NewScript(takeScript), give: redis.NewScript(refundScript)}, nil
}

func (r *redisBackend) take(ctx context.Context, key string, limit Limit) (count int64, left time.Duration, err error) {
	block := 0
	if limit.Block {
		block = 1
	}
	result, err := r.takeOne.Run(ctx, r.client, []string{keyPrefix + key}, limit.Window.Milliseconds(), limit.Max, block).Int64Slice()
	if err != nil {
		return 0, 0, err
	}
	if len(result) != 2 {
		return 0, 0, fmt.Errorf("script returned %d values, want 2", len(result))
	}
	return result[0], time.Duration(result[1]) * time.Millisecond, nil
}

func (r *redisBackend) refund(ctx context.Context, key string) error {
	return r.give.Run(ctx, r.client, []string{keyPrefix + key}).Err()
}

func (r *redisBackend) get(ctx context.Context, key string) (value []byte, found bool, err error) {
	value, err = r.client.Get(ctx, keyPrefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	return value, err == nil, err
}

func (r *redisBackend) set(ctx context.Context, key string, value []byte, lifetime time.Duration) error {
	return r.client.Set(ctx, keyPrefix+key, value, lifetime).Err()
}

func (r *redisBackend) add(ctx context.Context, key string, lifetime time.Duration) (added bool, err error) {
	err = r.client.SetArgs(ctx, keyPrefix+key, 1, redis.SetArgs{Mode: "NX", TTL: lifetime}).Err()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	return err == nil, err
}

func (r *redisBackend) remove(ctx context.Context, key string) error {
	return r.client.Del(ctx, keyPrefix+key).Err()
}

func (r *redisBackend) close() error { return r.client.Close() }
