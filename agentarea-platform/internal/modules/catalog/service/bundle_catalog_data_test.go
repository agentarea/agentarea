package service

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

// The catalog's bundles (data/catalog/bundles.json, written by
// scripts/registry/build_catalog.py) are what a workspace installs from the
// registry: each parses on this server and analyzes without a blocking issue
// once the workspace's model is picked for setup.model.
func TestEveryCatalogBundleParsesAndAnalyzes(t *testing.T) {
	raw, err := os.ReadFile("../../../../../data/catalog/bundles.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Bundles []json.RawMessage `json:"bundles"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Bundles) == 0 {
		t.Fatal("the catalog lists no bundles")
	}
	f := newDeployFixture(t)
	for _, src := range doc.Bundles {
		b, err := ParseBundle(string(src))
		if err != nil {
			t.Errorf("%s", err)
			continue
		}
		t.Run(b.Name, func(t *testing.T) {
			pickModel := func(a *bundleAnalyzer) { a.supplied = wirejson.Object{{Key: "model", Value: "us-model"}} }
			if blocks := blockMessages(analyzeWith(t, f, string(src), pickModel)); len(blocks) > 0 {
				t.Errorf("blocks: %q", blocks)
			}
		})
	}
}
