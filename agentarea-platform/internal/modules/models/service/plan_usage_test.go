package service

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func usageBackend(t *testing.T, status int, body string) (*httptest.Server, *wire) {
	t.Helper()
	w := &wire{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.record(r)
		rw.WriteHeader(status)
		_, _ = io.WriteString(rw, body)
	}))
	t.Cleanup(srv.Close)
	return srv, w
}

func TestPlanUsageIsAskedOfTheAccountBesideTheCodexEndpoint(t *testing.T) {
	srv, w := usageBackend(t, 200, `{"plan_type":"plus","rate_limit":{"allowed":true,"limit_reached":false,
		"primary_window":{"used_percent":61,"limit_window_seconds":18000,"reset_after_seconds":9,"reset_at":1798023608},
		"secondary_window":{"used_percent":90,"limit_window_seconds":604800,"reset_after_seconds":9,"reset_at":1798326774}}}`)
	e := newChatGPTEnv(t, srv.URL+"/backend-api/codex")
	e.store(t, "r0", time.Hour)
	q, err := e.svc.PlanUsage(e.ctx, uuid.MustParse(e.config.ID))
	if err != nil {
		t.Fatal(err)
	}
	if q.Primary.UsedPercent != 61 || *q.Primary.WindowMinutes != 300 || *q.Primary.ResetsAt != 1798023608 ||
		q.Secondary.UsedPercent != 90 || *q.Secondary.WindowMinutes != 10080 {
		t.Fatalf("usage = %+v / %+v", q.Primary, q.Secondary)
	}
	if !w.carries("GET /backend-api/wham/usage\n") || !w.carries("Authorization: Bearer access-R0") || !w.carries("acc-1") {
		t.Errorf("request = %v", w.seen)
	}
}

func TestPlanUsageFailuresSayWhoseTheyAre(t *testing.T) {
	status := func(err error) int {
		var he *HTTPError
		if errors.As(err, &he) {
			return he.Status
		}
		return 0
	}
	srv, w := usageBackend(t, 500, `{}`)
	e := newChatGPTEnv(t, srv.URL)
	if _, err := e.svc.PlanUsage(e.ctx, uuid.MustParse(e.config.ID)); status(err) != 409 || w.count() != 0 {
		t.Errorf("not signed in: %v after %d requests", err, w.count())
	}
	e.store(t, "r0", time.Hour)
	if _, err := e.svc.PlanUsage(e.ctx, uuid.MustParse(e.config.ID)); status(err) != 502 {
		t.Errorf("backend down: %v", err)
	}
	if _, err := e.svc.PlanUsage(e.ctx, uuid.New()); status(err) != 404 {
		t.Errorf("unknown configuration: %v", err)
	}
}
