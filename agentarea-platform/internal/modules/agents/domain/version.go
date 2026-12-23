package domain

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Origins of an agent version.
const (
	VersionCreate  = "create"
	VersionEdit    = "edit"
	VersionSkill   = "skill"
	VersionRestore = "restore"
	// VersionMigration is a state the history did not record when it was
	// saved: from before versions, or by a release that keeps none.
	VersionMigration = "migration"
)

// VersionSpec is what a run acts on, whole. Its fields are the names a
// version's changes are listed by.
type VersionSpec struct {
	Instruction        *string          `json:"instruction"`
	ModelID            *string          `json:"model_id"`
	ClientID           *string          `json:"client_id"`
	AgentType          string           `json:"agent_type"`
	Planning           *bool            `json:"planning"`
	A2UIEnabled        *bool            `json:"a2ui_enabled"`
	ReasoningEffort    *string          `json:"reasoning_effort"`
	ReasoningMaxTokens *int32           `json:"reasoning_max_tokens"`
	AnswerCheck        json.RawMessage  `json:"answer_check"`
	Tools              json.RawMessage  `json:"tools"`
	Skills             []VersionedSkill `json:"skills"`
	// Approvals are the approval targets the agent's tools were ticked for.
	Approvals []string `json:"approvals"`
}

// VersionedSkill is a skill and the version of it the agent had; VersionID is
// nil for a skill that recorded none.
type VersionedSkill struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	VersionID *string `json:"version_id"`
}

// Version is one saved state of an agent.
type Version struct {
	Number        int
	Spec          VersionSpec
	Changes       []string
	Origin        string
	RestoredFrom  *int
	CreatedBy     string
	ActingAgentID *string
	CreatedAt     time.Time
}

// VersionSpecOf is a's state as a version holds it.
func VersionSpecOf(a Agent, approvals []string) VersionSpec {
	skills := make([]VersionedSkill, len(a.Skills))
	for i, s := range a.Skills {
		skills[i] = VersionedSkill{ID: s.ID, Name: s.Name, VersionID: s.VersionID}
	}
	slices.SortFunc(skills, func(x, y VersionedSkill) int { return strings.Compare(x.ID, y.ID) })
	targets := slices.Clone(approvals)
	if targets == nil {
		targets = []string{}
	}
	slices.Sort(targets)
	return VersionSpec{
		Instruction: a.Instruction, ModelID: a.ModelID, ClientID: a.ClientID, AgentType: a.AgentType, Planning: a.Planning,
		A2UIEnabled: a.A2UIEnabled, ReasoningEffort: a.ReasoningEffort, ReasoningMaxTokens: a.ReasoningMaxTokens,
		AnswerCheck: rawOr(a.AnswerCheck, "null"), Tools: listOr(a.Tools), Skills: skills, Approvals: slices.Compact(targets),
	}
}

func rawOr(raw []byte, def string) json.RawMessage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return json.RawMessage(def)
	}
	return json.RawMessage(raw)
}

// listOr is the tools column as a list: null and a legacy object are no tools.
func listOr(raw []byte) json.RawMessage {
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		return json.RawMessage(raw)
	}
	return json.RawMessage("[]")
}

// decoded is raw as plain JSON values, equal whatever the spacing and key order.
func decoded(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return v
}

// toolSet is the tools as a run reads them: their order says nothing, and
// empty settings are no settings.
func toolSet(raw json.RawMessage) map[string]int {
	out := map[string]int{}
	list, _ := decoded(raw).([]any)
	for _, t := range list {
		if o, ok := t.(map[string]any); ok {
			if st, ok := o["settings"].(map[string]any); ok && len(st) == 0 {
				delete(o, "settings")
			}
		}
		b, err := json.Marshal(t)
		if err != nil {
			continue
		}
		out[string(b)]++
	}
	return out
}

func sorted(v []string) []string {
	out := slices.Clone(v)
	slices.Sort(out)
	return out
}

// said is a text field's value: unset and empty are the same to a run.
func said(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func on(p *bool) bool { return p != nil && *p }

// ChangesFrom names what differs from prev, in the order the editor shows it.
func (v VersionSpec) ChangesFrom(prev VersionSpec) []string {
	out := []string{}
	add := func(name string, same bool) {
		if !same {
			out = append(out, name)
		}
	}
	add("instruction", said(v.Instruction) == said(prev.Instruction))
	add("model", said(v.ModelID) == said(prev.ModelID) && said(v.ClientID) == said(prev.ClientID))
	add("reasoning", said(v.ReasoningEffort) == said(prev.ReasoningEffort) && reflect.DeepEqual(v.ReasoningMaxTokens, prev.ReasoningMaxTokens))
	add("tools", maps.Equal(toolSet(v.Tools), toolSet(prev.Tools)))
	add("approvals", slices.Equal(sorted(v.Approvals), sorted(prev.Approvals)))
	add("skills", slices.EqualFunc(v.Skills, prev.Skills, func(x, y VersionedSkill) bool {
		return x.ID == y.ID && said(x.VersionID) == said(y.VersionID)
	}))
	add("behaviour", v.AgentType == prev.AgentType && on(v.Planning) == on(prev.Planning) && on(v.A2UIEnabled) == on(prev.A2UIEnabled) &&
		reflect.DeepEqual(decoded(v.AnswerCheck), decoded(prev.AnswerCheck)))
	return out
}
