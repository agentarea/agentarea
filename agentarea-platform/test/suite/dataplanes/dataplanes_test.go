//go:build suite

// Package dataplanes pins a workspace's own machines (ADR-0075): join tokens,
// the join that trades one for a machine key, the machines list and revoke,
// and the MCP connection that names the machine it runs on (ADR-0077).
package dataplanes

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	h "github.com/agentarea/agentarea/agentarea-platform/test/suite/harness"
)

func TestMain(m *testing.M) { h.Main(m) }

// deployment is whether the stack has data planes (AGENTAREA_MCP_TUNNEL_SECRET
// set): without them no join route is mounted.
var deployment struct {
	once sync.Once
	on   bool
}

func dataplanesOn(t *testing.T, w *h.Workspace) bool {
	t.Helper()
	deployment.once.Do(func() {
		deployment.on = w.Anonymous.Post(t, "/v1/dataplanes/join", map[string]any{}).Status != http.StatusNotFound
	})
	return deployment.on
}

// withDataplanes skips a test of machines on a stack without data planes,
// which TestADeploymentWithoutDataPlanesAdmitsNoMachine pins.
func withDataplanes(t *testing.T, w *h.Workspace) {
	t.Helper()
	if !dataplanesOn(t, w) {
		t.Skip("this deployment has no data planes (AGENTAREA_MCP_TUNNEL_SECRET unset)")
	}
}

func TestADeploymentWithoutDataPlanesAdmitsNoMachine(t *testing.T) {
	w := h.NewWorkspace(t)
	if dataplanesOn(t, w) {
		t.Skip("this deployment has data planes")
	}
	off := h.Problem(http.StatusConflict, "http_error", "data planes are not enabled on this deployment")
	w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "office"}).Match(off)
	dockerConnection(t, w.Owner, w, "browser", "00000000-0000-0000-0000-000000000001").Expect(http.StatusUnprocessableEntity)
	dockerConnection(t, w.Owner, w, "pool", "machines").Expect(http.StatusUnprocessableEntity)
	if left := w.Owner.Get(t, w.Path("/dataplanes/join-tokens")).Expect(http.StatusOK).Array(); len(left) != 0 {
		t.Fatalf("tokens %v", left)
	}
	join(t, w, "aadpj_not-a-token-not-a-token-not-a-token", "box").Expect(http.StatusNotFound)
	w.Anonymous.Get(t, "/v1/dataplanes/connect").Expect(http.StatusNotFound)
}

func join(t *testing.T, w *h.Workspace, token, name string) *h.Response {
	t.Helper()
	return w.Anonymous.Post(t, "/v1/dataplanes/join", map[string]any{
		"token": token, "name": name, "version": "suite", "backend": "docker",
	})
}

// dockerConnection creates an image server and its connection, on machine
// when it is not empty.
// dockerConnection creates a docker connection on machine; "machines" runs
// it on any of the workspace's machines, "" on the platform.
func dockerConnection(t *testing.T, c *h.Client, w *h.Workspace, name, machine string) *h.Response {
	t.Helper()
	inst := map[string]any{"name": name}
	switch machine {
	case "":
	case "machines":
		inst["run_on"] = "machines"
	default:
		inst["dataplane_id"] = machine
	}
	return c.Post(t, w.Path("/connections/mcp/with-spec"), map[string]any{
		"server":   map[string]any{"name": name + " server", "description": "suite server", "docker_image_url": "ghcr.io/acme/browser:1"},
		"instance": inst,
	})
}

