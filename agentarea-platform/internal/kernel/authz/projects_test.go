package authz

import (
	"context"
	"testing"
)

func TestFolderGrantIsReplacedInOneWrite(t *testing.T) {
	ctx := context.Background()
	g := newMem()
	const guest = "User:guest"
	steps := []struct {
		grant FolderGrant
		want  []string
	}{
		{FolderGrant{Folder: FolderViewer, Apps: AppsViewer}, []string{RelReader, RelAppsViewer}},
		{FolderGrant{Folder: FolderEditor, Apps: AppsOperator}, []string{RelReader, RelWriter, RelAppsOperator}},
		{FolderGrant{Folder: FolderViewer}, []string{RelReader}},
	}
	for _, step := range steps {
		before := g.writes
		if err := SetFolderGrant(ctx, g, "p1", guest, step.grant); err != nil {
			t.Fatal(err)
		}
		if g.writes != before+1 {
			t.Fatalf("%+v took %d writes", step.grant, g.writes-before)
		}
		have, _ := g.Read(ctx, Query{Type: TypeProject, ID: "p1", User: guest})
		if len(have) != len(step.want) {
			t.Fatalf("%+v: holds %v, want %v", step.grant, have, step.want)
		}
		for _, rel := range step.want {
			if !g.has(guest, rel, "project:p1") {
				t.Errorf("%+v: missing %s", step.grant, rel)
			}
		}
		roles, _ := FolderRoles(ctx, g, "p1")
		if roles[guest] != step.grant {
			t.Errorf("FolderRoles = %+v, want %+v", roles[guest], step.grant)
		}
	}
	if err := SetFolderGrant(ctx, g, "p1", guest, FolderGrant{Folder: FolderViewer, Apps: "apps.owner"}); err == nil {
		t.Error("an unknown app role was written")
	}
	if err := SetFolderGrant(ctx, g, "p1", guest, FolderGrant{Apps: AppsViewer}); err == nil {
		t.Error("an app role without a folder role was written")
	}
}

func TestFolderRoleChangeKeepsTheAppRoleAndClearTakesBoth(t *testing.T) {
	ctx := context.Background()
	g := newMem()
	const guest = "User:guest"
	if err := SetFolderGrant(ctx, g, "p1", guest, FolderGrant{Folder: FolderViewer, Apps: AppsOperator}); err != nil {
		t.Fatal(err)
	}
	if err := SetFolderRole(ctx, g, "p1", guest, FolderEditor); err != nil {
		t.Fatal(err)
	}
	roles, _ := FolderRoles(ctx, g, "p1")
	if roles[guest] != (FolderGrant{Folder: FolderEditor, Apps: AppsOperator}) {
		t.Fatalf("roles %+v", roles[guest])
	}
	if err := ClearFolderRole(ctx, g, "p1", guest); err != nil {
		t.Fatal(err)
	}
	if have, _ := g.Read(ctx, Query{Type: TypeProject, ID: "p1", User: guest}); len(have) != 0 {
		t.Fatalf("left %v", have)
	}
}

func TestRevokeUserFoldersTakesAppRoles(t *testing.T) {
	ctx := context.Background()
	g := newMem()
	g.tuples[Tuple{User: "Workspace:w1", Relation: RelWorkspace, Object: "project:p1"}] = true
	g.tuples[Tuple{User: "User:u1", Relation: RelReader, Object: "project:p1"}] = true
	g.tuples[Tuple{User: "User:u1", Relation: RelAppsViewer, Object: "project:p1"}] = true
	g.tuples[Tuple{User: "User:u1", Relation: RelAppsViewer, Object: "project:other"}] = true
	if err := RevokeUserFolders(ctx, g, "w1", "u1"); err != nil {
		t.Fatal(err)
	}
	if g.has("User:u1", RelAppsViewer, "project:p1") || g.has("User:u1", RelReader, "project:p1") {
		t.Error("a role on the workspace's folder was kept")
	}
	if !g.has("User:u1", RelAppsViewer, "project:other") {
		t.Error("a role on another workspace's folder was taken")
	}
}

func TestSharingIntoAFolderIsIdempotentAndGoesWithTheFolder(t *testing.T) {
	ctx := context.Background()
	g := newMem()
	for range 2 {
		if err := ShareIntoFolder(ctx, g, "c1", "p1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := ShareIntoFolder(ctx, g, "c2", "p1"); err != nil {
		t.Fatal(err)
	}
	if err := ShareIntoFolder(ctx, g, "c1", "p2"); err != nil {
		t.Fatal(err)
	}
	shared, err := SharedIntoFolder(ctx, g, "p1")
	if err != nil || len(shared) != 2 || !shared["c1"] || !shared["c2"] {
		t.Fatalf("shared %v %v", shared, err)
	}
	for range 2 {
		if err := UnshareFromFolder(ctx, g, "c2", "p1"); err != nil {
			t.Fatal(err)
		}
	}
	if g.has("project:p1", RelSharedIn, "resource:c2") {
		t.Fatal("still shared")
	}

	g.tuples[Tuple{User: "Workspace:w1", Relation: RelWorkspace, Object: "project:p1"}] = true
	if err := RevokeProject(ctx, g, "w1", "p1"); err != nil {
		t.Fatal(err)
	}
	if g.has("project:p1", RelSharedIn, "resource:c1") {
		t.Error("a share into the deleted folder was kept")
	}
	if !g.has("project:p2", RelSharedIn, "resource:c1") {
		t.Error("a share into another folder was taken")
	}
}
