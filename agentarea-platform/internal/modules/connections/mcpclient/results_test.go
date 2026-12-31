package mcpclient

import (
	"reflect"
	"testing"
)

func TestSerializeToolKeepsTheStandaloneMark(t *testing.T) {
	got := SerializeTool(map[string]any{
		"name":        "show_pipeline",
		"inputSchema": map[string]any{"type": "object"},
		"_meta": map[string]any{
			"ui":                      map[string]any{"resourceUri": "ui://crm/pipeline.html"},
			StandaloneMetaKey:         true,
			BuiltFromFilesMetaKey:     true,
			"com.example/unrelated":   "dropped",
			"io.modelcontextprotocol": "dropped",
		},
	})
	want := map[string]any{
		"ui":                  map[string]any{"resourceUri": "ui://crm/pipeline.html"},
		StandaloneMetaKey:     true,
		BuiltFromFilesMetaKey: true,
	}
	if !reflect.DeepEqual(got["_meta"], want) {
		t.Fatalf("_meta = %#v, want %#v", got["_meta"], want)
	}
}

func TestSerializeToolDropsAStandaloneMarkThatIsNotTrue(t *testing.T) {
	got := SerializeTool(map[string]any{
		"name":  "show_pipeline",
		"_meta": map[string]any{StandaloneMetaKey: "yes", BuiltFromFilesMetaKey: "yes"},
	})
	if _, has := got["_meta"]; has {
		t.Fatalf("_meta = %#v, want none", got["_meta"])
	}
}