func TestAJoinTokenAdmitsMachinesUntilItIsRevoked(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	created := w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "office"}).Expect(http.StatusCreated).Object()
	token, _ := created["token"].(string)
	if !strings.HasPrefix(token, "aadpj_") || created["prefix"] == nil {
		t.Fatalf("created %v", created)
	}
	listed := w.Owner.Get(t, w.Path("/dataplanes/join-tokens")).Expect(http.StatusOK).Array()
	if len(listed) != 1 || listed[0].(map[string]any)["token"] != nil {
		t.Fatalf("a listed token shows its secret or is missing: %v", listed)
	}

	first := join(t, w, token, "box-1").Expect(http.StatusCreated).Object()
	join(t, w, token, "box-2").Expect(http.StatusCreated)
	if key, _ := first["key"].(string); !strings.HasPrefix(key, "aadpk_") || first["workspace_id"] != w.ID {
		t.Fatalf("joined %v", first)
	}
	machines := w.Owner.Get(t, w.Path("/dataplanes")).Expect(http.StatusOK).Array()
	if len(machines) != 2 {
		t.Fatalf("machines %v", machines)
	}
	for _, m := range machines {
		if m.(map[string]any)["connected"] != false {
			t.Fatalf("a machine with no socket is connected: %v", m)
		}
	}

	w.Owner.Delete(t, w.Path("/dataplanes/join-tokens/"+created["id"].(string))).Expect(http.StatusNoContent)
	join(t, w, token, "box-3").Expect(http.StatusUnauthorized)

	w.Owner.Delete(t, w.Path("/dataplanes/"+first["id"].(string))).Expect(http.StatusNoContent)
	// A revoked machine leaves the graph, so it is no longer listed.
	left := w.Owner.Get(t, w.Path("/dataplanes")).Expect(http.StatusOK).Array()
	if len(left) != 1 || left[0].(map[string]any)["name"] != "box-2" {
		t.Fatalf("after revoke %v", left)
	}
	w.Owner.Delete(t, w.Path("/dataplanes/"+first["id"].(string))).Expect(http.StatusNotFound, http.StatusForbidden)
}

func TestAMachineKeyIsNotAJoinToken(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	created := w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "office"}).Expect(http.StatusCreated).Object()
	joined := join(t, w, created["token"].(string), "box").Expect(http.StatusCreated).Object()
	join(t, w, joined["key"].(string), "again").Expect(http.StatusUnauthorized)
	join(t, w, "aadpj_not-a-token-not-a-token-not-a-token", "box").Expect(http.StatusUnauthorized)
}

func TestOnlyWorkspaceAdminsManageMachines(t *testing.T) {
	w := h.NewWorkspace(t)
	for _, c := range []*h.Client{w.Member, w.Outsider} {
		c.Get(t, w.Path("/dataplanes/join-tokens")).Expect(http.StatusForbidden, http.StatusNotFound)
		c.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "x"}).Expect(http.StatusForbidden, http.StatusNotFound)
	}
	w.Member.Get(t, w.Path("/dataplanes")).Expect(http.StatusForbidden)
}

func TestAConnectionRunsOnAMachineOnlyItsAdminsName(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	token := w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "office"}).Expect(http.StatusCreated).Object()["token"].(string)
	machine := join(t, w, token, "box").Expect(http.StatusCreated).Object()["id"].(string)

	created := dockerConnection(t, w.Owner, w, "browser", machine).Expect(http.StatusCreated).Object()
	mcp := created["mcp"].(map[string]any)
	if mcp["dataplane_id"] != machine || mcp["run_on"] != "machine" {
		t.Fatalf("created %v", mcp)
	}
	plain := dockerConnection(t, w.Owner, w, "plain", "").Expect(http.StatusCreated).Object()
	if plain["mcp"].(map[string]any)["dataplane_id"] != nil || plain["mcp"].(map[string]any)["run_on"] != "platform" {
		t.Fatalf("a connection naming no machine runs on one: %v", plain["mcp"])
	}
	dockerConnection(t, w.Member, w, "theirs", machine).Expect(http.StatusUnprocessableEntity)
	dockerConnection(t, w.Owner, w, "nowhere", "00000000-0000-0000-0000-000000000001").Expect(http.StatusUnprocessableEntity)

	path := w.Path("/connections/" + created["id"].(string))
	cleared := w.Owner.Patch(t, path, map[string]any{"mcp": map[string]any{"dataplane_id": nil}}).Expect(http.StatusOK).Object()
	if cleared["mcp"].(map[string]any)["dataplane_id"] != nil {
		t.Fatalf("cleared %v", cleared["mcp"])
	}
	again := w.Owner.Patch(t, path, map[string]any{"mcp": map[string]any{"dataplane_id": machine}}).Expect(http.StatusOK).Object()
	if again["mcp"].(map[string]any)["dataplane_id"] != machine {
		t.Fatalf("set again %v", again["mcp"])
	}
	anywhere := w.Owner.Patch(t, path, map[string]any{"mcp": map[string]any{"run_on": "machines"}}).Expect(http.StatusOK).Object()
	if m := anywhere["mcp"].(map[string]any); m["run_on"] != "machines" || m["dataplane_id"] != nil {
		t.Fatalf("any machine %v", m)
	}
	w.Owner.Patch(t, path, map[string]any{"mcp": map[string]any{"run_on": "machines", "dataplane_id": machine}}).Expect(http.StatusUnprocessableEntity)
	w.Owner.Patch(t, path, map[string]any{"mcp": map[string]any{"run_on": "cloud"}}).Expect(http.StatusUnprocessableEntity)
}

