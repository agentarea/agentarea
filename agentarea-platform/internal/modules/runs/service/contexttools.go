package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// contextToolset is the workspace's files as a run sees them: the
// organization library and the projects' folders, read directly and written
// by saving a file of the run (ADR-0061).
const contextToolset = domain.ContextToolset

const contextMaxBytes = 5 * 1024 * 1024

// maxSavesPerCall bounds one save_org_files call.
const maxSavesPerCall = 100

type contextTools struct {
	store  blob.Store
	writes sandboxapi.OrgWrites
}

func (s *Service) contextCaller(in ToolCall) ToolCaller {
	b := in.Binding
	if b.Source != "code" || b.Code == nil || b.Code.Namespace != contextToolset {
		return nil
	}
	return contextTools{store: s.d.Blob, writes: s.d.OrgWrites}
}

func (t contextTools) Call(ctx context.Context, inv ToolInvocation) (ToolOutput, error) {
	scoped, err := blob.ForWorkspace(t.store, inv.Principal.WorkspaceID)
	if err != nil {
		return ToolOutput{}, err
	}
	var text string
	switch inv.Binding.Code.Method {
	case "list_org_files":
		prefix, _ := inv.Args["prefix"].(string)
		text = listOrgFiles(ctx, scoped, prefix)
	case "read_org_file":
		path, _ := inv.Args["path"].(string)
		text = readOrgFile(ctx, scoped, path)
	case "save_org_files":
		text = t.saveOrgFiles(ctx, inv)
	default:
		return unknownTool(inv.ToolName), nil
	}
	if strings.HasPrefix(text, "Error") {
		return ToolOutput{Result: text, Error: text, Source: "builtin"}, nil
	}
	return ToolOutput{Success: true, Result: text, Source: "builtin"}, nil
}

func listOrgFiles(ctx context.Context, scoped *blob.Scoped, prefix string) string {
	var paths []string
	for info, err := range scoped.List(ctx, prefix) {
		if err != nil {
			return "Error listing organization files: " + err.Error()
		}
		if sandboxapi.IsReservedPath(info.Key) {
			continue
		}
		paths = append(paths, info.Key)
	}
	if len(paths) == 0 {
		return "No context files found."
	}
	sort.Strings(paths)
	return strings.Join(paths, "\n")
}

func readOrgFile(ctx context.Context, scoped *blob.Scoped, path string) string {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || containsSegment(path, "..") {
		return fmt.Sprintf("Error: path escapes the context store: %q", path)
	}
	if sandboxapi.IsReservedPath(path) {
		return fmt.Sprintf("Error: %s is not in the organization library", path)
	}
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
func (t contextTools) saveOrgFiles(ctx context.Context, inv ToolInvocation) string {
	if t.writes == nil {
		return "Error: this deployment cannot save files to the workspace"
	}
	raw, _ := inv.Args["files"].([]any)
	if len(raw) == 0 {
		return "Error: files must list at least one {from, path}"
	}
	if len(raw) > maxSavesPerCall {
		return fmt.Sprintf("Error: at most %d files per call", maxSavesPerCall)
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
		return fmt.Sprintf("Error: %d of %d files not saved\n%s", refused, len(raw), out)
	}
	return out
}
