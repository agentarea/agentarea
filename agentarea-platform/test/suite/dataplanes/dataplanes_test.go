//go:build suite

// Package dataplanes pins a workspace's own machines (ADR-0075): join tokens,
// the join that trades one for a machine key, the machines list and revoke,
// and where the workspace runs its MCP servers.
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
	w.Owner.Put(t, w.Path("/dataplanes/execution"), map[string]any{"execution": "dataplanes"}).Match(off)
	w.Owner.Put(t, w.Path("/dataplanes/execution"), map[string]any{"execution": "platform"}).Expect(http.StatusOK)
	if got := w.Owner.Get(t, w.Path("/dataplanes/execution")).Expect(http.StatusOK).Object(); got["execution"] != "platform" {
		t.Fatalf("execution %v", got)
	}
	if left := w.Owner.Get(t, w.Path("/dataplanes/join-tokens")).Expect(http.StatusOK).Array(); len(left) != 0 {
		t.Fatalf("tokens %v", left)
	}
	join(t, w, "aadpj_not-a-token-not-a-token-not-a-token", "box").Expect(http.StatusNotFound)
	w.Anonymous.Get(t, "/v1/dataplanes/connect").Expect(http.StatusNotFound)
}

func join(t *testing.T, w *h.Workspace, token, name string) *h.Response {
	t.Helper()
	return w.Anonymous.Post(t, "/v1/dataplanes/join", map[string]any{
		"token": token, "name": name, "labels": map[string]string{"zone": "office"}, "version": "suite", "backend": "docker",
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
		c.Put(t, w.Path("/dataplanes/execution"), map[string]any{"execution": "dataplanes"}).Expect(http.StatusForbidden, http.StatusNotFound)
	}
	w.Member.Get(t, w.Path("/dataplanes")).Expect(http.StatusForbidden)
}

func TestTheWorkspaceChoosesWhereItsMCPServersRun(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	got := w.Owner.Get(t, w.Path("/dataplanes/execution")).Expect(http.StatusOK).Object()
	if got["execution"] != "platform" {
		t.Fatalf("default %v", got)
	}
	put := w.Owner.Put(t, w.Path("/dataplanes/execution"), map[string]any{
		"execution": "dataplanes", "selector": map[string]string{"zone": "office"},
	}).Expect(http.StatusOK).Object()
	if put["execution"] != "dataplanes" || put["selector"].(map[string]any)["zone"] != "office" {
		t.Fatalf("put %v", put)
	}
	w.Owner.Put(t, w.Path("/dataplanes/execution"), map[string]any{"execution": "elsewhere"}).Expect(http.StatusBadRequest, http.StatusUnprocessableEntity)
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

func TestAMachineCarriesItsTokensLabelsAndOnlyAdminsChangeThem(t *testing.T) {
	w := h.NewWorkspace(t)
	withDataplanes(t, w)
	created := w.Owner.Post(t, w.Path("/dataplanes/join-tokens"), map[string]any{
		"name": "dev boxes", "labels": map[string]string{"env": "dev"}, "max_uses": 1,
	}).Expect(http.StatusCreated).Object()
	if created["labels"].(map[string]any)["env"] != "dev" || fmt.Sprint(created["max_uses"]) != "1" {
		t.Fatalf("created %v", created)
	}
	joined := join(t, w, created["token"].(string), "box-1").Expect(http.StatusCreated).Object()
	join(t, w, created["token"].(string), "box-2").Expect(http.StatusUnauthorized)

	machines := w.Owner.Get(t, w.Path("/dataplanes")).Expect(http.StatusOK).Array()
	m := machines[0].(map[string]any)
	if m["labels"].(map[string]any)["env"] != "dev" || m["labels"].(map[string]any)["zone"] != nil ||
		m["reported_labels"].(map[string]any)["zone"] != "office" {
		t.Fatalf("a machine's own labels became its placement labels: %v", m)
	}
	path := w.Path("/dataplanes/" + joined["id"].(string) + "/labels")
	w.Member.Put(t, path, map[string]any{"labels": map[string]string{"env": "prod"}}).Expect(http.StatusNotFound, http.StatusForbidden)
	set := w.Owner.Put(t, path, map[string]any{"labels": map[string]string{"env": "prod"}}).Expect(http.StatusOK).Object()
	if set["labels"].(map[string]any)["env"] != "prod" {
		t.Fatalf("set %v", set)
	}
}
