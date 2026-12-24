package quota

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

func newQuota(t *testing.T) *WriteQuota {
	t.Helper()
	url := os.Getenv("AGENTAREA_REDIS_TEST_URL")
	if url == "" {
		t.Skip("AGENTAREA_REDIS_TEST_URL is not set")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })
	q, err := New(rdb, "test-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func (q *WriteQuota) at(now time.Time) *WriteQuota {
	q.now = func() time.Time { return now }
	return q
}

func TestTheWindowSlidesOverThePreviousMinute(t *testing.T) {
	q := newQuota(t)
	ctx := context.Background()
	ws := uuid.NewString()
	start := time.Unix(1_800_000_000/60*60, 0)
	for i := range 3 {
		if ok, err := q.at(start.Add(50*time.Second)).Admit(ctx, ws, 3); err != nil || !ok {
			t.Fatalf("event %d refused: %v", i, err)
		}
	}
	if ok, _ := q.at(start.Add(55*time.Second)).Admit(ctx, ws, 3); ok {
		t.Fatal("the fourth event in a minute of three was admitted")
	}
	if ok, _ := q.at(start.Add(70*time.Second)).Admit(ctx, ws, 3); ok {
		t.Fatal("ten seconds into the next minute five-sixths of the last minute still count")
	}
	if ok, _ := q.at(start.Add(110*time.Second)).Admit(ctx, ws, 3); !ok {
		t.Fatal("near the end of the next minute the window has room again")
	}
	if ok, _ := q.at(start.Add(55*time.Second)).Admit(ctx, uuid.NewString(), 3); !ok {
		t.Fatal("another workspace shares the count")
	}
}

func TestANoisySourceSpendsItsOwnDayNotItsWorkspaces(t *testing.T) {
	q := newQuota(t)
	ctx := context.Background()
	ws, noisy, quiet := uuid.NewString(), uuid.NewString(), uuid.NewString()
	limits := domain.DailyLimits{Source: 3, Workspace: 5}
	morning := time.Unix(1_800_000_000/86400*86400, 0).Add(time.Hour)
	admit := func(source string, at time.Time) domain.DailyUse {
		t.Helper()
		u, err := q.at(at).AdmitDaily(ctx, ws, source, limits)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	for range 3 {
		if u := admit(noisy, morning); u.Refused() {
			t.Fatalf("%+v", u)
		}
	}
	for range 10 {
		if u := admit(noisy, morning); !u.SourceOver || u.WorkspaceOver {
			t.Fatalf("%+v", u)
		}
	}
	if u := admit(quiet, morning); u.Refused() || u.Workspace != 4 {
		t.Fatalf("what was refused was counted: %+v", u)
	}
	admit(quiet, morning)
	if u := admit(quiet, morning); u.SourceOver || !u.WorkspaceOver {
		t.Fatalf("%+v", u)
	}
	if u := admit(noisy, morning.Add(22*time.Hour)); !u.SourceOver {
		t.Fatalf("the day was given back before it passed: %+v", u)
	}
	if u := admit(noisy, morning.Add(36*time.Hour)); u.Refused() {
		t.Fatalf("%+v", u)
	}
}

func TestARefundedEventLeavesItsRoomEvenWhenTheSenderHungUp(t *testing.T) {
	q := newQuota(t)
	ws, source, l := uuid.NewString(), uuid.NewString(), domain.DailyLimits{Source: 1, Workspace: 1}
	for i := range 3 {
		ctx, hangUp := context.WithCancel(context.Background())
		if u, err := q.AdmitDaily(ctx, ws, source, l); err != nil || u.Refused() {
			t.Fatalf("%d: %+v %v", i, u, err)
		}
		hangUp()
		if err := q.RefundDaily(ctx, ws, source, l); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWithoutADailyLimitNothingIsRefused(t *testing.T) {
	q := newQuota(t)
	for range 5 {
		if u, err := q.AdmitDaily(context.Background(), "w", "s", domain.DailyLimits{}); err != nil || u.Refused() {
			t.Fatalf("%+v %v", u, err)
		}
	}
}
