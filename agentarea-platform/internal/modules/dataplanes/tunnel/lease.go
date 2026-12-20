package tunnel

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisLeases keeps dataplane:<id> in Redis.
type RedisLeases struct{ RDB redis.Cmdable }

var _ Leases = RedisLeases{}

const leasePrefix = "dataplane:"

// renewScript and releaseScript act only while the lease still holds the caller's value.
const (
	renewScript   = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("pexpire", KEYS[1], ARGV[2]) else return 0 end`
	releaseScript = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`
)

func leaseKey(id string) string { return leasePrefix + id }

func (l RedisLeases) Acquire(ctx context.Context, id, value string, ttl time.Duration) error {
	return l.RDB.Set(ctx, leaseKey(id), value, ttl).Err()
}

func (l RedisLeases) Renew(ctx context.Context, id, value string, ttl time.Duration) (bool, error) {
	n, err := l.RDB.Eval(ctx, renewScript, []string{leaseKey(id)}, value, ttl.Milliseconds()).Int64()
	return n == 1, err
}

func (l RedisLeases) Release(ctx context.Context, id, value string) error {
	return l.RDB.Eval(ctx, releaseScript, []string{leaseKey(id)}, value).Err()
}

func (l RedisLeases) Holder(ctx context.Context, id string) (string, bool, error) {
	v, err := l.RDB.Get(ctx, leaseKey(id)).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (l RedisLeases) Held(ctx context.Context, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = leaseKey(id)
	}
	values, err := l.RDB.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	for i, v := range values {
		if s, ok := v.(string); ok && s != "" {
			out[ids[i]] = true
		}
	}
	return out, nil
}

func (l RedisLeases) Drop(ctx context.Context, id string) error {
	return l.RDB.Del(ctx, leaseKey(id)).Err()
}
