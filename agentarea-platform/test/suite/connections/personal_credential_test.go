//go:build suite

package connections

import (
	"net/http"
	"testing"

	h "github.com/agentarea/agentarea/agentarea-platform/test/suite/harness"
)

const (
	notCredentialOwner = "Only this connection's owner can change where its credential is sent."
	notCredentialUser  = "Only this connection's owner, or someone it was lent to, can send requests with its credential."
	redirectsPersonal  = "A personal connection someone else added uses this server: only its owner can change where its credential is sent."
)

func refused(detail string) map[string]any {
	return h.Problem(http.StatusForbidden, "http_error", detail)
}

// The member adds a personal connection; the owner administers the workspace,
// so it holds edit on it, but did not add it. Before, that edit let the admin
// point the connection at another host and receive the member's credential.
func TestPersonalOpenAPIConnectionCredentialIsTheCreators(t *testing.T) {
	w := h.NewWorkspace(t)
	base := w.Path("/connections/")
	id := str(t, w.Member.Post(t, base, apiConnection("CRM", map[string]any{
		"base_url": publicBase, "spec_content": petstore(),
		"custom_headers": []any{map[string]any{"name": "X-Api-Key", "value": "member-key"}},
	})).Expect(http.StatusCreated).Object(), "id")
	path := base + id

	for _, body := range []map[string]any{
		{"base_url": "https://8.8.8.8/v1"},
		{"spec_url": "https://8.8.8.8/openapi.json"},
		{"spec_content": petstore()},
		{"custom_headers": []any{map[string]any{"name": "X-Api-Key", "value": "admin-key"}}},
		{"custom_query_params": []any{map[string]any{"name": "key", "value": "admin-key", "secret": true}}},
		{"url_variables": []any{}},
	} {
		w.Owner.Patch(t, path, map[string]any{"openapi": body}).Expect(http.StatusForbidden).Match(refused(notCredentialOwner))
	}
	baseURL := func(p map[string]any) any { return obj(t, p, "openapi")["base_url"] }
	w.Owner.Post(t, path+"/discover-tools", nil).Expect(http.StatusForbidden).Match(refused(notCredentialUser))
	if got := w.Member.Get(t, path).Expect(http.StatusOK).Object(); baseURL(got) != publicBase {
		t.Fatalf("a refused patch moved the connection: %v", baseURL(got))
	}

	if p := w.Owner.Patch(t, path, map[string]any{"name": "CRM v2", "description": "renamed"}).Expect(http.StatusOK).Object(); p["name"] != "CRM v2" {
		t.Fatalf("an editor's rename %v", p)
	}
	if p := w.Member.Patch(t, path, map[string]any{"openapi": map[string]any{"base_url": "https://8.8.8.8/v1"}}).Expect(http.StatusOK).Object(); baseURL(p) != "https://8.8.8.8/v1" {
		t.Fatalf("the creator's patch %v", p)
	}
	w.Member.Post(t, path+"/discover-tools", nil).Expect(http.StatusOK)

	w.Member.Put(t, path+"/sharing", map[string]any{"shared": true}).Expect(http.StatusOK)
	if p := w.Owner.Patch(t, path, map[string]any{"openapi": map[string]any{"base_url": publicBase}}).Expect(http.StatusOK).Object(); baseURL(p) != publicBase {
		t.Fatalf("an editor's patch of a workspace connection %v", p)
	}
	w.Owner.Post(t, path+"/discover-tools", nil).Expect(http.StatusOK)
}

