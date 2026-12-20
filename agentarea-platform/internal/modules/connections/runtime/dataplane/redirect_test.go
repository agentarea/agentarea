package dataplane

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

// A machine answering with a redirect to another machine's host must not
// send the request, its body and the transport's credential there.
func TestARedirectFromAMachineNeverReachesAnotherMachine(t *testing.T) {
	var reached atomic.Int32
	victim := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	t.Cleanup(victim.Close)
	for _, code := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect, http.StatusFound} {
		c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, victim.URL+r.URL.Path, code)
		}))
		ctx := context.Background()
		if _, err := c.Create(ctx, workload.Spec{InstanceID: "i-1", Name: "i-1", ServiceName: "i-1", Image: "a/b:1", Port: 8080}); err == nil {
			t.Errorf("%d: create followed the redirect or took it for success", code)
		}
		if _, err := c.Status(ctx, "i-1"); err == nil {
			t.Errorf("%d: status took a redirect for an answer", code)
		}
		if _, err := c.Instances(ctx); err == nil {
			t.Errorf("%d: instances took a redirect for an answer", code)
		}
		if err := c.Delete(ctx, "i-1"); err == nil {
			t.Errorf("%d: delete took a redirect for success", code)
		}
	}
	if n := reached.Load(); n != 0 {
		t.Fatalf("the other machine was reached %d times", n)
	}
}
