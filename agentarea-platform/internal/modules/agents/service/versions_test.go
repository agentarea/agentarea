package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// versionFakeApprovals keeps each agent's approval targets as Sync set them.
type versionFakeApprovals struct{ targets map[string][]string }

func (f *versionFakeApprovals) Targets(_ context.Context, _ scope.Workspace, ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, id := range ids {
		if t := f.targets[id]; len(t) > 0 {
			out[id] = t
		}
	}
	return out, nil
}

func (f *versionFakeApprovals) Sync(_ context.Context, _ db.Session, _ authn.Caller, id string, targets []string) error {
	f.targets[id] = targets
	return nil
}

func (f *versionFakeApprovals) Release(context.Context, db.Session, authn.Caller, string, []string) error {
	return nil
}

func versionText(s string) Set[string] { return Set[string]{Set: true, Value: &s} }

type versionStep struct {
	Origin  string
	Changes []string
}

func versionSteps(t *testing.T, s *Service, c authn.Caller, id string) []versionStep {
	t.Helper()
	vs, err := s.Versions(context.Background(), c, id)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]versionStep, len(vs))
	for i, v := range vs {
		if v.Number != len(vs)-i {
			t.Fatalf("version %d at place %d of %d", v.Number, i, len(vs))
		}
		out[len(vs)-1-i] = versionStep{v.Origin, v.Changes}
	}
	return out
}

