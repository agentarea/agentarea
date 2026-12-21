package service

import (
	"context"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

const machineBundle = `
name: browserb
connections:
  - kind: mcp
    key: browser
    name: Browser
    json_spec: {type: docker, image: "ghcr.io/acme/browser:1"}
    machine: contabo-vps
agents:
  - {key: a, name: A, model: us-model, connections: [browser]}
`

func machineFixture(t *testing.T) (*deployFixture, *recordingMCPs) {
	t.Helper()
	f := newDeployFixture(t)
	mcps := &recordingMCPs{log: f.log, names: map[string]string{}, updates: map[string]catalogapi.BundleMCPUpdate{},
		stored: map[string]map[string]string{}, machines: map[string][]string{"contabo-vps": {"dp-1"}, "spare": {"dp-2"}},
		usable: map[string]bool{"dp-1": true, "dp-2": true}}
	f.w.b.d.MCPs = mcps
	return f, mcps
}

func analyzeMachine(t *testing.T, f *deployFixture, src string, prior *priorInstall) ImportPreview {
	t.Helper()
	b := mustParse(t, src)
	p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, prior: prior, shapes: fakeShapes{}, supplied: wirejson.Object{}}).analyze(context.Background(), &b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAnMCPOnANamedMachineIsInstalledThere(t *testing.T) {
	f, mcps := machineFixture(t)
	if p := analyzeMachine(t, f, machineBundle, nil); len(blocks(p.Issues)) != 0 {
		t.Fatalf("issues %+v", p.Issues)
	}
	b := mustParse(t, machineBundle)
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	if _, err := in.install(context.Background(), &b, wirejson.Object{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(mcps.created) != 1 || mcps.created[0].DataplaneID == nil || *mcps.created[0].DataplaneID != "dp-1" {
		t.Fatalf("created %+v", mcps.created)
	}
}

func TestAnMCPWithoutAMachineIsInstalledOnThePlatform(t *testing.T) {
	f, mcps := machineFixture(t)
	src := strings.Replace(machineBundle, "    machine: contabo-vps\n", "", 1)
	b := mustParse(t, src)
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	if _, err := in.install(context.Background(), &b, wirejson.Object{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(mcps.created) != 1 || mcps.created[0].DataplaneID != nil {
		t.Fatalf("created %+v", mcps.created)
	}
}

func TestAMachineTheWorkspaceHasNotExactlyOneOfOrTheCallerMayNotUseBlocks(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(*recordingMCPs)
		want  string
	}{
		{"none", func(r *recordingMCPs) { delete(r.machines, "contabo-vps") },
			"mcp 'browser' names no machine of this workspace called 'contabo-vps'"},
		{"several", func(r *recordingMCPs) { r.machines["contabo-vps"] = []string{"dp-1", "dp-3"} },
			"mcp 'browser' names 2 machines called 'contabo-vps'"},
		{"not allowed", func(r *recordingMCPs) { r.usable["dp-1"] = false },
			"mcp 'browser' names machine 'contabo-vps', which you may not run MCP servers on"},
	} {
		f, mcps := machineFixture(t)
		c.setup(mcps)
		p := analyzeMachine(t, f, machineBundle, nil)
		found := false
		for _, i := range blocks(p.Issues) {
			found = found || i.Message == c.want
		}
		if !found || p.Installable {
			t.Fatalf("%s: issues %+v", c.name, p.Issues)
		}
		b := mustParse(t, machineBundle)
		in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
		if _, err := in.install(context.Background(), &b, wirejson.Object{}, nil, nil); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: install %v", c.name, err)
		}
		if len(mcps.created) != 0 {
			t.Fatalf("%s: created %+v", c.name, mcps.created)
		}
	}
}

func TestAMachineOnAServerWithoutAWorkloadBlocks(t *testing.T) {
	f, _ := machineFixture(t)
	src := strings.Replace(machineBundle, `{type: docker, image: "ghcr.io/acme/browser:1"}`, `{type: url, url: "https://search.example/mcp"}`, 1)
	p := analyzeMachine(t, f, src, nil)
	found := false
	for _, i := range blocks(p.Issues) {
		found = found || i.Message == "mcp 'browser' machine applies to docker and command MCPs only"
	}
	if !found {
		t.Fatalf("issues %+v", p.Issues)
	}
}

func TestARedeployMovesAnMCPToAnotherMachineOrThePlatform(t *testing.T) {
	f, mcps := machineFixture(t)
	first := mustParse(t, machineBundle)
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	res, err := in.install(context.Background(), &first, wirejson.Object{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	prior := &priorInstall{bundle: first, result: res}
	if p := analyzeMachine(t, f, machineBundle, prior); p.Entities[0].Status != StatusUnchanged {
		t.Fatalf("the same machine: %+v", p.Entities)
	}
	for _, c := range []struct {
		src  string
		want *string
	}{
		{strings.Replace(machineBundle, "machine: contabo-vps", "machine: spare", 1), strp("dp-2")},
		{strings.Replace(machineBundle, "    machine: contabo-vps\n", "", 1), nil},
	} {
		p, _, err := redeployMCP(t, f, c.src, wirejson.Object{}, prior)
		if err != nil {
			t.Fatal(err)
		}
		if p.Entities[0].Status != StatusWillUpdate {
			t.Fatalf("plan %+v", p.Entities)
		}
		got := mcps.updates["mcp-1"].Instance.DataplaneID
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Fatalf("machine %v, want %v", got, c.want)
		}
	}
}

func TestAnExistingMCPTakesNoMachine(t *testing.T) {
	_, err := ParseBundle(`
name: x
connections:
  - {kind: mcp, key: gh, name: GitHub, existing: true, machine: contabo-vps}
`)
	if err == nil || !strings.Contains(err.Error(), "context_secret or machine") {
		t.Fatalf("err %v", err)
	}
}

func TestAMachineSurvivesTheDumpAndOnlyWhenSet(t *testing.T) {
	b := mustParse(t, machineBundle)
	if v, ok := b.MCPs[0].dump().Get("machine"); !ok || v != "contabo-vps" {
		t.Fatalf("dump %v", b.MCPs[0].dump())
	}
	plain := mustParse(t, strings.Replace(machineBundle, "    machine: contabo-vps\n", "", 1))
	if _, ok := plain.MCPs[0].dump().Get("machine"); ok {
		t.Fatalf("dump %v", plain.MCPs[0].dump())
	}
}
