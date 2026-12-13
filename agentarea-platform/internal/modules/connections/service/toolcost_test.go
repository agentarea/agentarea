package service

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/openapispec"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestToolCostFollowsTheConnectorsPayersAndTheMembersOwnCost(t *testing.T) {
	rate := map[string]any{"source": "rate", "rate": map[string]any{"amount": "0.1", "currency": "USD"}}
	settled := map[string]any{"source": "settled", "settled": map[string]any{"fetch": map[string]any{
		"url": "https://vendor.example/usage", "cost": "$.cost", "currency": "USD"}}}
	refused := func(c *runsapi.ToolCost, err error) string {
		var bad *runsapi.CostDeclarationError
		if !errors.As(err, &bad) {
			t.Fatalf("not refused: %+v %v", c, err)
		}
		return bad.Msg
	}

	c, err := toolCost("acme", false, nil, nil, nil, false)
	if err != nil || c.Payer != "workspace" || c.Declaration["source"] != "unknown" {
		t.Fatalf("no declaration %+v %v", c, err)
	}
	if msg := refused(toolCost("acme", true, nil, rate, nil, true)); msg != "acme does not allow calls paid by the platform" {
		t.Fatal(msg)
	}
	c, err = toolCost("acme", true, []any{"platform"}, rate, nil, true)
	if err != nil || c.Payer != "platform" || c.Connector != "acme" || c.Declaration["source"] != "rate" {
		t.Fatalf("platform %+v %v", c, err)
	}
	if msg := refused(toolCost("connection:x", false, nil, settled, nil, false)); msg != "only a catalog entry may declare a settled cost: its URL receives the connection's credential" {
		t.Fatal(msg)
	}
	own := map[string]any{"source": "free"}
	if c, err = toolCost("acme", false, nil, rate, own, true); err != nil || c.Declaration["source"] != "free" {
		t.Fatalf("own cost %+v %v", c, err)
	}
	if msg := refused(toolCost("acme", true, []any{"platform"}, rate, own, true)); msg != "the cost of a connection the platform pays for is not set on it" {
		t.Fatal(msg)
	}
	if msg := refused(toolCost("acme", false, nil, rate, settled, true)); msg != "a connection's own cost is a rate, a reported field or free, not settled" {
		t.Fatal(msg)
	}
}

// A stored spec comes back as a wirejson.Object, not a map: its payers and its
// operations' costs must still be read, or a platform-managed connection is
// refused on every call.
func TestSpecCostReadsAStoredSpec(t *testing.T) {
	raw := `{"openapi":"3.0.0","x-agentarea-payers":["workspace","platform"],
		"paths":{"/search":{"post":{"operationId":"web_search","x-agentarea-cost":{"source":"free"}}}}}`
	for name, spec := range map[string]any{"stored": mustUnmarshal(t, raw), "catalog": mustDecodeMap(t, raw)} {
		payers, declaration, err := specCost(spec, "web_search", nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if declaration["source"] != "free" {
			t.Fatalf("%s: declaration %+v", name, declaration)
		}
		c, err := toolCost("ru.yandex/search-api/openapi", true, payers, declaration, nil, false)
		if err != nil || c.Payer != "platform" {
			t.Fatalf("%s: %+v %v", name, c, err)
		}
	}
	if payers, declaration, err := specCost(nil, "web_search", nil); payers != nil || declaration != nil || err != nil {
		t.Fatalf("no spec: %v %v %v", payers, declaration, err)
	}
}

func mustUnmarshal(t *testing.T, raw string) any {
	t.Helper()
	v, err := wirejson.Unmarshal([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustDecodeMap(t *testing.T, raw string) any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Every tool of a connector the platform pays for must price itself before it
// runs: the call is held on the workspace's balance, and a hold needs a rate or
// an estimate (ADR-0038). testdata/platform_paid_specs.json is the cost part of
// the catalog specs the RU PlatformConnections run on (agentarea-backoffice
// catalog/openapi/yandex-search-api.json and checko.json); refresh it when a
// platform-paid connector or tool is added there.
func TestEveryPlatformPaidToolDeclaresACostToHold(t *testing.T) {
	raw, err := os.ReadFile("testdata/platform_paid_specs.json")
	if err != nil {
		t.Fatal(err)
	}
	var connectors map[string]json.RawMessage
	if err := json.Unmarshal(raw, &connectors); err != nil {
		t.Fatal(err)
	}
	tools := 0
	for connector, doc := range connectors {
		// As the operator stores it on the platform connection and the store reads it back.
		spec := mustUnmarshal(t, string(doc))
		ops, err := openapispec.ParseOperations(spec, nil)
		if err != nil || len(ops) == 0 {
			t.Fatalf("%s: %d operations, %v", connector, len(ops), err)
		}
		for _, op := range ops {
			payers, declaration, err := specCost(spec, op.Name, nil)
			if err != nil {
				t.Fatalf("%s#%s: %v", connector, op.Name, err)
			}
			c, err := toolCost(connector, true, payers, declaration, nil, true)
			if err != nil {
				t.Fatalf("%s#%s is refused: %v", connector, op.Name, err)
			}
			_, hasEstimate := c.Declaration["estimate"]
			rate, _ := c.Declaration["rate"].(map[string]any)
			if c.Payer != "platform" || (rate["amount"] == nil && !hasEstimate) {
				t.Fatalf("%s#%s declares nothing to hold: %+v", connector, op.Name, c)
			}
			tools++
		}
	}
	if _, ok := connectors["ru.yandex/search-api/openapi"]; !ok || tools < 18 {
		t.Fatalf("the fixture lost platform-paid tools: %d connectors, %d tools", len(connectors), tools)
	}
}
