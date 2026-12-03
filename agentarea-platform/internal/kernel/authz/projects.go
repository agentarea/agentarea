package authz

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// ProjectParent is where a project hangs: under its parent project, or under
// the workspace's root project at the top.
func ProjectParent(projectID, workspaceID string, parentID *string) Tuple {
	parent := RootProject(workspaceID)
	if parentID != nil {
		parent = ObjectRef(TypeProject, *parentID)
	}
	return Tuple{User: parent, Relation: RelParent, Object: ObjectRef(TypeProject, projectID)}
}

// ProjectSeed is what a new project needs before its row commits: it belongs
// to its workspace, hangs under its parent, and its creator reads, writes and
// manages it. creator is a graph subject ("User:<id>").
func ProjectSeed(projectID, workspaceID string, parentID *string, creator string) []Tuple {
	object := ObjectRef(TypeProject, projectID)
	seed := []Tuple{
		{User: ObjectRef(TypeWorkspace, workspaceID), Relation: RelWorkspace, Object: object},
		ProjectParent(projectID, workspaceID, parentID),
	}
	for _, rel := range OwnerRelations() {
		seed = append(seed, Tuple{User: creator, Relation: rel, Object: object})
	}
	return seed
}

// SeedProject writes ProjectSeed, one idempotent write per tuple.
func SeedProject(ctx context.Context, w Writer, projectID, workspaceID string, parentID *string, creator string) error {
	for _, t := range ProjectSeed(projectID, workspaceID, parentID, creator) {
		if _, err := WriteIdempotent(ctx, w, t); err != nil {
			return err
		}
	}
	return nil
}

// MoveProject rewrites the project's parent tuple in one write.
func MoveProject(ctx context.Context, rw ReadWriter, projectID, workspaceID string, parentID *string) error {
	want := ProjectParent(projectID, workspaceID, parentID)
	have, err := rw.Read(ctx, Query{Type: TypeProject, ID: projectID, Relation: RelParent})
	if err != nil {
		return &OwnershipError{Msg: "OpenFGA grant read failed", Err: err}
	}
	var stale []Tuple
	present := false
	for _, t := range have {
		if t == want {
			present = true
			continue
		}
		stale = append(stale, t)
	}
	var writes []Tuple
	if !present {
		writes = []Tuple{want}
	}
	if len(writes) == 0 && len(stale) == 0 {
		return nil
	}
	if err := rw.Write(ctx, writes, stale); err != nil {
		return &OwnershipError{Msg: "OpenFGA grant write failed", Err: err}
	}
	return nil
}

// deleteChunk is how many tuples one delete request carries; the graph caps a request.
const deleteChunk = 50

// RevokeProject deletes every tuple on project:<id> after its row's delete
// commits, and hangs the projects that were under it under the workspace
// root, as the database does (parent_project_id is set null). The caller logs
// a failure: the row is already gone.
func RevokeProject(ctx context.Context, rw ReadWriter, workspaceID, projectID string) error {
	children, err := rw.Read(ctx, Query{Type: TypeProject, Relation: RelParent, User: ObjectRef(TypeProject, projectID)})
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := rw.Write(ctx, []Tuple{ProjectParent(child.ObjectID(), workspaceID, nil)}, []Tuple{child}); err != nil {
			return err
		}
	}
	tuples, err := rw.Read(ctx, Query{Type: TypeProject, ID: projectID})
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(tuples, deleteChunk) {
		if err := rw.Write(ctx, nil, chunk); err != nil && !isMissingTupleError(err) {
			return err
		}
	}
	return nil
}

// Roles a folder is shared with: each is a set of the folder's relations, the
// model having no roll-up.
const (
	FolderViewer  = "viewer"
	FolderEditor  = "editor"
	FolderManager = "manager"
)

// FolderRelations are the relations a role holds, or false for a name that is no role.
func FolderRelations(role string) ([]string, bool) {
	switch role {
	case FolderViewer:
		return []string{RelReader}, true
	case FolderEditor:
		return []string{RelReader, RelWriter}, true
	case FolderManager:
		return []string{RelReader, RelWriter, RelManager}, true
	}
	return nil, false
}

// FolderRole is the role a set of relations amounts to: the highest one held.
func FolderRole(relations []string) (string, bool) {
	switch {
	case slices.Contains(relations, RelManager):
		return FolderManager, true
	case slices.Contains(relations, RelWriter):
		return FolderEditor, true
	case slices.Contains(relations, RelReader):
		return FolderViewer, true
	}
	return "", false
}

