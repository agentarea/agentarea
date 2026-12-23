package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestACallerSendsAWorkspaceFileThroughAConnection(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
	}))
	defer srv.Close()
	f := newWritesFixture(t, true, governanceapi.Policy{})
	f.svc.d.CallerFiles = func(_ context.Context, c authn.Caller, path string) (api.CallFile, error) {
		return api.CallFile{Name: path, Size: -1, Body: io.NopCloser(strings.NewReader(c.UserID + " reads " + path))}, nil
	}
	v, err := f.svc.CreateConnection(context.Background(), f.caller, ConnectionCreate{Name: "video", BaseURL: srv.URL,
		SpecContent: writesSpecOf(t, `{"openapi":"3.0.0","info":{"title":"V","version":"1"},"paths":{"/v":{"post":{"operationId":"send",
"requestBody":{"content":{"application/octet-stream":{"schema":{"type":"string","format":"binary"}}}}}}}}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	send := func(c authn.Caller) string {
		t.Helper()
		got = ""
		res, err := f.svc.CallConnectionTool(context.Background(), c, v.Connection.ID, "send", json.RawMessage(`{"body":"projects/p/v.mp4"}`))
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError != (got == "") {
			t.Fatalf("sent %q, answered %+v", got, res)
		}
		return res.Text
	}
	if send(f.caller); got != "owner reads projects/p/v.mp4" {
		t.Fatalf("sent %q", got)
	}
	turn := f.caller
	turn.BoundTaskID = "t1"
	f.svc.d.ClientCalls = passClientCalls{}
	if text := send(turn); text != "A task on a connected machine cannot send files through a connection" {
		t.Fatalf("a runner's turn: %q", text)
	}
	res, err := f.svc.CallOpenAPITool(withoutWorkspaceFiles(context.Background()), f.caller, v.Connection.ID, "send", json.RawMessage(`{"body":"projects/p/v.mp4"}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, "does not carry the workspace_files toolset") {
		t.Fatalf("tools_call of a client without workspace_files: %+v %v", res, err)
	}
	f.svc.d.Policies = writesPolicies{governanceapi.Policy{Tools: &governanceapi.Tools{Denied: []string{workspaceReadTool}}}}
	if text := send(f.caller); !strings.HasPrefix(text, "Sending a workspace file needs the right to read it: ") {
		t.Fatalf("a caller who may not read files: %q", text)
	}
	f.svc.d.Policies = writesPolicies{}
	f.svc.d.CallerFiles = func(context.Context, authn.Caller, string) (api.CallFile, error) {
		return api.CallFile{}, errors.New("s3 key secret/path refused")
	}
	if text := send(f.caller); text != "The file could not be read right now; nothing was sent" {
		t.Fatalf("a store that fails: %q", text)
	}

	conn := f.conns.rows[uuid.MustParse(v.Connection.ID)]
	out := f.svc.callOperation(context.Background(), f.ws, "owner", conn, "send", map[string]any{"body": "x"}, nil, api.OpenAPICall{Retried: true})
	if out.Success || !strings.Contains(out.Error, "may have sent the file") {
		t.Fatalf("a retried upload: %+v", out)
	}
	srv.Close()
	f.svc.d.CallerFiles = nil
	out = f.svc.callOperation(context.Background(), f.ws, "owner", conn, "send", map[string]any{"body": "x"}, nil, api.OpenAPICall{OpenFile: func(context.Context, string) (api.CallFile, error) {
		return api.CallFile{Name: "x", Size: 1, Body: io.NopCloser(strings.NewReader("x"))}, nil
	}})
	if out.Success || !strings.Contains(out.Error, "may have arrived") {
		t.Fatalf("an upload cut off: %+v", out)
	}
}

// passClientCalls runs every call.
type passClientCalls struct{ runsapi.ClientToolCalls }

func (passClientCalls) RunClientCall(ctx context.Context, _ scope.Workspace, _ runsapi.ClientToolCall, h runsapi.ClientCallHooks) (string, error) {
	_, err := h.Invoke(ctx)
	return "", err
}

func TestAClientSendsWorkspaceFilesOnlyWithTheToolsetThatReadsThem(t *testing.T) {
	f := newWritesFixture(t, true, governanceapi.Policy{})
	f.svc.d.CallerFiles = func(context.Context, authn.Caller, string) (api.CallFile, error) {
		return api.CallFile{Name: "v.mp4"}, nil
	}
	for carried, refused := range map[bool]bool{false: true, true: false} {
		_, err := f.svc.callerFiles(f.caller, carried)(context.Background(), "v.mp4")
		if _, ok := errors.AsType[*api.CallFileRefused](err); ok != refused || (!refused && err != nil) {
			t.Errorf("a client carrying the toolset %v: %v", carried, err)
		}
		if _, err := f.svc.callerFiles(f.caller, carried)(context.Background(), "upload:ab/v.mp4"); err != nil {
			t.Errorf("a file the client uploaded itself: %v", err)
		}
	}
}
