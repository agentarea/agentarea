package openapispec

import (
	"encoding/json"
	"testing"
)

// The arguments of a call come out of JSON, where every number is a float64.
func TestBuildWritesNumbersAsJSONDoes(t *testing.T) {
	op := Operation{Method: "GET", Path: "/counters/{id}"}
	for _, p := range []Parameter{{Name: "id", In: "path"}, {Name: "limit", In: "query"}, {Name: "share", In: "query"}, {Name: "ids", In: "query"}, {Name: "X-Page", In: "header"}} {
		op.Parameters = append(op.Parameters, p)
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(`{"id":95874413,"limit":100,"share":0.5,"ids":[1,20000000000],"X-Page":3}`), &args); err != nil {
		t.Fatal(err)
	}
	req, _, err := Build(t.Context(), Request{Op: op, BaseTemplate: "https://a.example", BaseURL: "https://a.example", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := req.URL.String(), "https://a.example/counters/95874413?limit=100&share=0.5&ids=1&ids=20000000000"; got != want {
		t.Errorf("url %s, want %s", got, want)
	}
	if got := req.Header.Get("X-Page"); got != "3" {
		t.Errorf("header %s, want 3", got)
	}
}
