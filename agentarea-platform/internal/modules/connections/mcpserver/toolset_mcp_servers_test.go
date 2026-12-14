package mcpserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

type fakeMCPServers struct{ *recorder }

func (f fakeMCPServers) GetSpec(_ context.Context, _ authn.Caller, id string) (connectionsapi.MCPSpec, error) {
	f.saw("spec %s", id)
	if id == "gone" {
		return connectionsapi.MCPSpec{}, connectionsapi.ErrNotFound
	}
	return connectionsapi.MCPSpec{ID: id, Name: "Jira", Version: "1.0.0", Status: "active", EnvSchema: []any{}}, nil
}
func (f fakeMCPServers) CreateSpec(_ context.Context, _ authn.Caller, doc json.RawMessage) (connectionsapi.MCPSpec, error) {
	f.saw("create spec %s", doc)
	return connectionsapi.MCPSpec{ID: "s2", Name: "x", Version: "1.0.0", Status: "draft"}, nil
}
func (f fakeMCPServers) UpdateSpec(_ context.Context, _ authn.Caller, id string, doc json.RawMessage) (connectionsapi.MCPSpec, error) {
	f.saw("update spec %s %s", id, doc)
	if id == "gone" {
		return connectionsapi.MCPSpec{}, connectionsapi.ErrNotFound
	}
	return connectionsapi.MCPSpec{ID: id, Name: "y", Version: "1.0.0", Status: "active"}, nil
}
func (f fakeMCPServers) DeleteSpec(_ context.Context, _ authn.Caller, id string) (bool, error) {
	f.saw("delete spec %s", id)
	return id != "gone", nil
}
func (f fakeMCPServers) ListSpecs(_ context.Context, _ authn.Caller, q connectionsapi.SpecListing) ([]connectionsapi.MCPSpec, int, error) {
	f.saw("list specs %v %v %d %d", q.Tag != nil, q.IsPublic != nil, q.Limit, q.Offset)
	return []connectionsapi.MCPSpec{{ID: "s1", Name: "Jira", Version: "1.0.0", Status: "active"}}, 7, nil
}
func TestMCPServersToolset(t *testing.T) {
	rec := &recorder{}
	ts := toolsetNamed(t, Providers{MCPServers: fakeMCPServers{rec}}, "mcp_servers")
	runToolCases(t, ts, rec, []toolCase{
		{"mcp_servers_create_spec", `{"name":"x","description":"y","tags":["a"],"cmd_json":"[\"run\"]"}`,
			`create spec {"cmd":["run"],"description":"y","docker_image_url":null,"is_public":false,"name":"x","registry_url":null,"remote_url":null,"tags":["a"],"version":"1.0.0"}`,
			`{"description":"","docker_image_url":null,"id":"s2","is_public":false,"name":"x","remote_url":null,"status":"draft","tags":[],"version":"1.0.0"}`, false},
		{"mcp_servers_create_spec", `{"name":"x","description":"y","cmd_json":"[oops"}`, "", "cmd_json is not JSON", true},
		{"mcp_servers_update_spec", `{"spec_id":"s1"}`, "", "no fields to update", true},
		{"mcp_servers_update_spec", `{"spec_id":"s1","name":"y","is_public":true}`, `update spec s1 {"is_public":true,"name":"y"}`, `"name":"y"`, false},
		{"mcp_servers_update_spec", `{"spec_id":"gone","status":"active"}`, "", "MCP server spec not found", true},
		{"mcp_servers_delete_spec", `{"spec_id":"s1"}`, "delete spec s1", `{"deleted":true}`, false},
		{"mcp_servers_delete_spec", `{"spec_id":"gone"}`, "delete spec gone", `{"deleted":false}`, false},
		{"mcp_servers_list_specs", `{"limit":0}`, "", "limit must be between 1 and 100, got 0", true},
		{"mcp_servers_list_specs", `{"offset":-1}`, "", "offset must not be negative, got -1", true},
		{"mcp_servers_list_specs", `{"tag":"x","offset":5}`, "list specs true false 100 5", `"total":7`, false},
		{"mcp_servers_get_spec", `{"spec_id":"s1"}`, "spec s1",
			`{"description":"","docker_image_url":null,"env_schema":[],"id":"s1","is_public":false,"name":"Jira","registry_url":null,"remote_url":null,"status":"active","tags":[],"version":"1.0.0"}`, false},
		{"mcp_servers_get_spec", `{"spec_id":"gone"}`, "", "MCP server spec not found", true},
	})
}
