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

// RevokeProject deletes every tuple on project:<id> and every share into it
// after its row's delete commits, and hangs the projects that were under it
// under the workspace root, as the database does (parent_project_id is set
// null). The caller logs a failure: the row is already gone.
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
	shares, err := rw.Read(ctx, Query{Type: TypeResource, Relation: RelSharedIn, User: ObjectRef(TypeProject, projectID)})
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(append(tuples, shares...), deleteChunk) {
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

// App roles on a folder (ADR-0066): what a person may do with the connections
// shared into it. A folder manager grants them on their folder.
const (
	AppsViewer   = "apps.viewer"
	AppsOperator = "apps.operator"
)

// AppRelations are the relations an app role holds, or false for a name that is no app role.
func AppRelations(role string) ([]string, bool) {
	switch role {
	case AppsViewer:
		return []string{RelAppsViewer}, true
	case AppsOperator:
		return []string{RelAppsOperator}, true
	}
	return nil, false
}

// AppRole is the app role a set of relations amounts to: the highest one
// held, "" for none.
func AppRole(relations []string) string {
	switch {
	case slices.Contains(relations, RelAppsOperator):
		return AppsOperator
	case slices.Contains(relations, RelAppsViewer):
		return AppsViewer
	}
	return ""
}

// FolderGrant is the predefined roles a subject holds on a folder: a folder
// role and an app role. Either is "" when none is held.
type FolderGrant struct {
	Folder string
	Apps   string
}

func isFolderRelation(rel string) bool {
	return rel == RelReader || rel == RelWriter || rel == RelManager
}

func isAppRelation(rel string) bool {
	return rel == RelAppsViewer || rel == RelAppsOperator
}

func isGrantRelation(rel string) bool { return isFolderRelation(rel) || isAppRelation(rel) }

// replaceRelations makes want exactly the relations among managed that subject
// holds on the project, in one write computed from a fresh read of their
// tuples there. A concurrent change fails the write instead of being lost.
func replaceRelations(ctx context.Context, rw ReadWriter, projectID, subject string, managed func(string) bool, want []string) error {
	have, err := rw.Read(ctx, Query{Type: TypeProject, ID: projectID, User: subject})
	if err != nil {
		return &OwnershipError{Msg: "OpenFGA grant read failed", Err: err}
	}
	var writes, deletes []Tuple
	held := map[string]bool{}
	for _, t := range have {
		if !managed(t.Relation) {
			continue
		}
		held[t.Relation] = true
		if !slices.Contains(want, t.Relation) {
			deletes = append(deletes, t)
		}
	}
	for _, rel := range want {
		if !held[rel] {
			writes = append(writes, Tuple{User: subject, Relation: rel, Object: ObjectRef(TypeProject, projectID)})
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

// SetFolderRole makes role exactly the folder role subject holds on the
// project; the app role it holds there is kept.
func SetFolderRole(ctx context.Context, rw ReadWriter, projectID, subject, role string) error {
	want, ok := FolderRelations(role)
	if !ok {
		return &OwnershipError{Msg: "OpenFGA grant write failed", Err: errors.New("unknown folder role " + role)}
	}
	return replaceRelations(ctx, rw, projectID, subject, isFolderRelation, want)
}

// SetFolderGrant makes g exactly the predefined roles subject holds on the
// project, folder role and app role in one write. A folder role is required:
// an app role reaches nothing in a folder its holder cannot open.
func SetFolderGrant(ctx context.Context, rw ReadWriter, projectID, subject string, g FolderGrant) error {
	want, ok := FolderRelations(g.Folder)
	if !ok {
		return &OwnershipError{Msg: "OpenFGA grant write failed", Err: errors.New("unknown folder role " + g.Folder)}
	}
	if g.Apps != "" {
		apps, ok := AppRelations(g.Apps)
		if !ok {
			return &OwnershipError{Msg: "OpenFGA grant write failed", Err: errors.New("unknown app role " + g.Apps)}
		}
		want = append(want, apps...)
	}
	return replaceRelations(ctx, rw, projectID, subject, isGrantRelation, want)
}

// ClearFolderRole takes every predefined role subject holds on the project.
func ClearFolderRole(ctx context.Context, rw ReadWriter, projectID, subject string) error {
	return replaceRelations(ctx, rw, projectID, subject, isGrantRelation, nil)
}

// FolderRoles are the predefined roles the project's direct subjects hold, by
// graph subject; a userset or wildcard subject is not a person and is left out.
func FolderRoles(ctx context.Context, r Reader, projectID string) (map[string]FolderGrant, error) {
	tuples, err := r.Read(ctx, Query{Type: TypeProject, ID: projectID})
	if err != nil {
		return nil, err
	}
	held := map[string][]string{}
	for _, t := range tuples {
		if isGrantRelation(t.Relation) && !strings.ContainsAny(t.User, "*#") {
			held[t.User] = append(held[t.User], t.Relation)
		}
	}
	out := make(map[string]FolderGrant, len(held))
	for subject, rels := range held {
		folder, _ := FolderRole(rels)
		out[subject] = FolderGrant{Folder: folder, Apps: AppRole(rels)}
	}
	return out, nil
}

// RevokeUserFolders deletes the predefined roles the user holds on every
// project of the workspace, its root included, and on no other workspace's.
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
		if isGrantRelation(t.Relation) && in[t.ObjectID()] {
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

// AppShare is resource:<connection>#shared_in@project:<folder>: whoever holds
// an app role on the folder reaches the connection. Linking a connection to a
// folder does not share it.
func AppShare(connectionID, projectID string) Tuple {
	return Tuple{User: ObjectRef(TypeProject, projectID), Relation: RelSharedIn, Object: ObjectRef(TypeResource, connectionID)}
}

// ShareIntoFolder writes AppShare; one already there is not an error.
func ShareIntoFolder(ctx context.Context, w Writer, connectionID, projectID string) error {
	_, err := WriteIdempotent(ctx, w, AppShare(connectionID, projectID))
	return err
}

// UnshareFromFolder deletes AppShare; one already gone is not an error.
func UnshareFromFolder(ctx context.Context, w Writer, connectionID, projectID string) error {
	_, err := DeleteIdempotent(ctx, w, AppShare(connectionID, projectID))
	return err
}

// SharedIntoFolder are the ids of the connections shared into the project.
func SharedIntoFolder(ctx context.Context, r Reader, projectID string) (map[string]bool, error) {
	tuples, err := r.Read(ctx, Query{Type: TypeResource, Relation: RelSharedIn, User: ObjectRef(TypeProject, projectID)})
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(tuples))
	for _, t := range tuples {
		out[t.ObjectID()] = true
	}
	return out, nil
}
