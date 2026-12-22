package handlers

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/store"
)

func TestTaskDefStepsBody(t *testing.T) {
	def := uuid.NewString()
	create := func(steps string) string {
		return `{"name":"n","description":"d","agent_id":"` + uuid.NewString() + `","steps":` + steps + `}`
	}
	ti, err := parseTaskDef(t, true, create(`[{"key":"a","task_definition_id":"`+def+`"},{"key":"b","task_definition_id":"`+def+`","after":["a"]}]`))
	if err != nil || len(ti.create.Steps) != 2 || ti.create.Steps[0].TaskDefinitionID != def || !slices.Equal(ti.create.Steps[1].After, []string{"a"}) {
		t.Fatalf("steps = %+v, %v", ti.create.Steps, err)
	}
	for _, c := range []struct{ steps, want string }{
		{`"a"`, "list"},
		{`["a"]`, "Input should be"},
		{`[{"task_definition_id":"` + def + `"}]`, "Field required"},
		{`[{"key":"a","task_definition_id":"x"}]`, "UUID"},
		{`[{"key":1,"task_definition_id":"` + def + `"}]`, "string"},
		{`[{"key":"a","task_definition_id":"` + def + `","after":"b"}]`, "list"},
		{`[{"key":"a","task_definition_id":"` + def + `","after":[1]}]`, "string"},
		{`[{"key":"a","task_definition_id":"` + def + `","when":"b"}]`, "Extra inputs are not permitted"},
	} {
		if _, err := parseTaskDef(t, true, create(c.steps)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v", c.steps, err)
		}
	}
	agent := uuid.NewString()
	ti, err = parseTaskDef(t, true, create(`[{"key":"a","agent_id":"`+agent+`","description":" Find ","parameters":{"n":1},"acceptance":{"agent_id":"`+def+`"}}]`))
	if err != nil || len(ti.create.Steps) != 1 {
		t.Fatalf("a step of its own = %+v, %v", ti.create.Steps, err)
	}
	if s := ti.create.Steps[0]; s.AgentID != agent || s.Description != "Find" || string(s.Parameters) != `{"n": 1}` || s.Acceptance == nil || s.Acceptance.Repairs != 2 {
		t.Fatalf("a step of its own = %+v", s)
	}
	for extra, want := range map[string]string{
		`"parameters":{"session":{}}`:                        "parameters",
		`"parameters":[]`:                                    "parameters",
		`"acceptance":{"agent_id":"` + def + `","x":1}`:      "acceptance x",
		`"description":"` + strings.Repeat("a", 20001) + `"`: "description",
		`"agent_id":"x"`:                                     "agent_id",
	} {
		_, err := parseTaskDef(t, true, create(`[{"key":"a",`+extra+`}]`))
		if err == nil || !strings.Contains(err.Error(), "[body steps 0 "+want+"]") {
			t.Errorf("%.60s: err = %v", extra, err)
		}
	}
	for body, want := range map[string]bool{`{"steps":null}`: true, `{"steps":[]}`: true, `{"name":"x"}`: false} {
		if ti, err := parseTaskDef(t, false, body); err != nil || ti.patch.SetSteps != want || len(ti.patch.Steps) != 0 {
			t.Errorf("%s: %+v %v", body, ti.patch, err)
		}
	}
}

func TestTaskDefResponseShowsItsSteps(t *testing.T) {
	row := store.TaskDefRow{ID: uuid.New(), AgentID: uuid.New(), Steps: []byte(`[{"key":"a","task_definition_id":"d1"},{"key":"b","task_definition_id":"d2","after":["a"]},
		{"key":"c","agent_id":"a1","description":"Do","parameters":{"n":1},"acceptance":{"agent_id":"a2","repairs":0}}]`)}
	body, err := taskDefJSON(row)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := body.Get("steps")
	raw, err := wirejson.Marshal(got, wirejson.Dumps)
	want := `[{"key": "a", "task_definition_id": "d1", "after": []}, {"key": "b", "task_definition_id": "d2", "after": ["a"]}, ` +
		`{"key": "c", "agent_id": "a1", "description": "Do", "parameters": {"n": 1}, "acceptance": {"agent_id": "a2", "repairs": 0}, "after": []}]`
	if err != nil || string(raw) != want {
		t.Fatalf("steps = %s, %v", raw, err)
	}
}
