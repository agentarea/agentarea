package handlers

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVersionRoutes(t *testing.T) {
	h, skills := skillServer(t)
	agents := strings.TrimSuffix(skills, "/skills") + "/agents"
	do := func(method, path, body string, want int) map[string]any {
		t.Helper()
		ct := ""
		if body != "" {
			ct = "application/json"
		}
		rec := skillDo(h, method, path, ct, []byte(body))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		raw := rec.Body.Bytes()
		if strings.HasPrefix(rec.Body.String(), "[") {
			raw = []byte(`{"items":` + rec.Body.String() + `}`)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s %s: %v in %s", method, path, err, raw)
		}
		return out
	}
	skill := do("POST", skills, `{"content":"# PDF","name":"PDF"}`, 200)["id"].(string)
	slug := do("POST", agents+"/", `{"name":"Helper","instruction":"one","skill_ids":["`+skill+`"],"tools":[]}`, 200)["slug"].(string)
	do("PATCH", agents+"/"+slug, `{"instruction":"two"}`, 200)
	versions := agents + "/" + slug + "/versions"

	items := do("GET", versions, "", 200)["items"].([]any)
	newest := items[0].(map[string]any)
	if len(items) != 2 || newest["number"] != 2.0 || newest["current"] != true || newest["created_by"] != "u" ||
		newest["origin"] != "edit" || newest["changes"].([]any)[0] != "instruction" {
		t.Fatalf("versions %v", items)
	}
	first := do("GET", versions+"/1", "", 200)
	if first["instruction"] != "one" || first["current"] != false || first["agent_type"] != "stateless" || len(first["missing"].([]any)) != 0 ||
		first["skills"].([]any)[0].(map[string]any)["name"] != "PDF" {
		t.Fatalf("version 1: %v", first)
	}
	do("GET", versions+"/9", "", 404)
	do("GET", versions+"/0", "", 422)
	do("GET", versions+"/x", "", 422)

	do("DELETE", skills+"/"+skill, "", 200)
	refused := do("POST", versions+"/1/restore", "", 409)
	if refused["code"] != "version_incomplete" || refused["missing"].([]any)[0].(map[string]any)["kind"] != "skill" {
		t.Fatalf("refusal %v", refused)
	}
	if back := do("POST", versions+"/1/restore?skip_missing=true", "", 200); back["instruction"] != "one" {
		t.Fatalf("restored %v", back)
	}
	if last := do("GET", versions, "", 200)["items"].([]any)[0].(map[string]any); last["origin"] != "restore" || last["restored_from"] != 1.0 {
		t.Fatalf("after the restore: %v", last)
	}
}
