package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

func TestConnectionRoutesMountOnlyWithTheirPorts(t *testing.T) {
	s, _ := harness(t, true, nil)
	for _, p := range []string{"/connections/mcp/with-spec", "/connections/mcp/check"} {
		if code, _ := call(t, s, http.MethodPost, p, `{}`); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s without its port: %d", p, code)
		}
	}
	id := uuid.NewString()
	for _, p := range []string{"/connections/mcp/health/containers", "/connections/tool-policies", "/connections/" + id + "/consumers", "/connections/" + id + "/tool-policies"} {
		if code, _ := call(t, s, http.MethodGet, p, ""); code == http.StatusOK {
			t.Errorf("GET %s served without its port", p)
		}
	}
}

func TestConnectionAdminRoutesRefuseMembers(t *testing.T) {
	id := uuid.New()
	s, _ := harness(t, false, func(w *world) { w.instances[id] = true })
	for _, p := range []string{"/environment", "/oauth-links"} {
		if code, _ := call(t, s, http.MethodGet, "/connections/"+id.String()+p, ""); code != http.StatusForbidden {
			t.Errorf("%s for a member: %d", p, code)
		}
	}
}

func TestTestAuthNeedsAnAuthConfig(t *testing.T) {
	id := uuid.New()
	s, _ := harness(t, false, func(w *world) { w.instances[id] = true })
	code, body := call(t, s, http.MethodPost, "/connections/"+id.String()+"/test-auth", "")
	if code != http.StatusBadRequest || !strings.Contains(body, "No auth config attached to this MCP server") {
		t.Fatalf("test-auth: %d %s", code, body)
	}
}

func TestInstanceErrorShapes(t *testing.T) {
	e, ok := instanceError(&domain.SpecInvalid{Errors: []string{"a", "b"}})
	if !ok || e.Status != http.StatusUnprocessableEntity {
		t.Fatalf("spec invalid: %+v", e)
	}
	raw, err := json.Marshal(e.Extensions)
	if err != nil || !strings.Contains(string(raw), `"errors":["a","b"]`) {
		t.Fatalf("errors extension: %s %v", raw, err)
	}
	e, _ = instanceError(&service.RuntimeRetirementError{Conflict: true, Msg: "busy"})
	if e.Status != http.StatusConflict || e.Header.Get("Retry-After") != "1" {
		t.Fatalf("conflict: %+v", e)
	}
	e, _ = instanceError(&service.RuntimeRetirementError{Msg: "down"})
	if e.Status != http.StatusServiceUnavailable {
		t.Fatalf("unavailable: %+v", e)
	}
	if _, ok := instanceError(errors.New("x")); ok {
		t.Fatal("a plain error is not an instance error")
	}
}

func TestCreatedIs202ForContainers(t *testing.T) {
	for transport, want := range map[string]int{domain.TransportURL: http.StatusCreated, domain.TransportDocker: http.StatusAccepted, domain.TransportCommand: http.StatusAccepted} {
		v := service.InstanceView{Instance: domain.Instance{ID: uuid.NewString(), Transport: transport, JSONSpec: map[string]any{}}}
		if got := created(v); got != want {
			t.Errorf("%s: %d, want %d", transport, got, want)
		}
	}
}

// environment lists the MCP server's set variables, and answers a service
// error as its siblings do rather than as a blanket 500.
func TestConnectionEnvironmentListsSetVariables(t *testing.T) {
	id := uuid.New()
	s, _ := harness(t, true, func(w *world) { w.instances[id] = true })
	if code, body := call(t, s, http.MethodGet, "/connections/"+id.String()+"/environment", ""); code != http.StatusOK || !strings.Contains(body, `"env_vars":[]`) {
		t.Errorf("environment: %d %s", code, body)
	}
}
