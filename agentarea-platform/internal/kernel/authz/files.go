package authz

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"slices"
	"strings"
)

// FileGrant lets an agent read a file or a folder of its workspace's files,
// and save there with Write. Path is relative to the workspace's files; "" is
// all of them, and a folder's grant holds for everything under it. The grant
// follows the path: what is moved away leaves it, what is put there joins it.
type FileGrant struct {
	Path  string
	Write bool
}

// FileObjectID is path's id in the graph. A path is any text up to 1024
// bytes and a graph id is neither, so the id carries the path's digest.
func FileObjectID(workspaceID, filePath string) string {
	sum := sha256.Sum256([]byte(filePath))
	return workspaceID + "." + hex.EncodeToString(sum[:])
}

// FileTuple is g as agentID holds it in workspaceID.
func FileTuple(workspaceID, agentID string, g FileGrant) Tuple {
	rel := RelReader
	if g.Write {
		rel = RelWriter
	}
	return Tuple{User: AgentSubject(agentID), Relation: rel, Object: ObjectRef(TypeFile, FileObjectID(workspaceID, g.Path))}
}

// maxTuplesPerWrite is how many tuples OpenFGA takes in one request.
const maxTuplesPerWrite = 100

// SyncAgentFiles makes grants exactly the files agentID holds in workspaceID.
// It goes by what the graph holds, so a grant an unfinished save left behind is
// withdrawn too. Withdrawals go first: a failure between them leaves the agent
// less, never more.
func SyncAgentFiles(ctx context.Context, rw ReadWriter, workspaceID, agentID string, grants []FileGrant) error {
	held, err := rw.Read(ctx, Query{Type: TypeFile, User: AgentSubject(agentID)})
	if err != nil {
		return err
	}
	stale := map[Tuple]bool{}
	for _, t := range held {
		if _, id := SplitObject(t.Object); strings.HasPrefix(id, workspaceID+".") {
			stale[t] = true
		}
	}
	var writes, deletes []Tuple
	for _, g := range grants {
		t := FileTuple(workspaceID, agentID, g)
		if !stale[t] {
			writes = append(writes, t)
		}
		delete(stale, t)
	}
	for t := range stale {
		deletes = append(deletes, t)
	}
	for batch := range slices.Chunk(deletes, maxTuplesPerWrite) {
		if err := rw.Write(ctx, nil, batch); err != nil {
			return &OwnershipError{Msg: "OpenFGA grant delete failed", Err: err}
		}
	}
	for batch := range slices.Chunk(writes, maxTuplesPerWrite) {
		if err := rw.Write(ctx, batch, nil); err != nil {
			return &OwnershipError{Msg: "OpenFGA grant write failed", Err: err}
		}
	}
	return nil
}

// foldersOf are the folders above a path, nearest first, the workspace's files ("") last.
func foldersOf(filePath string) []string {
	var out []string
	for filePath != "" {
		filePath = filePath[:max(strings.LastIndexByte(filePath, '/'), 0)]
		out = append(out, filePath)
	}
	return out
}

// CanonicalFile reports whether filePath is the one spelling of a path in the
// workspace's files: relative, with no empty, "." or ".." segment.
func CanonicalFile(filePath string) bool {
	return filePath != "" && path.Clean(filePath) == filePath && filePath != "." && filePath != ".." &&
		!strings.HasPrefix(filePath, "/") && !strings.HasPrefix(filePath, "../")
}

// FilesAllowed is which of paths subject has relation (CanRead or CanWrite)
// on, in their order: each by a grant on itself or on a folder above it. The
// folders are asked about first, so the files of a granted folder cost nothing.
// "" stands for all the files; any other path that is not canonical is never
// allowed, since the folders it names are not the ones it lies in.
func FilesAllowed(ctx context.Context, b BatchChecker, subject, relation, workspaceID string, paths []string) ([]string, error) {
	paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return p != "" && !CanonicalFile(p) })
	held := map[string]bool{}
	ask := func(candidates []string) error {
		var fresh []string
		var items []CheckItem
		for _, p := range candidates {
			if _, asked := held[p]; asked {
				continue
			}
			held[p] = false
			fresh = append(fresh, p)
			items = append(items, CheckItem{Subject: subject, Relation: relation, ObjectType: TypeFile, ObjectID: FileObjectID(workspaceID, p)})
		}
		if len(items) == 0 {
			return nil
		}
		answers, err := b.BatchCheck(ctx, items)
		if err != nil {
			return err
		}
		for i, p := range fresh {
			held[p] = answers[i]
		}
		return nil
	}
	under := func(p string) bool {
		for _, f := range foldersOf(p) {
			if held[f] {
				return true
			}
		}
		return false
	}
	var folders, files []string
	for _, p := range paths {
		folders = append(folders, foldersOf(p)...)
	}
	if err := ask(folders); err != nil {
		return nil, err
	}
	for _, p := range paths {
		if !under(p) {
			files = append(files, p)
		}
	}
	if err := ask(files); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if held[p] || under(p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// FileAllowed is FilesAllowed of one path.
func FileAllowed(ctx context.Context, b BatchChecker, subject, relation, workspaceID, filePath string) (bool, error) {
	got, err := FilesAllowed(ctx, b, subject, relation, workspaceID, []string{filePath})
	return len(got) == 1, err
}