func folderTuples(projectID, subject string, relations []string) []Tuple {
	out := make([]Tuple, len(relations))
	for i, rel := range relations {
		out[i] = Tuple{User: subject, Relation: rel, Object: ObjectRef(TypeProject, projectID)}
	}
	return out
}

func isFolderRelation(rel string) bool {
	return rel == RelReader || rel == RelWriter || rel == RelManager
}

// SetFolderRole makes role exactly what subject holds on the project, in one
// write computed from a fresh read of their tuples there.
func SetFolderRole(ctx context.Context, rw ReadWriter, projectID, subject, role string) error {
	want, ok := FolderRelations(role)
	if !ok {
		return &OwnershipError{Msg: "OpenFGA grant write failed", Err: errors.New("unknown folder role " + role)}
	}
	have, err := rw.Read(ctx, Query{Type: TypeProject, ID: projectID, User: subject})
	if err != nil {
		return &OwnershipError{Msg: "OpenFGA grant read failed", Err: err}
	}
	var writes, deletes []Tuple
	held := map[string]bool{}
	for _, t := range have {
		if !isFolderRelation(t.Relation) {
			continue
		}
		held[t.Relation] = true
		if !slices.Contains(want, t.Relation) {
			deletes = append(deletes, t)
		}
	}
	for _, t := range folderTuples(projectID, subject, want) {
		if !held[t.Relation] {
			writes = append(writes, t)
		}
	}
	if len(writes) == 0 && len(deletes) == 0 {
		return nil
	}
	if err := rw.Write(ctx, writes, deletes); err != nil {
		return &OwnershipError{Msg: "OpenFGA grant write failed", Err: err}
	}
	return nil
}

// ClearFolderRole takes every relation subject holds on the project.
func ClearFolderRole(ctx context.Context, rw ReadWriter, projectID, subject string) error {
	have, err := rw.Read(ctx, Query{Type: TypeProject, ID: projectID, User: subject})
	if err != nil {
		return &OwnershipError{Msg: "OpenFGA grant read failed", Err: err}
	}
	var deletes []Tuple
	for _, t := range have {
		if isFolderRelation(t.Relation) {
			deletes = append(deletes, t)
		}
	}
	if len(deletes) == 0 {
		return nil
	}
	if err := rw.Write(ctx, nil, deletes); err != nil {
		return &OwnershipError{Msg: "OpenFGA grant write failed", Err: err}
	}
	return nil
}

// FolderRoles are the roles the project's direct subjects hold, by graph
// subject; a userset or wildcard subject is not a person and is left out.
func FolderRoles(ctx context.Context, r Reader, projectID string) (map[string]string, error) {
	tuples, err := r.Read(ctx, Query{Type: TypeProject, ID: projectID})
	if err != nil {
		return nil, err
	}
	held := map[string][]string{}
	for _, t := range tuples {
		if isFolderRelation(t.Relation) && !strings.ContainsAny(t.User, "*#") {
			held[t.User] = append(held[t.User], t.Relation)
		}
	}
	out := make(map[string]string, len(held))
	for subject, rels := range held {
		if role, ok := FolderRole(rels); ok {
			out[subject] = role
		}
	}
	return out, nil
}

// RevokeUserFolders deletes the reader, writer and manager tuples the user
// holds on every project of the workspace, its root included, and on no other
// workspace's.
func RevokeUserFolders(ctx context.Context, rw ReadWriter, workspaceID, userID string) error {
	owned, err := rw.Read(ctx, Query{Type: TypeProject, Relation: RelWorkspace, User: ObjectRef(TypeWorkspace, workspaceID)})
	if err != nil {
		return err
	}
	in := make(map[string]bool, len(owned))
	for _, t := range owned {
		in[t.ObjectID()] = true
	}
	mine, err := rw.Read(ctx, Query{Type: TypeProject, User: UserSubject(userID)})
	if err != nil {
		return err
	}
	var deletes []Tuple
	for _, t := range mine {
		if isFolderRelation(t.Relation) && in[t.ObjectID()] {
			deletes = append(deletes, t)
		}
	}
	for chunk := range slices.Chunk(deletes, deleteChunk) {
		if err := rw.Write(ctx, nil, chunk); err != nil && !isMissingTupleError(err) {
			return err
		}
	}
	return nil
}
