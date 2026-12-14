package service

import (
	"strings"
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
	tool, _ := ParseTool(v, []any{"body", "tools", 0}, &errs)
	return tool, errs
}

func TestToolRoundTrip(t *testing.T) {
	tool, errs := parse(t, `{"type":"connection","name":" srv ","settings":{"allowed_tools":[{"tool_name":"a"},{"tool_name":"b","requires_user_confirmation":true}],"load_mode":"searchable","junk":1}}`)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	stored, _ := wirejson.Marshal(ToolStored(tool), wirejson.Compact)
	want := `{"name":"srv","type":"connection","settings":{"allowed_tools":[{"tool_name":"a"},{"tool_name":"b","requires_user_confirmation":true}],"load_mode":"searchable"}}`
	if string(stored) != want {
		t.Errorf("stored %s", stored)
	}
	resp, _ := wirejson.Marshal(ToolView(tool, map[string]string{"srv": "openapi"}), wirejson.Compact)
	wantResp := `{"name":"srv","type":"connection","settings":{"requires_user_confirmation":null,"allowed_tools":[{"tool_name":"a","requires_user_confirmation":null},` +
		`{"tool_name":"b","requires_user_confirmation":true}],"load_mode":"searchable"},"kind":"openapi"}`
	if string(resp) != wantResp {
		t.Errorf("response %s", resp)
	}
}

// An entry whose connection the workspace does not see is marked missing;
// sent back as it came, it is stored as it was.
func TestMissingConnectionToolRoundTrip(t *testing.T) {
	tool, errs := parse(t, `{"type":"connection","name":"gone","settings":{"allowed_tools":[{"tool_name":"a"}]}}`)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	resp, _ := wirejson.Marshal(ToolView(tool, nil), wirejson.Compact)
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
}

// The per-kind types a connection had before it was one entity are refused,
// with the entry to send instead (ADR-0071).
func TestPerKindToolTypesRefused(t *testing.T) {
	for _, raw := range []string{`{"type":"mcp","name":"srv"}`, `{"type":"openapi","name":"petstore","settings":{"openapi_connection_id":"x"}}`} {
		_, errs := parse(t, raw)
		if len(errs) != 1 || errs[0].Type != "union_tag_invalid" || !strings.Contains(errs[0].Msg, `{"type": "connection", "name": "<connection id>"}`) {
			t.Errorf("%s: %v", raw, errs)
		}
	}
}

func TestToolErrors(t *testing.T) {
	for raw, typ := range map[string]string{
		`{"name":"x"}`:                "union_tag_not_found",
		`{"type":"nope","name":"x"}`:  "union_tag_invalid",
		`{"type":"code"}`:             "missing",
		`{"type":"code","name":"  "}`: "value_error",
		`{"type":"connection","name":"x","settings":{"load_mode":"lazy"}}`:    "literal_error",
		`{"type":"connection","name":"x","settings":{"allowed_tools":["a"]}}`: "model_attributes_type",
		`{"type":"code","name":"x","settings":{"disabled_methods":"a"}}`:      "list_type",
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
