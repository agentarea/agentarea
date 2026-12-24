// Package quota counts, in Redis, the events entering a workspace's streams: every event over a
// sliding minute (infrastructure/write_quota.py), and what its sources bring over a sliding day.
package quota

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

const (
	minute = 60
	day    = 24 * 60 * minute
)

const uncountTimeout = 2 * time.Second

// WriteQuota counts this window's events plus the previous window's, weighted by how much of it
// the sliding window still covers.
type WriteQuota struct {
	rdb    *redis.Client
	prefix string
	now    func() time.Time
}

// New builds the quota under namespace (AGENTAREA_EVENT_NAMESPACE).
func New(rdb *redis.Client, namespace string) (*WriteQuota, error) {
	if rdb == nil {
		return nil, errors.New("WriteQuota needs a Redis client")
	}
	if namespace == "" {
		return nil, errors.New("WriteQuota needs a namespace (AGENTAREA_EVENT_NAMESPACE)")
	}
	return &WriteQuota{rdb: rdb, prefix: namespace + ".quota.", now: time.Now}, nil
}

// Admit counts one event for the workspace; false, uncounted, when it would pass limit.
func (q *WriteQuota) Admit(ctx context.Context, workspaceID string, limit int) (bool, error) {
	c := counter{key: "stream-writes:" + workspaceID, window: minute, limit: limit}
	err := q.take(ctx, &c)
	return !c.over, err
}

// AdmitDaily counts one event a source brought, for the source and for its workspace over every
// source; uncounted when either would pass its limit. A limit of 0 is none.
func (q *WriteQuota) AdmitDaily(ctx context.Context, workspaceID, sourceID string, l domain.DailyLimits) (domain.DailyUse, error) {
	source := counter{key: "source-day:" + sourceID, window: day, limit: l.Source}
	workspace := counter{key: "workspace-day:" + workspaceID, window: day, limit: l.Workspace}
	var counted []*counter
	for _, c := range []*counter{&source, &workspace} {
		if c.limit > 0 {
			counted = append(counted, c)
		}
	}
	if err := q.take(ctx, counted...); err != nil {
		return domain.DailyUse{}, err
	}
	return domain.DailyUse{
		Source: int(source.used), SourceOver: source.over, Workspace: int(workspace.used), WorkspaceOver: workspace.over,
	}, nil
}

// RefundDaily gives back what AdmitDaily counted for an event that was not recorded after all.
func (q *WriteQuota) RefundDaily(ctx context.Context, workspaceID, sourceID string, l domain.DailyLimits) error {
	var counted []*counter
	for _, c := range []*counter{{key: "source-day:" + sourceID, limit: l.Source}, {key: "workspace-day:" + workspaceID, limit: l.Workspace}} {
		if c.limit > 0 {
			c.window = day
			counted = append(counted, c)
		}
	}
	if len(counted) == 0 {
		return nil
	}
	now := q.now().Unix()
	keys := make([]string, len(counted))
	for i, c := range counted {
		keys[i] = q.windowKey(c, now/c.window)
	}
	return q.uncount(ctx, keys)
}

// uncount takes one off each key. It outlives the request: a sender that hung up would otherwise
// leave an event counted that was never recorded.
func (q *WriteQuota) uncount(ctx context.Context, keys []string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), uncountTimeout)
	defer cancel()
	_, err := q.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		for _, k := range keys {
			p.Decr(ctx, k)
		}
		return nil
	})
	return err
}

func (q *WriteQuota) windowKey(c *counter, n int64) string {
	return q.prefix + c.key + ":" + strconv.FormatInt(n, 10)
}

type counter struct {
	key    string
	window int64
	limit  int
	used   float64
	over   bool
}

// take counts one event on every counter, or on none when one of them would pass its limit.
func (q *WriteQuota) take(ctx context.Context, counters ...*counter) error {
	if len(counters) == 0 {
		return nil
	}
	secs := float64(q.now().UnixNano()) / 1e9
	keys := make([]string, len(counters))
	incr := make([]*redis.IntCmd, len(counters))
	prev := make([]*redis.StringCmd, len(counters))
	_, err := q.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		for i, c := range counters {
			n := int64(math.Floor(secs)) / c.window
			keys[i] = q.windowKey(c, n)
			incr[i] = p.Incr(ctx, keys[i])
			p.Expire(ctx, keys[i], time.Duration(2*c.window)*time.Second)
			prev[i] = p.Get(ctx, q.windowKey(c, n-1))
		}
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	refused := false
	for i, c := range counters {
		previous := 0
		if v, err := prev[i].Result(); err == nil {
			previous, _ = strconv.Atoi(v)
		}
		covered := 1 - math.Mod(secs, float64(c.window))/float64(c.window)
		c.used = float64(incr[i].Val()) + float64(previous)*covered
		if c.over = c.used > float64(c.limit); c.over {
			refused = true
		}
	}
	if !refused {
		return nil
	}
	return q.uncount(ctx, keys)
}
