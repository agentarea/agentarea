package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric/noop"

	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway"
)

type startRefusal struct{ full bool }

func (startRefusal) Error() string             { return "refused" }
func (startRefusal) FailureReason() string     { return "no connected machine has 2.0 GiB free" }
func (startRefusal) RetryDelay() time.Duration { return time.Second }
func (r startRefusal) NoCapacity() bool        { return r.full }

// refusing is a runtime that starts nothing, and keeps the task it was asked for.
type refusing struct {
	gateway.Runtime
	err  error
	task string
}

func (r *refusing) Load(_ context.Context, id, task string) (gateway.Target, error) {
	r.task = task
	return gateway.Target{InstanceID: id, WorkspaceID: "ws"}, nil
}

func (r *refusing) Admit(context.Context, gateway.Target, string, *gateway.ColdStart) (gateway.Admission, error) {
	return gateway.Admission{}, r.err
}

// modernMCP answers in the current protocol, which a client that met the
// server once speaks without connecting first.
func modernMCP(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		result := map[string]any{"resultType": "complete", "content": []any{map[string]any{"type": "text", "text": "opened"}}}
		switch req.Method {
		case "tools/list":
			result = map[string]any{"resultType": "complete", "tools": []any{map[string]any{"name": "open", "inputSchema": map[string]any{"type": "object"}}}}
		case "server/discover":
			result = map[string]any{"resultType": "complete", "supportedVersions": []string{"2026-07-28"},
				"capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "browser", "version": "1"}}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}); err != nil {
			t.Error(err)
		}
	})
}

// A start refused for want of room is waited out by the run, whether the
// platform meets the server for the first time or knows its protocol; one
// that cannot succeed is the tool's result. Through the real gateway and its
// client.
func TestACallWithNoRoomWaitsAndAFailedStartDoesNot(t *testing.T) {
	telemetry, err := gateway.NewTelemetry(noop.Meter{}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ full, known bool }{{true, false}, {true, true}, {false, false}, {false, true}} {
		full := c.full
		f, _ := newVerifyFixture(t, http.DefaultTransport)
		if c.known {
			f.svc.d.Runtime = gwRuntime{h: modernMCP(t)}
		}
		ctx := context.Background()
		image := "ghcr.io/acme/browser:1"
		specID := f.spec(t, catalogapi.MCPSpec{Name: "browser", DockerImageURL: &image})
		v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "browser", ServerSpecID: specID, JSONSpec: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		f.waitTerminal(t, v.Instance.ID)
		if c.known {
			if res, err := f.svc.ExecuteTool(ctx, f.c.Workspace, api.MCPCall{InstanceID: v.Instance.ID, Tool: "open"}); err != nil || !res.Success {
				t.Fatalf("the first call: %+v, err %v", res, err)
			}
		}
		rt := &refusing{err: startRefusal{full: full}}
		g, err := gateway.New(gateway.Options{Runtime: rt, LeaseTTL: time.Minute, Telemetry: telemetry, Log: slog.New(slog.DiscardHandler),
			Workloads: http.DefaultTransport, URLs: http.DefaultTransport})
		if err != nil {
			t.Fatal(err)
		}
		f.svc.d.Runtime = gwRuntime{h: g}
		res, err := f.svc.ExecuteTool(ctx, f.c.Workspace, api.MCPCall{InstanceID: v.Instance.ID, TaskID: "task-1", Tool: "open"})
		waits, ok := errors.AsType[*api.ServerUnreachableError](err)
		if ok != full || ok && !waits.NoCapacity || !full && (err != nil || res.Success) {
			t.Errorf("%+v: %+v, err %v", c, res, err)
		}
		if rt.task != "task-1" {
			t.Errorf("the gateway was asked for task %q", rt.task)
		}
	}
}
