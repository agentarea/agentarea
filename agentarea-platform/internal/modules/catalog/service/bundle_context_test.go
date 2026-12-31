package service

import (
	"reflect"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

const filesBundle = `
name: estimator
agents:
  - key: estimator
    name: Estimator
    model: us-model
    toolsets:
      - agentarea/web
      - name: agentarea/context
        files:
          - context/product.md
          - {path: prices/, access: write}
          - {path: context/tone.md, access: read}
`

func TestBundleContextToolsetListsFiles(t *testing.T) {
	want := []BundleToolset{{Name: "agentarea/web"}, {Name: "agentarea/context", Files: []catalogapi.BundleToolFile{
		{Path: "context/product.md", Access: "read"}, {Path: "prices/", Access: "write"}, {Path: "context/tone.md", Access: "read"}}}}
	b := mustParse(t, filesBundle)
	if got := b.Agents[0].Toolsets; !reflect.DeepEqual(got, want) {
		t.Fatalf("toolsets = %+v", got)
	}
	dumped, _ := b.Agents[0].dump().Get("toolsets")
	wantDump := []any{"agentarea/web", wirejson.Object{{Key: "name", Value: "agentarea/context"}, {Key: "files", Value: []any{"context/product.md",
		wirejson.Object{{Key: "path", Value: "prices/"}, {Key: "access", Value: "write"}}, "context/tone.md"}}}}
	if !reflect.DeepEqual(dumped, wantDump) {
		t.Fatalf("dump = %#v", dumped)
	}
	var c checker
	again, ok := bundleAgentFrom(&c, b.Agents[0].dump(), nil)
	if !ok || !reflect.DeepEqual(again.Toolsets, want) {
		t.Fatalf("reparsed = %+v, %v", again.Toolsets, c.errs)
	}
}

func TestBundleContextToolsetFileErrors(t *testing.T) {
	for name, files := range map[string]any{
		"not a list": "context/", "a number": []any{5}, "an empty path": []any{""}, "no path": []any{wirejson.Object{{Key: "access", Value: "read"}}},
		"unknown access": []any{wirejson.Object{{Key: "path", Value: "a"}, {Key: "access", Value: "manage"}}},
		"unknown key":    []any{wirejson.Object{{Key: "path", Value: "a"}, {Key: "mode", Value: "read"}}},
	} {
		var c checker
		toolset := wirejson.Object{{Key: "name", Value: "agentarea/context"}, {Key: "files", Value: files}}
		if _, ok := bundleToolsetFrom(&c, toolset, nil); ok || c.count() == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}
