package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/handlers"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store/storetest"
)

type rig struct {
	t     *testing.T
	h     http.Handler
	ws    string
	agent string
	svc   *service.Service
	ctx   context.Context
}

func newRig(t *testing.T) *rig {
	t.Helper()
	pool := storetest.Pool(t)
	wsv := storetest.Workspace(t, pool)
	agent := uuid.NewString()
	svc := service.New(service.Deps{Archives: storetest.Archives{},
		DB: storetest.DB{Pool: pool}, Graph: &storetest.Graph{AllowAll: true},
		Agents: storetest.Agents{Known: map[string]bool{agent: true}}, Schedules: &storetest.Schedules{},
		TriggerQueue: "trigger-schedules", ModelKinds: noModels{},
	})
	errs := httpx.NewErrors("http://api.test", slog.Default(), handlers.MapError)
	r := chi.NewRouter()
	caller := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := authn.WithCaller(req.Context(), authn.Caller{Principal: authn.Principal{UserID: "u1"}, Workspace: wsv})
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	}
	handlers.Mount(r, errs, caller, nil, handlers.New(svc, nil, nil, nil))
	ctx := authn.WithCaller(context.Background(), authn.Caller{Principal: authn.Principal{UserID: "u1"}, Workspace: wsv})
	return &rig{t: t, h: r, ws: wsv.ID(), agent: agent, svc: svc, ctx: ctx}
}

func (g *rig) do(method, path string, body any) *httptest.ResponseRecorder {
	g.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			g.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/v1/workspaces/"+g.ws+"/triggers"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

func cronBody(agent string) map[string]any {
	return map[string]any{"name": "daily", "agent_id": agent, "trigger_type": "cron",
		"cron_expression": "0 9 * * *", "timezone": "UTC", "task_parameters": map[string]any{"text": "go"}}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return m
}

func TestCreateGetDisableDelete(t *testing.T) {
	g := newRig(t)
	rec := g.do(http.MethodPost, "/", cronBody(g.agent))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	created := decode(t, rec)
	id := created["id"].(string)
	if created["status"] != "active" || created["trigger_type"] != "cron" || created["stream_id"] != nil {
		t.Fatalf("created body = %v", created)
	}
	if _, ok := created["next_run_time"]; !ok {
		t.Fatal("next_run_time must be present as null")
	}
	if rec := g.do(http.MethodGet, "/"+id, nil); rec.Code != http.StatusOK {
		t.Fatalf("get = %d", rec.Code)
	}
	rec = g.do(http.MethodPost, "/"+id+"/disable", nil)
	if rec.Code != http.StatusOK || decode(t, rec)["is_active"] != false {
		t.Fatalf("disable = %d %s", rec.Code, rec.Body.String())
	}
	if rec := g.do(http.MethodDelete, "/"+id, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := g.do(http.MethodGet, "/"+id, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete = %d", rec.Code)
	}
}

func TestCreateStreamTriggerStatesItsMode(t *testing.T) {
	g := newRig(t)
	st, err := g.svc.CreateStream(g.ctx, "rss", "")
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"name": "digest", "agent_id": g.agent, "trigger_type": "stream", "stream_id": st.ID,
		"task_parameters": map[string]any{"text": "sum up the day"}}
	refused := func(want string) {
		t.Helper()
		rec := g.do(http.MethodPost, "/", body)
		if rec.Code != http.StatusBadRequest || decode(t, rec)["detail"] != want {
			t.Fatalf("%v = %d %s", body, rec.Code, rec.Body.String())
		}
	}
	required := `a stream trigger states how it fires: mode "each" runs once per event, mode "digest" once per batch window (set batch)`
	refused(required)
	body["batch"] = map[string]any{"window": "1d"}
	refused(required)
	body["mode"] = "each"
	refused(`mode "each" runs once per event and takes no batch; a batch window is mode "digest"`)
	body["mode"] = "daily"
	refused(`mode must be "each" or "digest"`)
	body["mode"] = "digest"
	rec := g.do(http.MethodPost, "/", body)
	if rec.Code != http.StatusCreated || decode(t, rec)["mode"] != "digest" {
		t.Fatalf("digest = %d %s", rec.Code, rec.Body.String())
	}
	delete(body, "batch")
	refused(`mode "digest" runs once per batch window: set batch with a window or max_events`)
	body["mode"] = "each"
	rec = g.do(http.MethodPost, "/", body)
	if rec.Code != http.StatusCreated || decode(t, rec)["mode"] != "each" {
		t.Fatalf("each = %d %s", rec.Code, rec.Body.String())
	}

	cron := cronBody(g.agent)
	cron["mode"] = "each"
	if rec := g.do(http.MethodPost, "/", cron); rec.Code != http.StatusBadRequest || decode(t, rec)["detail"] != "only a stream trigger takes a mode" {
		t.Fatalf("cron with mode = %d %s", rec.Code, rec.Body.String())
	}
	rec = g.do(http.MethodPost, "/", cronBody(g.agent))
	if m, ok := decode(t, rec)["mode"]; rec.Code != http.StatusCreated || !ok || m != nil {
		t.Fatalf("cron = %d %s", rec.Code, rec.Body.String())
	}
}

func TestListReturnsArray(t *testing.T) {
	g := newRig(t)
	if rec := g.do(http.MethodPost, "/", cronBody(g.agent)); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}
	rec := g.do(http.MethodGet, "/?limit=10", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "[") {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
}

type noModels struct{}

func (noModels) ModelKind(context.Context, scope.Workspace, string) (string, bool, error) {
	return "", false, nil
}

func TestRefusals(t *testing.T) {
	g := newRig(t)
	body := cronBody(g.agent)
	body["conditions"] = map[string]any{"x": 1}
	if rec := g.do(http.MethodPost, "/", body); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "LLM condition must have a 'description'") {
		t.Fatalf("conditions = %d %s", rec.Code, rec.Body.String())
	}
	body["conditions"] = map[string]any{"description": "urgent", "model_id": "4a0b2b5e-8d4f-4a52-9a43-3f3b1c1f2d10"}
	if rec := g.do(http.MethodPost, "/", body); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "does not exist in this workspace") {
		t.Fatalf("llm conditions = %d %s", rec.Code, rec.Body.String())
	}
	body["conditions"] = map[string]any{"type": "rule", "logic": "OR", "rules": []any{map[string]any{"field": "a", "operator": "exists"}}}
	if rec := g.do(http.MethodPost, "/", body); rec.Code != http.StatusCreated && rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"operator":"exists"`) {
		t.Fatalf("rule conditions = %d %s", rec.Code, rec.Body.String())
	}
	noText := cronBody(g.agent)
	noText["task_parameters"] = map[string]any{}
	rec := g.do(http.MethodPost, "/", noText)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Task text is required") {
		t.Fatalf("no text = %d %s", rec.Code, rec.Body.String())
	}
	if rec := g.do(http.MethodGet, "/"+uuid.NewString(), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown = %d", rec.Code)
	}
	if rec := g.do(http.MethodPost, "/"+uuid.NewString()+"/enable", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("enable unknown = %d", rec.Code)
	}
}
