package service

import (
	"context"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

type skillPackagesFake struct {
	SkillPackages
	pkg sandboxapi.SkillPackage
}

func (f skillPackagesFake) Package(context.Context, Principal, api.Skill) (sandboxapi.SkillPackage, error) {
	return f.pkg, nil
}

type referencedSkills struct {
	taskFiles
	refs map[string]sandboxapi.SkillPackage
}

func (w *referencedSkills) ReferenceSkill(_ context.Context, workspaceID, taskID, dir string, pkg sandboxapi.SkillPackage) error {
	w.refs[workspaceID+"/"+taskID+"/"+dir] = pkg
	return nil
}

func TestAnActivatedSkillIsReferencedNotCopied(t *testing.T) {
	p := testPrincipal()
	pkg := sandboxapi.SkillPackage{Prefix: "skills/ws/packages/abc/", Files: []sandboxapi.PackageFile{
		{Path: "SKILL.md", Size: 7}, {Path: "scripts/calc.py", Size: 8},
	}}
	ws := &referencedSkills{refs: map[string]sandboxapi.SkillPackage{}}
	s := New(Deps{Workspace: ws, Skills: skillPackagesFake{pkg: pkg}, Log: quiet()})
	in := SkillActivation{TaskID: "sub", FilesTaskID: "parent", Skill: api.Skill{ID: "11111111-2222-3333-4444-555555555555", Name: "Смета"}}
	directory, paths, err := s.referenceSkill(context.Background(), p, in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(directory, "inputs/skills/смета-") || len(paths) != 2 || paths[1] != directory+"/scripts/calc.py" {
		t.Fatalf("directory %q paths %v", directory, paths)
	}
	dir := strings.TrimPrefix(directory, "inputs/skills/")
	if got := ws.refs[p.WorkspaceID+"/parent/"+dir]; got.Prefix != pkg.Prefix {
		t.Fatalf("the reference went to %v, want the task whose files the run works on", ws.refs)
	}
	if len(ws.files) != 0 {
		t.Fatalf("the skill's files were copied: %v", ws.files)
	}
}
