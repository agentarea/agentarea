package handlers

import (
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

func envSchemaOf(t *testing.T, body string) ([]httpx.FieldError, bool) {
	t.Helper()
	v, err := wirejson.Unmarshal([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var errs []httpx.FieldError
	_, good := fields{o: v.(wirejson.Object), base: []any{"body"}, errs: &errs}.envSchema("env_schema")
	return errs, good
}

func TestASecretEnvEntryMayNotCarryADefault(t *testing.T) {
	errs, good := envSchemaOf(t, `{"env_schema":[{"name":"REGION","default":"eu"},{"name":"API_KEY","isSecret":true,"default":"hunter2"}]}`)
	if good || len(errs) != 1 {
		t.Fatalf("good=%v errs=%+v", good, errs)
	}
	if loc := errs[0].Loc; len(loc) != 4 || loc[1] != "env_schema" || loc[2] != 1 || loc[3] != "default" {
		t.Fatalf("loc = %v", loc)
	}
	for _, body := range []string{
		`{"env_schema":[{"name":"API_KEY","isSecret":true}]}`,
		`{"env_schema":[{"name":"API_KEY","isSecret":true,"default":null}]}`,
		`{"env_schema":[{"name":"REGION","isSecret":false,"default":"eu"}]}`,
	} {
		if errs, good := envSchemaOf(t, body); !good || len(errs) != 0 {
			t.Errorf("%s refused: %+v", body, errs)
		}
	}
}
