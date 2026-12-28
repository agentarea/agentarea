package handlers

import (
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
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
