package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// contextToolset is the workspace's files as a run sees them: the
// organization library and the projects' folders, read directly and written
// by saving a file of the run (ADR-0089). The graph is asked about every
// file: the agent reaches the ones granted to it and no other (ADR-0066).
const contextToolset = domain.ContextToolset

const contextMaxBytes = 5 * 1024 * 1024

// maxSavesPerCall bounds one save_org_files call.
const maxSavesPerCall = 100

type contextTools struct {
	store  blob.Store
	writes sandboxapi.OrgWrites
	graph  authz.BatchChecker
}

func (s *Service) contextCaller(in ToolCall) ToolCaller {
	b := in.Binding
	if b.Source != "code" || b.Code == nil || b.Code.Namespace != contextToolset {
		return nil
	}
	return contextTools{store: s.d.Blob, writes: s.d.OrgWrites, graph: s.d.Graph}
}

func (t contextTools) Call(ctx context.Context, inv ToolInvocation) (ToolOutput, error) {
	scoped, err := blob.ForWorkspace(t.store, inv.Principal.WorkspaceID)
	if err != nil {
		return ToolOutput{}, err
	}
	if t.graph == nil || inv.Principal.AgentID == "" {
		return ToolOutput{}, errors.New("agentarea/context needs the authorization graph and the run's agent")
	}
	var text string
	switch inv.Binding.Code.Method {
	case "list_org_files":
		prefix, _ := inv.Args["prefix"].(string)
		text, err = t.listOrgFiles(ctx, scoped, inv.Principal, prefix)
	case "read_org_file":
		path, _ := inv.Args["path"].(string)
		text, err = t.readOrgFile(ctx, scoped, inv.Principal, path)
	case "save_org_files":
		text, err = t.saveOrgFiles(ctx, inv)
	default:
		return unknownTool(inv.ToolName), nil
	}
	if err != nil {
		return ToolOutput{}, err
	}
	if strings.HasPrefix(text, "Error") {
		return ToolOutput{Result: text, Error: text, Source: "builtin"}, nil
	}
	return ToolOutput{Success: true, Result: text, Source: "builtin"}, nil
}

const (
	noOrgFiles    = "No files found among the ones this agent may read."
	noOrgFileHint = "A person chooses the files an agent reaches in its settings."
)

// allowed is which of paths the run's agent may read, or save at (relation).
func (t contextTools) allowed(ctx context.Context, p Principal, relation string, paths []string) ([]string, error) {
	return authz.FilesAllowed(ctx, t.graph, authz.AgentSubject(p.AgentID), relation, p.WorkspaceID, paths)
}

func (t contextTools) listOrgFiles(ctx context.Context, scoped *blob.Scoped, p Principal, prefix string) (string, error) {
	var paths []string
	for info, err := range scoped.List(ctx, prefix) {
		if err != nil {
			return "Error listing organization files: " + err.Error(), nil
		}
		if sandboxapi.IsReservedPath(info.Key) {
			continue
		}
		paths = append(paths, info.Key)
	}
	paths, err := t.allowed(ctx, p, authz.CanRead, paths)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return noOrgFiles, nil
	}
	sort.Strings(paths)
	return strings.Join(paths, "\n"), nil
}

func (t contextTools) readOrgFile(ctx context.Context, scoped *blob.Scoped, p Principal, path string) (string, error) {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || containsSegment(path, "..") {
		return fmt.Sprintf("Error: path escapes the context store: %q", path), nil
	}
	if sandboxapi.IsReservedPath(path) {
		return fmt.Sprintf("Error: %s is not in the organization library", path), nil
	}
	if !authz.CanonicalFile(path) {
		return fmt.Sprintf("Error: %q is not a path as list_org_files returns it", path), nil
	}
	may, err := t.allowed(ctx, p, authz.CanRead, []string{path})
	if err != nil {
		return "", err
	}
	if len(may) == 0 {
		return fmt.Sprintf("Error: this agent may not read %s. %s", path, noOrgFileHint), nil
	}
	return getOrgFile(ctx, scoped, path), nil
}

