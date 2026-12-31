package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// contextToolset is the toolset that reads and saves the workspace's files.
const contextToolset = "agentarea/context"

const (
	maxToolFiles    = 200
	maxToolFilePath = 1024
	allFilesPath    = "/"
)

func isContextTool(t domain.Tool) bool {
	return t.Type == domain.ToolCode && t.Name == contextToolset
}

func allFiles() *[]domain.ToolFile {
	return &[]domain.ToolFile{{Path: allFilesPath, Access: domain.FileWrite}}
}

// validateToolFiles checks the files code toolsets list: only agentarea/context
// takes them, at least one, each a canonical path listed once. An agent has that
// toolset once: a second one's files would add to the first's unseen.
func validateToolFiles(tools []domain.Tool) error {
	refuse := func(format string, a ...any) error {
		return &domain.InvalidError{Code: domain.CodeInvalidFiles, Detail: fmt.Sprintf(format, a...)}
	}
	toolsets := 0
	for _, t := range tools {
		if isContextTool(t) {
			if toolsets++; toolsets > 1 {
				return refuse("Tool '%s' is listed twice; list all its files in one.", t.Name)
			}
		}
		if t.Type != domain.ToolCode || t.Settings == nil || t.Settings.Files == nil {
			continue
		}
		files := *t.Settings.Files
		switch {
		case t.Name != contextToolset:
			return refuse("Tool '%s' takes no files.", t.Name)
		case len(files) == 0:
			return refuse("Tool '%s' needs at least one file or folder in files; '/' is all of them.", t.Name)
		case len(files) > maxToolFiles:
			return refuse("Tool '%s' takes at most %d files and folders; give it a folder that holds them.", t.Name, maxToolFiles)
		}
		seen := map[string]bool{}
		for _, f := range files {
			p := graphPath(f.Path)
			if problem := filePathProblem(f.Path, p); problem != "" {
				return refuse("files of '%s': '%s' %s", t.Name, f.Path, problem)
			}
			if f.Access != domain.FileRead && f.Access != domain.FileWrite {
				return refuse("files of '%s': access to '%s' must be read or write, not '%s'.", t.Name, f.Path, f.Access)
			}
			if seen[p] {
				return refuse("files of '%s': '%s' is listed twice.", t.Name, f.Path)
			}
			seen[p] = true
		}
	}
	return nil
}

func filePathProblem(given, p string) string {
	switch {
	case given == allFilesPath:
		return ""
	case !authz.CanonicalFile(p) || strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' }):
		return "is not a path in the workspace's files, such as context/product.md or prices/."
	case len(p) > maxToolFilePath:
		return fmt.Sprintf("is longer than %d bytes.", maxToolFilePath)
	case sandboxapi.IsReservedPath(p):
		return "is not among the workspace's files."
	}
	return ""
}

// graphPath is a listed path as the graph knows it: a folder's trailing slash
// is for the reader, and "/" is all the files.
func graphPath(p string) string { return strings.TrimSuffix(p, "/") }

// fileGrants are the files tools give an agent, by path: to save only when it
// has the tool that saves, and none when every file tool is off.
func fileGrants(tools []domain.Tool) []authz.FileGrant {
	var out []authz.FileGrant
	seen := map[authz.FileGrant]bool{}
	for _, t := range tools {
		if !isContextTool(t) {
			continue
		}
		files := allFiles()
		if t.Settings != nil && t.Settings.Files != nil {
			files = t.Settings.Files
		}
		on := func(method string) bool {
			return t.Settings == nil || t.Settings.DisabledMethods == nil || !slices.Contains(*t.Settings.DisabledMethods, method)
		}
		saves := on("save_org_files")
		if !saves && !on("list_org_files") && !on("read_org_file") {
			continue
		}
		for _, f := range *files {
			g := authz.FileGrant{Path: graphPath(f.Path), Write: saves && f.Access == domain.FileWrite}
			if !seen[g] {
				seen[g] = true
				out = append(out, g)
			}
		}
	}
	return out
}

// newGrants are the grants of now that before lacks.
func newGrants(now, before []authz.FileGrant) []authz.FileGrant {
	had := make(map[authz.FileGrant]bool, len(before))
	for _, g := range before {
		had[g] = true
	}
	var out []authz.FileGrant
	for _, g := range now {
		if !had[g] {
			out = append(out, g)
		}
	}
	return out
}

// keepToolFiles puts on edited the files previous lists where edited says
// nothing of them: a client that does not know the setting, or a bundle that
// leaves it out, never opens the rest of the workspace by not naming it.
func keepToolFiles(edited, previous []domain.Tool) {
	var files *[]domain.ToolFile
	for _, t := range previous {
		if isContextTool(t) && t.Settings != nil && t.Settings.Files != nil {
			files = t.Settings.Files
		}
	}
	if files == nil {
		return
	}
	for i, t := range edited {
		if isContextTool(t) && (t.Settings == nil || t.Settings.Files == nil) {
			edited[i] = withFiles(t, files)
		}
	}
}