func TestAgentVersionsFollowEditsAndSkillsAndGoBack(t *testing.T) {
	ctx := context.Background()
	_, _, _, _, k, c := skillSetup(t)
	s := k.s
	sk, err := k.CreateFromContent(ctx, c, "---\nname: PDF\n---\nold", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	skill := uuid.MustParse(sk.ID)
	v, err := s.Create(ctx, c, Create{Name: "A", Instruction: "one", AgentType: "stateless", SkillIDs: []string{sk.ID}})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	edit := func(p Patch) {
		t.Helper()
		if _, err := s.Update(ctx, c, id, p); err != nil {
			t.Fatal(err)
		}
	}
	running := func() (string, string, int) {
		t.Helper()
		def, err := Definitions{Service: s}.Definition(ctx, c.Workspace, id)
		if err != nil || len(def.Skills) != 1 {
			t.Fatalf("%+v %v", def, err)
		}
		return def.Instruction, def.Skills[0].Package, def.Version
	}

	edit(Patch{Instruction: versionText("two")})
	// A rename and a save of what is already there leave the version as it is.
	name := "Renamed"
	edit(Patch{Name: &name, Instruction: versionText("two"), SkillIDs: &[]string{sk.ID}})
	body := "---\nname: PDF\n---\nnew"
	if _, err := k.Update(ctx, c, skill, nil, nil, &body); err != nil {
		t.Fatal(err)
	}
	want := []versionStep{{"create", []string{}}, {"edit", []string{"instruction"}}, {"skill", []string{"skills"}}}
	if got := versionSteps(t, s, c, id); !reflect.DeepEqual(got, want) {
		t.Fatalf("versions %+v, want %+v", got, want)
	}
	_, newPackage, number := running()
	if number != 3 || newPackage == *sk.S3Path {
		t.Fatalf("runs version %d on package %s", number, newPackage)
	}

	// Going back returns the instruction and the skill as that version had them,
	// and an edit that keeps the skill keeps it there.
	if _, err := s.RestoreVersion(ctx, c, id, 1, false); err != nil {
		t.Fatal(err)
	}
	edit(Patch{Instruction: versionText("three"), SkillIDs: &[]string{sk.ID}})
	if text, pkg, n := running(); text != "three" || pkg != *sk.S3Path || n != 5 {
		t.Fatalf("after going back: %q on %s, version %d", text, pkg, n)
	}
	vs, err := s.Versions(ctx, c, id)
	if err != nil || vs[1].Origin != domain.VersionRestore || vs[1].RestoredFrom == nil || *vs[1].RestoredFrom != 1 {
		t.Fatalf("%+v %v", vs, err)
	}

	// The skill's next version reaches the agent again.
	body = "---\nname: PDF\n---\nnewest"
	next, err := k.Update(ctx, c, skill, nil, nil, &body)
	if err != nil {
		t.Fatal(err)
	}
	if _, pkg, n := running(); pkg != *next.S3Path || n != 6 {
		t.Fatalf("runs %s, version %d", pkg, n)
	}
}

func TestRestoreRefusesWhatIsGoneUntilTold(t *testing.T) {
	ctx := context.Background()
	_, _, _, _, k, c := skillSetup(t)
	s := k.s
	sk, err := k.CreateFromContent(ctx, c, "# PDF", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Create(ctx, c, Create{Name: "A", Instruction: "one", AgentType: "stateless", SkillIDs: []string{sk.ID}})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	if _, err := s.Update(ctx, c, id, Patch{Instruction: versionText("two")}); err != nil {
		t.Fatal(err)
	}
	if err := k.Delete(ctx, c, uuid.MustParse(sk.ID)); err != nil {
		t.Fatal(err)
	}
	if got := versionSteps(t, s, c, id); len(got) != 3 || got[2].Origin != "skill" {
		t.Fatalf("deleting the skill: %+v", got)
	}
	var missing *VersionMissingError
	if _, err := s.RestoreVersion(ctx, c, id, 1, false); !errors.As(err, &missing) ||
		!reflect.DeepEqual(missing.Missing, []Missing{{Kind: "skill", ID: sk.ID, Name: sk.Name}}) {
		t.Fatalf("restore: %v", err)
	}
	back, err := s.RestoreVersion(ctx, c, id, 1, true)
	if err != nil || *back.Agent.Instruction != "one" || len(back.Agent.Skills) != 0 {
		t.Fatalf("%+v %v", back, err)
	}
	if _, err := s.RestoreVersion(ctx, c, id, 99, true); !errors.Is(err, ErrVersionNotFound) {
		t.Fatalf("no such version: %v", err)
	}
}

func TestRestoreNeverDropsAnApproval(t *testing.T) {
	ctx := context.Background()
	_, _, s, c := clientSetup(t)
	approvals := &versionFakeApprovals{targets: map[string][]string{}}
	s.UseApprovals(approvals)
	tick := func(name string, held bool) domain.Tool {
		return domain.Tool{Type: domain.ToolCode, Name: name, Settings: &domain.Settings{RequiresUserConfirmation: &held}}
	}
	v, err := s.Create(ctx, c, Create{Name: "A", AgentType: "stateless",
		Tools: []domain.Tool{tick("agentarea/shell", true), tick("agentarea/web", false)}})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	// shell goes away with its approval; web is held from now on.
	if _, err := s.Update(ctx, c, id, Patch{Tools: &[]domain.Tool{tick("agentarea/web", true)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RestoreVersion(ctx, c, id, 1, false); err != nil {
		t.Fatal(err)
	}
	if got := approvals.targets[id]; !reflect.DeepEqual(got, []string{"tool:shell", "tool:web"}) {
		t.Errorf("held for approval after going back: %v", got)
	}
}

// A version that offered every tool of a connection has no place for one
// tool's tick, so what holds that tool now holds the connection.
func TestRestoreHoldsAConnectionWhoseToolIsHeldNow(t *testing.T) {
	_, _, s, c := clientSetup(t)
	conn, other := uuid.NewString(), uuid.NewString()
	raw, err := StoredJSON([]domain.Tool{{Type: domain.ToolConnection, Name: conn}, {Type: domain.ToolConnection, Name: other}})
	if err != nil {
		t.Fatal(err)
	}
	v := VersionView{Version: domain.Version{Spec: domain.VersionSpec{Tools: raw, AgentType: "stateless"}}}
	p, _, err := s.restorePatch(context.Background(), c.Workspace, domain.Agent{}, v, []string{"tool:conn:" + conn + ":delete"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := liftApprovals(*p.Tools); !reflect.DeepEqual(got, []string{"tool:conn:" + conn + ":*"}) {
		t.Errorf("held after going back: %v", got)
	}
}

func TestRestoreKeepsAClientTheCallerMayNotUse(t *testing.T) {
	ctx := context.Background()
	d, g, s, c := clientSetup(t)
	x := NewClients(s, ClientPorts{APIURL: "https://api.test/"})
	client, err := x.Create(ctx, c, "Codex", nil, "codex")
	if err != nil {
		t.Fatal(err)
	}
	clientID := client.ID.String()
	v, err := s.Create(ctx, c, Create{Name: "A", Instruction: "one", AgentType: "stateless", ClientID: &clientID})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	if _, err := s.Update(ctx, c, id, Patch{Instruction: versionText("two")}); err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	g.deny[clientID] = true
	g.mu.Unlock()
	back, err := s.RestoreVersion(ctx, c, id, 1, false)
	if err != nil || *back.Agent.Instruction != "one" || back.Agent.ClientID == nil || *back.Agent.ClientID != clientID {
		t.Fatalf("%+v %v", back.Agent, err)
	}

	// With the version's client gone, what runs the agent now stays.
	model := uuid.NewString()
	clientExec(t, d, c.Workspace, "UPDATE agents SET client_id = NULL, model_id = $1 WHERE id = $2", model, id)
	clientExec(t, d, c.Workspace, "DELETE FROM clients WHERE id = $1", clientID)
	back, err = s.RestoreVersion(ctx, c, id, 1, true)
	if err != nil || back.Agent.ModelID == nil || *back.Agent.ModelID != model {
		t.Fatalf("%+v %v", back.Agent, err)
	}
}

// A release without versions may still save agents while a new one rolls out.
func TestAnEditRecordsWhatAnOlderReleaseSaved(t *testing.T) {
	ctx := context.Background()
	d, _, s, c := clientSetup(t)
	v, err := s.Create(ctx, c, Create{Name: "A", Instruction: "one", AgentType: "stateless"})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	clientExec(t, d, c.Workspace, "UPDATE agents SET instruction = 'old release' WHERE id = $1", id)
	if err := s.Archive(ctx, c, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(ctx, c, id); err != nil {
		t.Fatal(err)
	}
	planning := true
	if _, err := s.Update(ctx, c, id, Patch{Planning: Set[bool]{Set: true, Value: &planning}}); err != nil {
		t.Fatal(err)
	}
	want := []versionStep{{"create", []string{}}, {"migration", []string{"instruction"}}, {"edit", []string{"behaviour"}}}
	if got := versionSteps(t, s, c, id); !reflect.DeepEqual(got, want) {
		t.Fatalf("versions %+v, want %+v", got, want)
	}

	// An agent that release made has no versions: its state is the first.
	clientExec(t, d, c.Workspace, "DELETE FROM agent_versions WHERE agent_id = $1", id)
	if _, err := s.Update(ctx, c, id, Patch{Instruction: versionText("two")}); err != nil {
		t.Fatal(err)
	}
	want = []versionStep{{"migration", []string{}}, {"edit", []string{"instruction"}}}
	if got := versionSteps(t, s, c, id); !reflect.DeepEqual(got, want) {
		t.Fatalf("versions %+v, want %+v", got, want)
	}
}

func TestEditsOfDifferentFieldsAtOnceBothStay(t *testing.T) {
	ctx := context.Background()
	_, _, s, c := clientSetup(t)
	v, err := s.Create(ctx, c, Create{Name: "A", Instruction: "one", AgentType: "stateless"})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Agent.ID
	for i := range 10 {
		text := versionText(uuid.NewString())
		errs := make(chan error, 2)
		go func() { _, err := s.Update(ctx, c, id, Patch{Instruction: text}); errs <- err }()
		on := i%2 == 0
		go func() {
			_, err := s.Update(ctx, c, id, Patch{Planning: Set[bool]{Set: true, Value: &on}})
			errs <- err
		}()
		if err := errors.Join(<-errs, <-errs); err != nil {
			t.Fatal(err)
		}
		got, err := s.Get(ctx, c, id)
		if err != nil || *got.Agent.Instruction != *text.Value || *got.Agent.Planning != on {
			t.Fatalf("round %d lost an edit: %+v %v", i, got.Agent, err)
		}
	}
}