func TestAConnectionRunsOnAnyMachineOnlyWhenItsCallerManagesThem(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	created := dockerConnection(t, w.Owner, w, "pool", "machines").Expect(http.StatusCreated).Object()
	if m := created["mcp"].(map[string]any); m["run_on"] != "machines" || m["dataplane_id"] != nil {
		t.Fatalf("created %v", m)
	}
	dockerConnection(t, w.Member, w, "theirs", "machines").Expect(http.StatusForbidden)
}

func TestARegistryCredentialNamesASecretAndNeverShowsIt(t *testing.T) {
	w := h.NewWorkspace(t)
	secret := w.Owner.Post(t, w.Path("/secrets"), map[string]any{"name": "ghcr-token", "value": "ghp_suite-secret-value"}).
		Expect(http.StatusCreated).Object()
	secretID := secret["id"].(string)
	path := w.Path("/dataplanes/registry-credentials")

	created := w.Owner.Post(t, path, map[string]any{"registry": "https://GHCR.io/", "username": "bot", "secret_id": secretID}).
		Expect(http.StatusCreated).Match(map[string]any{
		"id": h.AnyUUID, "registry": "ghcr.io", "username": "bot", "secret_id": secretID, "created_by": h.Any, "created_at": h.AnyTimestamp,
	}).Object()
	listed := w.Owner.Get(t, path).Expect(http.StatusOK)
	if strings.Contains(string(listed.Body), "ghp_suite-secret-value") || len(listed.Array()) != 1 {
		t.Fatalf("listed %s", listed.Body)
	}
	w.Owner.Post(t, path, map[string]any{"registry": "ghcr.io", "username": "other", "secret_id": secretID}).Expect(http.StatusConflict)
	w.Owner.Post(t, path, map[string]any{"registry": "ghcr.io/acme", "username": "bot", "secret_id": secretID}).Expect(http.StatusBadRequest)
	w.Owner.Post(t, path, map[string]any{"registry": "quay.io", "username": "bot", "secret_id": "00000000-0000-0000-0000-000000000000"}).
		Expect(http.StatusBadRequest)

	// The credential references its secret: the secret cannot go while it does.
	w.Owner.Delete(t, w.Path("/secrets/"+secretID)).Expect(http.StatusConflict)

	id := created["id"].(string)
	w.Owner.Delete(t, path+"/"+id).Expect(http.StatusNoContent)
	w.Owner.Delete(t, path+"/"+id).Expect(http.StatusNotFound)
	w.Owner.Delete(t, w.Path("/secrets/"+secretID)).Expect(http.StatusNoContent)
}

