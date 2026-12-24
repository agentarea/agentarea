package service

import (
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

func TestASavedTasksConnectionsNameTheToolsTheyAllow(t *testing.T) {
	for raw, want := range map[string]string{
		`{"connections": ["a", {"id": "b", "allowed_tools": ["x"]}]}`: "",
		`{"connections": [{"id": "b", "allowed_tools": []}]}`:         "allowed_tools of b",
		`{"mcps": [{"id": "b", "allowed_tools": "x"}]}`:               "allowed_tools of b",
		`{"session": {}}`: "cannot be supplied",
	} {
		v, err := wirejson.Unmarshal([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if msg := TaskParametersProblem(v.(wirejson.Object)); (msg == "") != (want == "") || !strings.Contains(msg, want) {
			t.Errorf("%s: %q", raw, msg)
		}
	}
}
