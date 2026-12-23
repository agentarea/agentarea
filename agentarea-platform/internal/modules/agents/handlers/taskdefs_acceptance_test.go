package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/store"
)

func parseTaskDef(t *testing.T, create bool, body string) (taskDefInput, error) {
	t.Helper()
	parse := taskDefUpdateBody
	if create {
		parse = taskDefCreateBody
	}
	in, err := toolsetDocument(json.RawMessage(body), parse)
	ti, _ := in.area.(taskDefInput)
	return ti, err
}

func TestTaskDefAcceptanceBody(t *testing.T) {
	agent, checker := uuid.NewString(), uuid.NewString()
	create := func(acceptance string) string {
		return `{"name":"n","description":"d","agent_id":"` + agent + `"` + acceptance + `}`
	}
	ti, err := parseTaskDef(t, true, create(""))
	if err != nil || ti.create.Acceptance != nil {
		t.Fatalf("no acceptance = %+v, %v", ti.create.Acceptance, err)
	}
	ti, err = parseTaskDef(t, true, create(`,"acceptance":{"agent_id":"`+checker+`"}`))
	if err != nil || ti.create.Acceptance == nil || *ti.create.Acceptance != (api.TaskAcceptance{AgentID: checker, Repairs: 2}) {
		t.Fatalf("repairs default = %+v, %v", ti.create.Acceptance, err)
	}
	ti, err = parseTaskDef(t, true, create(`,"acceptance":{"agent_id":"`+checker+`","repairs":0}`))
	if err != nil || ti.create.Acceptance == nil || ti.create.Acceptance.Repairs != 0 {
		t.Fatalf("repairs 0 = %+v, %v", ti.create.Acceptance, err)
	}
	for _, c := range []struct{ name, acceptance, want string }{
		{"no agent", `{"repairs":1}`, "Field required"},
		{"agent not a uuid", `{"agent_id":"x"}`, "UUID"},
		{"agent not a string", `{"agent_id":4}`, "UUID input should be a string"},
		{"repairs too many", `{"agent_id":"` + checker + `","repairs":6}`, "less than or equal to 5"},
		{"repairs negative", `{"agent_id":"` + checker + `","repairs":-1}`, "greater than or equal to 0"},
		{"repairs fractional", `{"agent_id":"` + checker + `","repairs":1.5}`, "integer"},
		{"repairs text", `{"agent_id":"` + checker + `","repairs":"1"}`, "integer"},
		{"extra key", `{"agent_id":"` + checker + `","note":1}`, "Extra inputs are not permitted"},
		{"not an object", `"checker"`, ""},
	} {
		if _, err := parseTaskDef(t, true, create(`,"acceptance":`+c.acceptance)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}

func TestTaskDefUpdateAcceptanceNullClears(t *testing.T) {
	checker := uuid.NewString()
	ti, err := parseTaskDef(t, false, `{"acceptance":null}`)
	if err != nil || ti.patch.Acceptance != nil || !ti.patch.ClearAcceptance {
		t.Fatalf("null = %+v, %v", ti.patch, err)
	}
	ti, err = parseTaskDef(t, false, `{"acceptance":{"agent_id":"`+checker+`","repairs":4}}`)
	if err != nil || ti.patch.Acceptance == nil || ti.patch.Acceptance.Repairs != 4 || ti.patch.ClearAcceptance {
		t.Fatalf("set = %+v, %v", ti.patch, err)
	}
	ti, err = parseTaskDef(t, false, `{"name":"x"}`)
	if err != nil || ti.patch.Acceptance != nil || ti.patch.ClearAcceptance {
		t.Fatalf("left out = %+v, %v", ti.patch, err)
	}
}

func TestTaskDefResponseShowsAcceptanceOnlyWhenSet(t *testing.T) {
	row := store.TaskDefRow{ID: uuid.New(), AgentID: uuid.New()}
	body, err := taskDefJSON(row)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := body.Get("acceptance"); ok {
		t.Fatal("a task without a check reports one")
	}
	checker := uuid.NewString()
	row.Acceptance = []byte(`{"agent_id":"` + checker + `","repairs":3}`)
	if body, err = taskDefJSON(row); err != nil {
		t.Fatal(err)
	}
	got, _ := body.Get("acceptance")
	raw, err := wirejson.Marshal(got, wirejson.Dumps)
	if err != nil || string(raw) != `{"agent_id": "`+checker+`", "repairs": 3}` {
		t.Fatalf("acceptance = %s, %v", raw, err)
	}
}