func TestPersonalInstanceCredentialIsTheCreators(t *testing.T) {
	w := h.NewWorkspace(t)
	inst := urlInstance(t, w.Member, w, "Search", map[string]any{"X-Api-Key": "member-key", "X-Region": "eu"})
	id := str(t, inst, "id")
	path := w.Path("/connections/" + id)
	region := func() any {
		t.Helper()
		return obj(t, obj(t, obj(t, w.Member.Get(t, path).Expect(http.StatusOK).Object(), "mcp"), "json_spec"), "headers")["X-Region"]
	}
	moved := map[string]any{"mcp": map[string]any{"json_spec": map[string]any{"headers": map[string]any{"X-Api-Key": "admin-key", "X-Region": "us"}}}}

	w.Owner.Patch(t, path, moved).Expect(http.StatusForbidden).Match(refused(notCredentialOwner))
	w.Owner.Patch(t, path, map[string]any{"mcp": map[string]any{"context_secret": "admin-context-secret-0123456789abcdef"}}).
		Expect(http.StatusForbidden).Match(refused(notCredentialOwner))
	w.Owner.Patch(t, w.Path("/mcp-servers/"+str(t, obj(t, inst, "mcp"), "server_spec_id")), map[string]any{"remote_url": "https://elsewhere.invalid/mcp"}).
		Expect(http.StatusForbidden).Match(refused(redirectsPersonal))
	for _, route := range []string{"/verify", "/discover-tools", "/test-auth"} {
		w.Owner.Post(t, path+route, nil).Expect(http.StatusForbidden).Match(refused(notCredentialUser))
	}
	if r := region(); r != "eu" {
		t.Fatalf("a refused patch changed the headers: X-Region %v", r)
	}

	if p := w.Owner.Patch(t, path, map[string]any{"name": "Search v2"}).Expect(http.StatusOK).Object(); p["name"] != "Search v2" {
		t.Fatalf("an editor's rename %v", p)
	}
	w.Member.Patch(t, path, moved).Expect(http.StatusOK)
	if r := region(); r != "us" {
		t.Fatalf("the creator's patch: X-Region %v", r)
	}
	w.Member.Post(t, path+"/test-auth", nil).Expect(http.StatusBadRequest)

	w.Member.Put(t, path+"/sharing", map[string]any{"shared": true}).Expect(http.StatusOK)
	w.Owner.Patch(t, path, map[string]any{"mcp": map[string]any{"json_spec": map[string]any{"headers": map[string]any{"X-Region": "eu"}}}}).Expect(http.StatusOK)
	w.Owner.Post(t, path+"/test-auth", nil).Expect(http.StatusBadRequest)
}

// A personal connection is lent member by member, by whoever added it alone.
func TestPersonalConnectionIsLentToOneMember(t *testing.T) {
	w := h.NewWorkspace(t)
	base := w.Path("/connections/")
	id := str(t, w.Member.Post(t, base, apiConnection("CRM", map[string]any{"base_url": publicBase, "spec_content": petstore()})).
		Expect(http.StatusCreated).Object(), "id")
	path := base + id
	person := path + "/people/" + w.People.Owner.ID
	people := func(want ...any) {
		t.Helper()
		if want == nil {
			want = []any{}
		}
		w.Member.Get(t, path+"/people").Expect(http.StatusOK).Match(map[string]any{"user_ids": want})
	}
	people()

	notOwner := refused("Only whoever added this connection can change who may use it.")
	w.Owner.Get(t, path+"/people").Expect(http.StatusForbidden).Match(notOwner)
	w.Owner.Put(t, person, nil).Expect(http.StatusForbidden).Match(notOwner)
	w.Member.Put(t, path+"/people/nobody", nil).Expect(http.StatusNotFound)

	w.Member.Put(t, person, nil).Expect(http.StatusNoContent)
	w.Member.Put(t, person, nil).Expect(http.StatusNoContent)
	people(w.People.Owner.ID)
	w.Owner.Post(t, path+"/discover-tools", nil).Expect(http.StatusOK)

	w.Member.Delete(t, person).Expect(http.StatusNoContent)
	people()
	w.Owner.Post(t, path+"/discover-tools", nil).Expect(http.StatusForbidden).Match(refused(notCredentialUser))
}
