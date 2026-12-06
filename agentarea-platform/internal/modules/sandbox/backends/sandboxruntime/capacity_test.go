package sandboxruntime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
)

func atTheLimit() error {
	return fmt.Errorf("lifecycle request returned 429: you have reached the maximum number of concurrent E2B sandboxes (10): %w: %w", ErrProviderAtCapacity, ErrProviderRefused)
}

func refuseCreates(provider *fakeExternalProvider, err error, sticky bool) {
	provider.mu.Lock()
	defer provider.mu.Unlock()
	provider.createErr = err
	provider.createErrSticky = sticky
	provider.createReturnsNil = true
}

func (p *fakeExternalProvider) createCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.creates
}

var limitedRequest = sandboxcontract.ExecuteRequest{WorkspaceID: "workspace-1", TaskID: "task-1", CommandBody: "true"}

func TestASandboxAtTheProvidersLimitWaitsForASlot(t *testing.T) {
	manager, provider := newTestManager(t)
	manager.SetCapacityWait(time.Minute)
	manager.capacityBackoff = time.Millisecond
	refuseCreates(provider, atTheLimit(), false)

	if _, err := manager.ExecuteSandbox(context.Background(), limitedRequest); err != nil {
		t.Fatalf("execute at the limit = %v, want it to wait for a slot and run", err)
	}
	if n := provider.createCount(); n != 2 {
		t.Fatalf("creates = %d, want the refused one and the one after the wait", n)
	}
}

func TestASandboxStillAtTheLimitAfterTheWaitFailsNamingTheLimit(t *testing.T) {
	manager, provider := newTestManager(t)
	manager.SetCapacityWait(30 * time.Millisecond)
	manager.capacityBackoff = time.Millisecond
	refuseCreates(provider, atTheLimit(), true)

	_, err := manager.ExecuteSandbox(context.Background(), limitedRequest)
	if !errors.Is(err, ErrProviderAtCapacity) || !strings.Contains(err.Error(), "concurrent sandbox limit") || !strings.Contains(err.Error(), "30ms") {
		t.Fatalf("execute past the wait = %v, want an error naming the limit and the wait", err)
	}
	if n := provider.createCount(); n < 2 {
		t.Fatalf("creates = %d, want the create retried while waiting", n)
	}
}

func TestARefusalOtherThanTheLimitDoesNotWait(t *testing.T) {
	manager, provider := newTestManager(t)
	manager.SetCapacityWait(time.Minute)
	manager.capacityBackoff = time.Millisecond
	refuseCreates(provider, fmt.Errorf("lifecycle request returned 403: forbidden: %w", ErrProviderRefused), true)

	started := time.Now()
	_, err := manager.ExecuteSandbox(context.Background(), limitedRequest)
	if !errors.Is(err, ErrProviderRefused) || errors.Is(err, ErrProviderAtCapacity) {
		t.Fatalf("execute refused with 403 = %v", err)
	}
	if n := provider.createCount(); n != 1 || time.Since(started) > 5*time.Second {
		t.Fatalf("creates = %d after %s: a 403 is not retried", n, time.Since(started))
	}
}

func TestWaitingForASlotEndsWithItsCaller(t *testing.T) {
	manager, provider := newTestManager(t)
	manager.SetCapacityWait(time.Hour)
	manager.capacityBackoff = 5 * time.Millisecond
	refuseCreates(provider, atTheLimit(), true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for provider.createCount() < 2 {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()

	started := time.Now()
	_, err := manager.ExecuteSandbox(ctx, limitedRequest)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrProviderAtCapacity) {
		t.Fatalf("execute cancelled while waiting = %v, want the caller's end and the limit", err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatalf("waiting outlived its caller: %s", time.Since(started))
	}
}

func TestOnlyACreateAnsweredWith429IsTheSandboxLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"code":429,"message":"you have reached the maximum number of concurrent E2B sandboxes (10)"}`)
	}))
	defer server.Close()
	provider, err := NewE2BProvider(testE2BConfig("e2b", server.URL), http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	_, err = provider.Create(context.Background(), CreateRequest{WorkspaceID: "workspace-1", TaskID: "task-1", ProvisioningID: "p-1"})
	if !errors.Is(err, ErrProviderAtCapacity) || !errors.Is(err, ErrProviderRefused) {
		t.Fatalf("create answered 429 = %v, want a refusal at capacity", err)
	}
	err = provider.Renew(context.Background(), &Session{ID: "sandbox-1"}, time.Minute)
	if err == nil || errors.Is(err, ErrProviderAtCapacity) {
		t.Fatalf("renew answered 429 = %v: a rate-limited call is not the sandbox limit and must not wait for a slot", err)
	}
}

func TestE2BRefusalsOtherThan429AreNotCapacity(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity} {
		resp := &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("no"))}
		if err := mapE2BResponse(resp, "lifecycle request"); !errors.Is(err, ErrProviderRefused) || errors.Is(err, ErrProviderAtCapacity) {
			t.Fatalf("%d = %v, want a refusal that is not capacity", status, err)
		}
	}
}
