package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A PUT body the route cannot take is the caller's mistake: a 4xx naming it, never a 500 (#1063).
func TestUpdateRefusesBodiesItCannotStore(t *testing.T) {
	g := newRig(t)
	id := decode(t, g.do(http.MethodPost, "/", cronBody(g.agent)))["id"].(string)
	for _, c := range []struct {
		name, body string
		status     int
		want       string
	}{
		{"max_events past int64", `{"batch":{"max_events":7432386788217132083663871888233262155,"window":"653s"}}`,
			http.StatusUnprocessableEntity, `"loc":["body","batch","max_events"]`},
		{"number for name", `{"name":5}`, http.StatusUnprocessableEntity, `"loc":["body","name"]`},
		{"fraction for threshold", `{"failure_threshold":1.5}`, http.StatusUnprocessableEntity, `"int_from_float"`},
		{"agent_id not a uuid", `{"agent_id":"not-a-uuid"}`, http.StatusUnprocessableEntity, `"loc":["body"]`},
		{"truncated", `{"name":`, http.StatusUnprocessableEntity, `"json_invalid"`},
		{"empty", ``, http.StatusUnprocessableEntity, `"missing"`},
		{"NUL in name", `{"name":"a\u0000b"}`, http.StatusUnprocessableEntity, `NUL`},
		{"name past 255", `{"name":"` + strings.Repeat("x", 256) + `"}`, http.StatusBadRequest, "at most 255 characters"},
	} {
		req := httptest.NewRequest(http.MethodPut, "/v1/workspaces/"+g.ws+"/triggers/"+id, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		g.h.ServeHTTP(rec, req)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body.String())
		}
	}
}