func withFiles(t domain.Tool, files *[]domain.ToolFile) domain.Tool {
	st := domain.Settings{}
	if t.Settings != nil {
		st = *t.Settings
	}
	st.Files = files
	t.Settings = nil
	if st != (domain.Settings{}) {
		t.Settings = &st
	}
	return t
}

// foldAllFiles stores the choice of every file one way, as no list: saying so
// outright and never choosing are the same agent.
func foldAllFiles(tools []domain.Tool) {
	for i, t := range tools {
		if isContextTool(t) && t.Settings != nil && t.Settings.Files != nil && slices.Equal(*t.Settings.Files, *allFiles()) {
			tools[i] = withFiles(t, nil)
		}
	}
}

// requireFiles refuses files newly given to an agent that the caller may not
// reach themselves: a right only someone who holds it may pass on, as with a
// connection or a delegate. A person who reads the workspace reads and saves
// every file of it; an agent holds what it was granted.
func (s *Service) requireFiles(ctx context.Context, c authn.Caller, tools, previous []domain.Tool) error {
	grants := newGrants(fileGrants(tools), fileGrants(previous))
	if len(grants) == 0 {
		return nil
	}
	refuse := func(g authz.FileGrant) error {
		verb := "read"
		if g.Write {
			verb = "change"
		}
		if g.Path == "" {
			return &PermissionError{Msg: fmt.Sprintf("You may not give an agent all the workspace's files: you cannot %s them all yourself. "+
				"List the ones it needs in files of '%s'.", verb, contextToolset)}
		}
		return &PermissionError{Msg: fmt.Sprintf("You may not give an agent '%s': you cannot %s it yourself.", g.Path, verb)}
	}
	if !c.ActsAsAgent() {
		ok, err := s.d.Graph.Check(ctx, c.GraphSubject(), authz.CanRead, authz.TypeProject, authz.RootProjectID(c.Workspace.ID()))
		if err != nil {
			return err
		}
		if !ok {
			return refuse(grants[0])
		}
		return nil
	}
	for _, write := range []bool{false, true} {
		relation, paths := authz.CanRead, []string{}
		if write {
			relation = authz.CanWrite
		}
		for _, g := range grants {
			if g.Write == write {
				paths = append(paths, g.Path)
			}
		}
		allowed, err := authz.FilesAllowed(ctx, s.d.Graph, c.GraphSubject(), relation, c.Workspace.ID(), paths)
		if err != nil {
			return err
		}
		held := map[string]bool{}
		for _, p := range allowed {
			held[p] = true
		}
		for _, p := range paths {
			if !held[p] {
				return refuse(authz.FileGrant{Path: p, Write: write})
			}
		}
	}
	return nil
}

// syncFiles lets agentID reach exactly the files tools give it.
func (s *Service) syncFiles(ctx context.Context, workspaceID, agentID string, tools []domain.Tool) error {
	return authz.SyncAgentFiles(ctx, s.d.Graph, workspaceID, agentID, fileGrants(tools))
}

// auditFiles records which files an agent was given and which it lost; none
// when neither changed.
func (s *Service) auditFiles(ctx context.Context, sess db.Session, c authn.Caller, agentID string, tools, previous []domain.Tool) {
	now, before := fileGrants(tools), fileGrants(previous)
	given, taken := newGrants(now, before), newGrants(before, now)
	if len(given) == 0 && len(taken) == 0 {
		return
	}
	named := func(grants []authz.FileGrant) []map[string]any {
		out := make([]map[string]any, len(grants))
		for i, g := range grants {
			access := domain.FileRead
			if g.Write {
				access = domain.FileWrite
			}
			out[i] = map[string]any{"path": "/" + g.Path, "access": access}
		}
		return out
	}
	s.auditWith(ctx, sess, c, "agent.files", "agent", agentID, map[string]any{"granted": named(given), "withdrawn": named(taken)})
}

// AgentFilesMigration is the graph migration 20261231_1200_agent_files: an
// agent whose tools read the workspace's files is granted the files they give
// it, which each read and save asks the graph from this release on. Before it
// the tool alone reached every file, so an agent that lists none is granted all
// of them. Running it again writes nothing new, and with no such agent the
// graph is not opened.
func AgentFilesMigration(st DelegateStore, log *slog.Logger) authz.GraphMigration {
	return authz.GraphMigration{
		ID:          "20261231_1200_agent_files",
		Description: "agents may reach the workspace files their tools give them",
		Apply: func(ctx context.Context, q db.Querier, graph authz.GraphProvider) error {
			agents, err := st.AllForGraph(ctx, q)
			if err != nil {
				return err
			}
			var grants []authz.Tuple
			for _, a := range agents {
				for _, g := range fileGrants(toolsFromColumn(a.Tools)) {
					grants = append(grants, authz.FileTuple(a.WorkspaceID, a.ID, g))
				}
			}
			if len(grants) == 0 {
				return nil
			}
			g, err := graph(ctx)
			if err != nil {
				return err
			}
			written := 0
			for _, t := range grants {
				changed, err := authz.WriteIdempotent(ctx, g, t)
				if err != nil {
					return err
				}
				if changed {
					written++
				}
			}
			log.InfoContext(ctx, "Agents may reach the files their tools give them", "grants", len(grants), "written", written)
			return nil
		},
	}
}
