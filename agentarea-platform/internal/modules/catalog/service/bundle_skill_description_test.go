package service

import (
	"strings"
	"testing"
)

func TestAPlanWarnsOfASkillAgentsCannotChoose(t *testing.T) {
	p := analyzeWith(t, newDeployFixture(t), `
name: shop
agents: [{key: a, name: A, model: us-model, skills: [told, untold, filed, linked]}]
skills:
  - {key: told, name: told, source_type: content, content: "---\nname: told\ndescription: When a client asks\n---\nbody"}
  - {key: untold, name: untold, source_type: content, content: "---\nname: untold\n---\nbody"}
  - {key: filed, name: filed, source_type: files, files: {SKILL.md: "---\nname: filed\n---\nbody", b.csv: "description: not here"}}
  - {key: linked, name: linked, source_type: github, source_url: "https://github.com/o/r/tree/main/s"}
`, nil)
	var warned []string
	for _, i := range p.Issues {
		if strings.Contains(i.Message, "has no description") {
			warned = append(warned, string(i.Severity)+" "+*i.EntityKey)
		}
	}
	if got := strings.Join(warned, ", "); got != "warn untold, warn filed" {
		t.Fatalf("warned of %q in %+v", got, p.Issues)
	}
}
