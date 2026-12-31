package handlers

import (
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

func TestAnAppReadsTheWorkspaceWithoutAConnection(t *testing.T) {
	apps := AppsToolset{WorkspaceTools: func() map[string]bool {
		return map[string]bool{"runs_list": true, "runs_start": false}
	}}
	for tool, refusal := range map[string]string{
		"runs_list":    "",
		"runs_start":   "not marked read-only",
		"secrets_list": "cannot read the workspace with secrets_list",
	} {
		m := service.AppManifest{Uses: map[string]service.AppUse{"agentarea": {Read: []string{tool}}}}
		err := apps.checkUses(t.Context(), authn.Caller{}, m)
		if refusal == "" {
			if err != nil {
				t.Errorf("%s: %v", tool, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), refusal) {
			t.Errorf("%s: got %v, want %q", tool, err, refusal)
		}
	}
}

func TestADeployedAppLeavesItsConnectionsToTheDeploy(t *testing.T) {
	apps := BundleApps{T: func() AppsToolset {
		return AppsToolset{WorkspaceTools: func() map[string]bool { return map[string]bool{"runs_list": true, "runs_start": false} }}
	}}
	for name, c := range map[string]struct{ uses, want string }{
		"not created yet":     {"crm: {why: w, read: [a]}", ""},
		"the workspace":       {"agentarea: {why: w, read: [runs_list]}", ""},
		"a tool that changes": {"agentarea: {why: w, read: [runs_start]}", "not marked read-only"},
		"its own connection":  {"crm: {why: w, read: [a], connection: x}", "the deploy sets it"},
		"refused files":       {"crm: {read: [a]}", "uses.crm.why is missing"},
	} {
		spec := catalogapi.BundleAppSpec{Files: map[string]string{
			service.AppManifestFile: "name: A\nabout: b\nuses:\n  " + c.uses + "\n", service.AppIndexFile: "<p></p>",
		}, Connections: map[string]string{"crm": ""}}
		problem, notReady, err := apps.AppProblem(t.Context(), authn.Caller{}, spec)
		if err != nil || len(notReady) != 0 || (c.want == "") != (problem == "") || !strings.Contains(problem, c.want) {
			t.Errorf("%s: %q, not ready %v, %v; want %q", name, problem, notReady, err, c.want)
		}
	}
}