func TestOnlyWorkspaceAdminsManageRegistryCredentials(t *testing.T) {
	w := h.NewWorkspace(t)
	secret := w.Owner.Post(t, w.Path("/secrets"), map[string]any{"name": "ghcr-token", "value": "x-secret-value"}).Expect(http.StatusCreated).Object()
	body := map[string]any{"registry": "ghcr.io", "username": "bot", "secret_id": secret["id"]}
	for _, c := range []*h.Client{w.Member, w.Outsider} {
		c.Get(t, w.Path("/dataplanes/registry-credentials")).Expect(http.StatusForbidden, http.StatusNotFound)
		c.Post(t, w.Path("/dataplanes/registry-credentials"), body).Expect(http.StatusForbidden, http.StatusNotFound)
	}
	created := w.Owner.Post(t, w.Path("/dataplanes/registry-credentials"), body).Expect(http.StatusCreated).Object()
	w.Member.Delete(t, w.Path("/dataplanes/registry-credentials/"+created["id"].(string))).Expect(http.StatusForbidden)
}

func TestAJoinTokenAdmitsAsManyMachinesAsItsUses(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	created := w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "dev boxes", "max_uses": 1}).
		Expect(http.StatusCreated).Object()
	if fmt.Sprint(created["max_uses"]) != "1" || created["labels"] != nil {
		t.Fatalf("created %v", created)
	}
	join(t, w, created["token"].(string), "box-1").Expect(http.StatusCreated)
	join(t, w, created["token"].(string), "box-2").Expect(http.StatusUnauthorized)
	machines := w.Owner.Get(t, w.Path("/dataplanes")).Expect(http.StatusOK).Array()
	if m := machines[0].(map[string]any); len(machines) != 1 || m["labels"] != nil || m["reported_labels"] != nil {
		t.Fatalf("machines %v", machines)
	}
}

// TestAHarnessClientIsBoundOnlyToAMachineThatRunsHarnesses pins ADR-0076's binding: a machine
// that has not said it runs harnesses takes no client, and a client that is not a harness binds
// to none.
func TestAHarnessClientIsBoundOnlyToAMachineThatRunsHarnesses(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	created := w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "office"}).Expect(http.StatusCreated).Object()
	machine := join(t, w, created["token"].(string), "box").Expect(http.StatusCreated).Object()["id"].(string)
	codex := w.Owner.Post(t, w.Path("/clients/"), map[string]any{"name": "Laptop", "kind": "codex"}).Expect(http.StatusCreated).Object()["id"].(string)
	w.Owner.Put(t, w.Path("/clients/"+codex+"/dataplane"), map[string]any{"dataplane_id": machine}).
		Match(h.Problem(http.StatusUnprocessableEntity, "http_error", "the machine is not one of the workspace's machines that run harnesses"))
	w.Owner.Put(t, w.Path("/clients/"+codex+"/dataplane"), map[string]any{"dataplane_id": "00000000-0000-4000-8000-000000000009"}).
		Expect(http.StatusUnprocessableEntity)
	if got := w.Owner.Put(t, w.Path("/clients/"+codex+"/dataplane"), map[string]any{"dataplane_id": nil}).Expect(http.StatusOK).Object(); got["dataplane_id"] != nil {
		t.Fatalf("unbound %v", got)
	}
	w.Member.Put(t, w.Path("/clients/"+codex+"/dataplane"), map[string]any{"dataplane_id": nil}).Expect(http.StatusForbidden, http.StatusNotFound)
}

// TestATaskFileIsUploadedOnlyWithTheKeyOfTheMachineItsClientRunsOn pins the upload route: a
// person's token is no machine key, and a machine key reaches only its own clients' tasks.
func TestATaskFileIsUploadedOnlyWithTheKeyOfTheMachineItsClientRunsOn(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	const task = "00000000-0000-4000-8000-000000000002"
	upload := h.Request{Method: http.MethodPut, Path: "/v1/runner/tasks/" + task + "/files/out.txt", Body: []byte("x")}
	w.Owner.Do(t, upload).Match(h.Problem(http.StatusUnauthorized, "http_error", "Only the key of the machine the task's client runs on is accepted"))
	created := w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{"name": "office"}).Expect(http.StatusCreated).Object()
	key := join(t, w, created["token"].(string), "box").Expect(http.StatusCreated).Object()["key"].(string)
	h.Bearer(t, "machine", key).Do(t, upload).Match(h.Problem(http.StatusNotFound, "not_found", "Task not found"))
}
