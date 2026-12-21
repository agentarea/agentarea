package dataplane

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

// A create includes pulling the image, which on a machine that has never seen
// it takes longer than any other call: it runs on the caller's startup budget,
// not on the client's per-call timeout. Every other call keeps that timeout.
func TestCreateRunsOnTheCallersBudgetAndOtherCallsOnTheClients(t *testing.T) {
	const slow = 200 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(slow)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(workload.Status{})
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(ClientConfig{BaseURL: srv.URL, Token: testToken, Timeout: 50 * time.Millisecond}, http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.Create(ctx, workload.Spec{InstanceID: "i-1", Name: "i-1", ServiceName: "i-1", Image: "a/b:1", Port: 8080}); err != nil {
		t.Fatalf("a create slower than the client's timeout but inside the caller's budget failed: %v", err)
	}
	if _, err := c.Status(ctx, "i-1"); err == nil {
		t.Fatal("a status slower than the client's timeout succeeded")
	}

	short, cancelShort := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelShort()
	if _, err := c.Create(short, workload.Spec{InstanceID: "i-1", Name: "i-1", ServiceName: "i-1", Image: "a/b:1", Port: 8080}); err == nil {
		t.Fatal("a create outlived the caller's budget")
	}
}

// A create whose caller set no deadline is still bounded, by the client's timeout.
func TestCreateWithoutADeadlineKeepsTheClientsTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(200 * time.Millisecond) }))
	t.Cleanup(srv.Close)
	c, err := NewClient(ClientConfig{BaseURL: srv.URL, Token: testToken, Timeout: 50 * time.Millisecond}, http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Create(context.Background(), workload.Spec{InstanceID: "i-1", Name: "i-1", ServiceName: "i-1", Image: "a/b:1", Port: 8080}); err == nil {
		t.Fatal("an unbounded create was not cut at the client's timeout")
	}
}