func getOrgFile(ctx context.Context, scoped *blob.Scoped, path string) string {
	rc, _, err := scoped.Get(ctx, path)
	if errors.Is(err, blob.ErrNotFound) {
		return fmt.Sprintf("Error: organization file %s does not exist", path)
	}
	if err != nil {
		return "Error reading organization file: " + err.Error()
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, contextMaxBytes+1))
	if err != nil {
		return "Error reading organization file: " + err.Error()
	}
	if len(data) > contextMaxBytes {
		return fmt.Sprintf("Error: organization file %s is larger than %d bytes", path, contextMaxBytes)
	}
	if !utf8.Valid(data) {
		return fmt.Sprintf("Error: organization file %s is not UTF-8 text", path)
	}
	return string(data)
}

func containsSegment(path, seg string) bool {
	for _, s := range strings.Split(path, "/") {
		if s == seg {
			return true
		}
	}
	return false
}

// saveOrgFiles is save_org_files: each file of the run saved at its path in
// the workspace's files, one line per file; any refused line makes the
// whole answer an error so the model reads it, the others still saved.
func (t contextTools) saveOrgFiles(ctx context.Context, inv ToolInvocation) (string, error) {
	if t.writes == nil {
		return "Error: this deployment cannot save files to the workspace", nil
	}
	raw, _ := inv.Args["files"].([]any)
	if len(raw) == 0 {
		return "Error: files must list at least one {from, path}", nil
	}
	if len(raw) > maxSavesPerCall {
		return fmt.Sprintf("Error: at most %d files per call", maxSavesPerCall), nil
	}
	paths := make([]string, 0, len(raw))
	for _, r := range raw {
		f, _ := r.(map[string]any)
		if path, _ := f["path"].(string); path != "" {
			paths = append(paths, path)
		}
	}
	may, err := t.allowed(ctx, inv.Principal, authz.CanWrite, paths)
	if err != nil {
		return "", err
	}
	agent, task := inv.Principal.AgentID, inv.TaskID
	actor := sandboxapi.Actor{UserID: inv.Principal.UserID, ActorType: "agent", AgentID: &agent, TaskID: &task}
	lines := make([]string, 0, len(raw))
	refused := 0
	for i, r := range raw {
		f, _ := r.(map[string]any)
		from, _ := f["from"].(string)
		path, _ := f["path"].(string)
		base, _ := f["base_version"].(string)
		reason, _ := f["reason"].(string)
		if from == "" || path == "" {
			refused++
			lines = append(lines, fmt.Sprintf("file %d: refused: from and path are required", i+1))
			continue
		}
		if !slices.Contains(may, path) {
			refused++
			lines = append(lines, path+": refused: this agent may not save here. "+noOrgFileHint)
			continue
		}
		saved, err := t.writes.SaveFromTask(ctx, inv.Principal.WorkspaceID, actor, sandboxapi.SaveFromTask{
			TaskID: filesTask(inv), From: inWorkspace(from), Path: path, BaseVersion: base, Reason: strings.TrimSpace(reason),
		})
		switch {
		case errors.Is(err, sandboxapi.ErrFileNotFound):
			refused++
			lines = append(lines, fmt.Sprintf("%s: refused: the run has no file %s", path, from))
		case err != nil:
			refused++
			lines = append(lines, fmt.Sprintf("%s: refused: %s", path, err.Error()))
		default:
			lines = append(lines, fmt.Sprintf("%s: %s, version %s, %d bytes", saved.Path, saved.Action, saved.Version, saved.Size))
		}
	}
	out := strings.Join(lines, "\n")
	if refused > 0 {
		return fmt.Sprintf("Error: %d of %d files not saved\n%s", refused, len(raw), out), nil
	}
	return out, nil
}
