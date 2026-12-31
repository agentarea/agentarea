package mcpserver

import (
	"strings"
	"testing"
)

func TestAppReadsAreTheWorkspacesWorkOnly(t *testing.T) {
	got := everyProvider().AppReads()
	for tool, readOnly := range map[string]bool{
		"runs_list": true, "inbox_list": true, "stream_events_read_stream": true, "triggers_list": true,
		"runs_start": false, "triggers_disable": false,
	} {
		if v, ok := got[tool]; !ok || v != readOnly {
			t.Errorf("%s: offered %v, only reads %v, want %v", tool, ok, v, readOnly)
		}
	}
	served := registryTools(t, false)
	for tool := range got {
		if _, ok := served[tool]; !ok {
			t.Errorf("%s is no tool the platform serves", tool)
		}
		for _, kept := range []string{"secrets_", "members_", "policies_", "workspace_files_", "audit_"} {
			if strings.HasPrefix(tool, kept) {
				t.Errorf("an app may not reach %s", tool)
			}
		}
	}
}
