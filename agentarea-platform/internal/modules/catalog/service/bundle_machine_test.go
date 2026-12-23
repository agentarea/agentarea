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

// A redeploy moves an MCP to the machine or the run_on it names; one that
// names neither leaves it where it runs. Each is a planned update.
func TestARedeployMovesAnMCPOnlyWhereItSays(t *testing.T) {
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
		src            string
		machine, runOn *string
	}{
		{strings.Replace(machineBundle, "machine: contabo-vps", "machine: spare", 1), strp("dp-2"), nil},
		{strings.Replace(machineBundle, "    machine: contabo-vps\n", "", 1), nil, nil},
		{strings.Replace(machineBundle, "machine: contabo-vps", "run_on: platform", 1), nil, strp("platform")},
		{strings.Replace(machineBundle, "machine: contabo-vps", "run_on: machines", 1), nil, strp("machines")},
	} {
		p, _, err := redeployMCP(t, f, c.src, wirejson.Object{}, prior)
		if err != nil {
			t.Fatal(err)
		}
		if p.Entities[0].Status != StatusWillUpdate {
			t.Fatalf("plan %+v", p.Entities)
		}
		got := mcps.updates["mcp-1"].Instance
		for _, f := range []struct{ got, want *string }{{got.DataplaneID, c.machine}, {got.RunOn, c.runOn}} {
			if (f.got == nil) != (f.want == nil) || (f.got != nil && *f.got != *f.want) {
				t.Fatalf("%s: update %+v", c.src, got)
			}
		}
	}
}

func TestAnExistingMCPTakesNoMachine(t *testing.T) {
	_, err := ParseBundle(`
name: x
connections:
  - {kind: mcp, key: gh, name: GitHub, existing: true, machine: contabo-vps}
`)
	if err == nil || !strings.Contains(err.Error(), "context_secret, machine or run_on") {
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

const anyMachineBundle = `
name: pool
connections:
  - kind: mcp
    key: browser
    name: Browser
    json_spec: {type: docker, image: "ghcr.io/acme/browser:1"}
    run_on: machines
agents:
  - {key: a, name: A, model: us-model, connections: [browser]}
`

func TestAnMCPOnAnyMachineIsInstalledSo(t *testing.T) {
	f, mcps := machineFixture(t)
	if p := analyzeMachine(t, f, anyMachineBundle, nil); len(blocks(p.Issues)) != 0 {
		t.Fatalf("issues %+v", p.Issues)
	}
	b := mustParse(t, anyMachineBundle)
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	if _, err := in.install(context.Background(), &b, wirejson.Object{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(mcps.created) != 1 || mcps.created[0].RunOn == nil || *mcps.created[0].RunOn != "machines" || mcps.created[0].DataplaneID != nil {
		t.Fatalf("created %+v", mcps.created)
	}
	if v, ok := b.MCPs[0].dump().Get("run_on"); !ok || v != "machines" {
		t.Fatalf("dump %v", b.MCPs[0].dump())
	}
}

func TestAnMCPOnAnyMachineBlocksWhenTheCallerMayNotOrItIsNoWorkload(t *testing.T) {
	f, mcps := machineFixture(t)
	mcps.anyProblem = "runs on any of the workspace's machines, which you may not manage"
	p := analyzeMachine(t, f, anyMachineBundle, nil)
	if !hasBlock(p, "mcp 'browser' runs on any of the workspace's machines, which you may not manage") || p.Installable {
		t.Fatalf("issues %+v", p.Issues)
	}
	b := mustParse(t, anyMachineBundle)
	in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{}}
	if _, err := in.install(context.Background(), &b, wirejson.Object{}, nil, nil); err == nil || len(mcps.created) != 0 {
		t.Fatalf("installed: %v %+v", err, mcps.created)
	}
	f, _ = machineFixture(t)
	src := strings.Replace(anyMachineBundle, `{type: docker, image: "ghcr.io/acme/browser:1"}`, `{type: url, url: "https://search.example/mcp"}`, 1)
	if p := analyzeMachine(t, f, src, nil); !hasBlock(p, "mcp 'browser' run_on applies to docker and command MCPs only") {
		t.Fatalf("issues %+v", p.Issues)
	}
}

func TestRunOnParses(t *testing.T) {
	for _, c := range []struct{ line, err string }{
		{"run_on: machines\n    machine: contabo-vps", "takes run_on machines or a machine, not both"},
		{"run_on: platform\n    machine: contabo-vps", "takes run_on platform or a machine, not both"},
		{"run_on: machine", "run_on machine names its machine: machine: <name>"},
		{"run_on: cloud", "run_on is platform, machine or machines"},
	} {
		src := strings.Replace(anyMachineBundle, "run_on: machines", c.line, 1)
		if _, err := ParseBundle(src); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%q: err %v, want %q", c.line, err, c.err)
		}
	}
	for line, want := range map[string]string{"run_on: platform": "platform", "run_on: machine\n    machine: contabo-vps": ""} {
		b, err := ParseBundle(strings.Replace(anyMachineBundle, "run_on: machines", line, 1))
		if err != nil {
			t.Errorf("%q: %v", line, err)
			continue
		}
		if got := b.MCPs[0].RunOn; (got == nil) != (want == "") || (got != nil && *got != want) {
			t.Errorf("%q: run_on %v", line, got)
		}
		if v, ok := b.MCPs[0].dump().Get("run_on"); (want == "") == ok || (ok && v != want) {
			t.Errorf("%q: dump %v", line, b.MCPs[0].dump())
		}
	}
	if _, err := ParseBundle(`
name: x
connections:
  - {kind: mcp, key: gh, name: GitHub, existing: true, run_on: machines}
`); err == nil || !strings.Contains(err.Error(), "machine or run_on") {
		t.Fatalf("existing: %v", err)
	}
}

func hasBlock(p ImportPreview, msg string) bool {
	for _, i := range blocks(p.Issues) {
		if i.Message == msg {
			return true
		}
	}
	return false
}
