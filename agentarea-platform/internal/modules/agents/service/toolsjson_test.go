package service

import (
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

func parse(t *testing.T, raw string) (domain.Tool, []httpx.FieldError) {
	t.Helper()
	v, err := wirejson.Unmarshal([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var errs []httpx.FieldError
	tool, _ := ParseTool(FromWire(v), []any{"body", "tools", 0}, &errs)
	return tool, errs
}

func TestToolRoundTrip(t *testing.T) {
	tool, errs := parse(t, `{"type":"mcp","name":" srv ","settings":{"allowed_tools":["a",{"tool_name":"b","requires_user_confirmation":true}],"junk":1}}`)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	stored, _ := wirejson.Marshal(ToolStored(tool), wirejson.Compact)
	want := `{"name":"srv","type":"connection","settings":{"allowed_tools":[{"tool_name":"a"},{"tool_name":"b","requires_user_confirmation":true}]}}`
	if string(stored) != want {
		t.Errorf("stored %s", stored)
	}
	resp, _ := wirejson.Marshal(ToolWire(tool, map[string]string{"srv": "mcp"}), wirejson.Compact)
	wantResp := `{"name":"srv","type":"mcp","settings":{"requires_user_confirmation":null,"allowed_tools":[{"tool_name":"a","requires_user_confirmation":null},{"tool_name":"b","requires_user_confirmation":true}]}}`
	if string(resp) != wantResp {
		t.Errorf("response %s", resp)
	}
}

// An entry whose connection nothing names a kind for is a connection entry
// marked missing, not an MCP server; sent back as it came, it is stored as it was.
func TestMissingConnectionToolRoundTrip(t *testing.T) {
	tool, errs := parse(t, `{"type":"connection","name":"gone","settings":{"allowed_tools":[{"tool_name":"a"}]}}`)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	resp, _ := wirejson.Marshal(ToolWire(tool, nil), wirejson.Compact)
	want := `{"name":"gone","type":"connection","settings":{"requires_user_confirmation":null,"allowed_tools":[{"tool_name":"a","requires_user_confirmation":null}],"load_mode":null},"missing":true}`
	if string(resp) != want {
		t.Fatalf("response %s", resp)
	}
	again, errs := parse(t, string(resp))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	before, _ := wirejson.Marshal(ToolStored(tool), wirejson.Compact)
	after, _ := wirejson.Marshal(ToolStored(again), wirejson.Compact)
	if string(before) != string(after) {
		t.Errorf("stored %s, then %s", before, after)
	}
	// The kind a request named it by does not change that: a write's answer
	// and a later read render it alike.
	tool.Kind = "openapi"
	if again, _ := wirejson.Marshal(ToolWire(tool, nil), wirejson.Compact); string(again) != string(resp) {
		t.Errorf("named kind %s, read %s", again, resp)
	}
}

// An API connection's entry comes in named by its connection's id, is stored
// as a connection entry, and goes out again as the openapi entry it was
// (ADR-0071 stage 1 keeps the API's two types).
func TestAPIConnectionToolRoundTrip(t *testing.T) {
	id := "6f1c2d3e-0000-4000-8000-000000000001"
	tool, errs := parse(t, `{"type":"openapi","name":"petstore","settings":{"openapi_connection_id":"`+id+`","allowed_tools":["list"],"load_mode":"searchable"}}`)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	stored, _ := wirejson.Marshal(ToolStored(tool), wirejson.Compact)
	if want := `{"name":"` + id + `","type":"connection","settings":{"allowed_tools":[{"tool_name":"list"}],"load_mode":"searchable"}}`; string(stored) != want {
		t.Errorf("stored %s", stored)
	}
	resp, _ := wirejson.Marshal(ToolWire(tool, map[string]string{id: "openapi"}), wirejson.Compact)
	want := `{"name":"` + id + `","type":"openapi","settings":{"requires_user_confirmation":null,"openapi_connection_id":"` + id +
		`","allowed_tools":["list"],"load_mode":"searchable"}}`
	if string(resp) != want {
		t.Errorf("response %s", resp)
	}
}

func TestToolErrors(t *testing.T) {
	for raw, typ := range map[string]string{
		`{"name":"x"}`:                "union_tag_not_found",
		`{"type":"nope","name":"x"}`:  "union_tag_invalid",
		`{"type":"code"}`:             "missing",
		`{"type":"code","name":"  "}`: "value_error",
		`{"type":"openapi","name":"x","settings":{"load_mode":"lazy"}}`:  "literal_error",
		`{"type":"code","name":"x","settings":{"disabled_methods":"a"}}`: "list_type",
		`5`: "model_attributes_type",
	} {
		_, errs := parse(t, raw)
		if len(errs) != 1 || errs[0].Type != typ {
			t.Errorf("%s: %v, want one %s", raw, errs, typ)
		}
	}
}

func TestStoredToolsLegacyShapes(t *testing.T) {
	if tools, isList := ParseStoredTools([]byte(`{"a":1}`)); tools != nil || isList {
		t.Error("a dict is read as no tools")
	}
	tools, isList := ParseStoredTools([]byte(`[{"type":"code","name":"a"},{"type":"zzz"},3]`))
	if !isList || len(tools) != 1 {
		t.Errorf("unparseable entries are skipped: %v", tools)
	}
}
