package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpserver"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/toolname"
)

// FolderApps are the MCP apps c reaches, served at a folder link's address
// the way a client's endpoint serves its members: each app's tools under its
// namespace, its view as a resource. A caller who may call only an app's
// read-only tools is listed only those, and refused the others.
func (s *Service) FolderApps(ctx context.Context, c authn.Caller) (mcpserver.Apps, error) {
	instances, err := s.AllInstances(ctx, c)
	if err != nil {
		return nil, err
	}
	reach, err := s.Reach(ctx, c, instances, nil)
	if err != nil {
		return nil, err
	}
	a := &folderApps{clientBackend: clientBackend{s: s, c: c}, readOnly: map[*member]bool{}}
	for _, inst := range instances {
		readOnly, ok := reach[inst.ID]
		if !ok || !inst.Verified() || inst.Transport == domain.TransportBundle {
			continue
		}
		m := &member{inst: inst, ns: toolname.AggregateNamespace(nil, inst.ID, inst.Name)}
		if readOnly {
			m.allowed = []string{}
			for _, t := range storedTools(inst.Tools) {
				if domain.ToolSafetyHint(t) == "read-only" {
					m.allowed = append(m.allowed, toolName(t))
				}
			}
		}
		if a.discover(ctx, m); !m.carriesApp {
			continue
		}
		a.members = append(a.members, m)
		a.readOnly[m] = readOnly
	}
	return a, nil
}

type folderApps struct {
	clientBackend
	readOnly map[*member]bool
	resolved bool
}

var _ mcpserver.Apps = (*folderApps)(nil)

func (a *folderApps) Tools(ctx context.Context) ([]mcpserver.Tool, error) {
	var out []mcpserver.Tool
	for _, m := range a.members {
		for _, t := range a.appView(ctx, m) {
			if a.readOnly[m] && domain.ToolSafetyHint(t) != "read-only" {
				continue
			}
			tool, err := listedMember(m, t)
			if err != nil {
				return nil, err
			}
			out = append(out, tool)
		}
	}
	return out, nil
}

// Call runs an app's tool as the caller, judged by its policy; an app calls
// its own tools by their raw names.
func (a *folderApps) Call(ctx context.Context, name string, args json.RawMessage) (any, bool, error) {
	m, raw, err := a.lookup(name)
	if m == nil || err != nil {
		return nil, err != nil, err
	}
	if a.readOnly[m] && !readOnlyTool(m.tools, raw) {
		return textResult("Tool call denied: "+raw+": you may call only the read-only tools of "+m.inst.Name, true), true, nil
	}
	if !a.readOnly[m] && !m.inst.PlatformManaged() {
		if err := a.s.Require(ctx, a.c, "use_connection", "mcp_instance", m.inst.ID); err != nil {
			return textResult("Tool call denied: "+err.Error(), true), true, nil
		}
	}
	res, err := a.s.CallInstanceTool(ctx, a.c, m.inst, raw, args)
	return res, true, err
}

// lookup is the app and tool name names, namespaced or raw; none when no
// app has it, a refusal when more than one does.
func (a *folderApps) lookup(name string) (*member, string, error) {
	var owners []*member
	for _, m := range a.members {
		if raw, ok := strings.CutPrefix(name, m.ns+toolname.NSSep); ok && appHas(m, raw) {
			return m, raw, nil
		}
		if appHas(m, name) {
			owners = append(owners, m)
		}
	}
	switch len(owners) {
	case 0:
		return nil, "", nil
	case 1:
		return owners[0], name, nil
	}
	names := make([]string, len(owners))
	for i, m := range owners {
		names[i] = m.ns + toolname.NSSep + name
	}
	return nil, "", &mcpserver.Refusal{Msg: "Tool " + name + " is served by more than one app; call one of " + strings.Join(names, ", ")}
}

func appHas(m *member, raw string) bool {
	for _, t := range m.tools {
		if v := domain.ToolVisibility(t); toolName(t) == raw && (v["model"] || v["app"]) {
			return true
		}
	}
	return false
}

func (a *folderApps) ListResources(ctx context.Context) ([]json.RawMessage, error) {
	a.resolveUpstreams(ctx)
	return a.clientBackend.ListResources(ctx)
}

func (a *folderApps) ReadResource(ctx context.Context, uri string) (json.RawMessage, bool, error) {
	a.resolveUpstreams(ctx)
	return a.clientBackend.ReadResource(ctx, uri)
}

// resolveUpstreams finds each app's address, which only its view needs; an
// app whose address cannot be resolved lists no view, loudly.
func (a *folderApps) resolveUpstreams(ctx context.Context) {
	if a.resolved {
		return
	}
	a.resolved = true
	kept := a.members[:0]
	for _, m := range a.members {
		up, err := a.s.UpstreamFor(ctx, a.c.Workspace, m.inst, nil)
		if err != nil {
			a.s.d.Log.ErrorContext(ctx, "Failed to resolve MCP url for app", "instance_id", m.inst.ID, "error", err)
			continue
		}
		m.up = up
		kept = append(kept, m)
	}
	a.members = kept
}

// readOnlyTool reports whether tools list raw as read-only.
func readOnlyTool(tools []map[string]any, raw string) bool {
	for _, t := range tools {
		if toolName(t) == raw {
			return domain.ToolSafetyHint(t) == "read-only"
		}
	}
	return false
}
