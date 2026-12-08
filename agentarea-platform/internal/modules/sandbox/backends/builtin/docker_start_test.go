package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/warmpool"
	"github.com/google/uuid"
)

func TestTheDockerBackendStartsACommandRightBeforeTheExecutorRunsIt(t *testing.T) {
	var executes, startedBefore atomic.Int32
	healthy := atomic.Bool{}
	incarnation := uuid.NewString()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			if !healthy.Load() {
				http.Error(w, "down", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "waiting", "incarnation": incarnation})
		case "/execute":
			executes.Add(1)
			_ = json.NewEncoder(w).Encode(warmpool.ExecuteResponse{})
		default:
			http.Error(w, "unexpected request", http.StatusNotFound)
		}
	}))
	defer server.Close()
	backend := sharedExecutor(server.URL)
	starts := 0
	ctx := sandboxcontract.WithStart(context.Background(), func(context.Context) error {
		starts++
		startedBefore.Store(executes.Load())
		return nil
	})
	req := warmpool.ExecuteRequest{WorkspaceID: "workspace-1", TaskID: "task-1", CommandBody: "true"}

	if _, err := backend.ExecuteSandbox(ctx, req); !errors.Is(err, sandboxcontract.ErrNotStarted) || starts != 0 {
		t.Fatalf("an executor that is down: error %v, %d starts", err, starts)
	}
	healthy.Store(true)
	if _, err := backend.ExecuteSandbox(ctx, req); err != nil {
		t.Fatal(err)
	}
	if starts != 1 || startedBefore.Load() != 0 || executes.Load() != 1 {
		t.Fatalf("%d starts, %d executes before the start, %d executes", starts, startedBefore.Load(), executes.Load())
	}
}
