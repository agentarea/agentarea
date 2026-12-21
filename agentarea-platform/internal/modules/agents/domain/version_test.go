package domain

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestVersionSpecNamesOnlyWhatARunWouldSee(t *testing.T) {
	text, empty, off := "do it", "", false
	v1, v2 := "v1", "v2"
	base := VersionSpecOf(Agent{Instruction: &text, AgentType: "stateless",
		Tools:  []byte(`[{"name": "agentarea/web", "type": "code"}]`),
		Skills: []SkillRef{{ID: "b", VersionID: &v1}, {ID: "a", VersionID: &v1}}}, []string{"tool:web", "tool:web"})

	// The column's spacing and key order, a null beside its default and the
	// order skills are read in are not changes.
	same := VersionSpecOf(Agent{Instruction: &text, ModelID: &empty, Planning: &off, AgentType: "stateless",
		Tools: []byte(`[{"type":"code","name":"agentarea/web"}]`), AnswerCheck: []byte("null"),
		Skills: []SkillRef{{ID: "a", VersionID: &v1}, {ID: "b", VersionID: &v1}}}, []string{"tool:web"})
	if got := same.ChangesFrom(base); len(got) != 0 {
		t.Errorf("changes %v, want none", got)
	}

	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	var stored VersionSpec
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if got := base.ChangesFrom(stored); len(got) != 0 {
		t.Errorf("a stored spec reads back changed: %v", got)
	}

	next := VersionSpecOf(Agent{Instruction: &empty, AgentType: "stateless", Tools: []byte(`{}`),
		Skills: []SkillRef{{ID: "a", VersionID: &v2}, {ID: "b", VersionID: &v1}}}, nil)
	if got, want := next.ChangesFrom(base), []string{"instruction", "tools", "approvals", "skills"}; !reflect.DeepEqual(got, want) {
		t.Errorf("changes %v, want %v", got, want)
	}
}

func TestSkillRepoCommitIsTheArchiveComment(t *testing.T) {
	archive := func(comment string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		if err := w.SetComment(comment); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	sha := strings.Repeat("a1", 20)
	if got := SkillRepoCommit(archive(sha)); got == nil || *got != sha {
		t.Errorf("commit %v", got)
	}
	if got := SkillRepoCommit(archive("made by hand")); got != nil {
		t.Errorf("a comment that is no commit: %s", *got)
	}
}
