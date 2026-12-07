package service

import (
	"context"
	"fmt"
	"sort"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// mcpToolConfig is the config of an MCP tool source: a server of this workspace the caller may
// use, and one of its tools that only reads, with arguments its input schema takes. A poller
// calls it every interval, so a tool that may change something is refused.
func (s *Service) mcpToolConfig(ctx context.Context, c authn.Caller, n NewSource) (map[string]any, error) {
	id, inst, err := s.mcpSourceInstance(ctx, c, n)
	if err != nil {
		return nil, err
	}
	args, err := parseArguments(n.Config["arguments"])
	if err != nil {
		return nil, err
	}
	if err := checkToolSource(inst.Tools, n.Config["tool"], args); err != nil {
		return nil, err
	}
	if err := checkIDOrder(n.Config["id_order"]); err != nil {
		return nil, err
	}
	return mcpSourceConfig(n, id, args)
}

func checkIDOrder(order string) error {
	if order != "" && order != domain.MCPToolIDsIncrease {
		return domain.Refused(fmt.Sprintf("id_order is %s; it is %s, or empty to compare with the last answer",
			domain.PyRepr(order), domain.PyRepr(domain.MCPToolIDsIncrease)))
	}
	return nil
}

func checkToolSource(tools []any, name string, args map[string]any) error {
	offered := map[string]map[string]any{}
	for _, t := range tools {
		if m, ok := t.(map[string]any); ok {
			if n, isText := m["name"].(string); isText {
				offered[n] = m
			}
		}
	}
	tool, ok := offered[name]
	if !ok {
		names := make([]string, 0, len(offered))
		for n := range offered {
			names = append(names, n)
		}
		sort.Strings(names)
		if len(names) == 0 {
			return domain.Refused("This MCP server lists no tools; verify it again")
		}
		return domain.Refused(fmt.Sprintf("The MCP server has no tool %s; it offers %s", domain.PyRepr(name), pyList(names)))
	}
	ann, _ := tool["annotations"].(map[string]any)
	if ann["readOnlyHint"] != true || ann["destructiveHint"] == true {
		return domain.Refused(fmt.Sprintf("%s does not say it only reads (readOnlyHint); a source calls its tool "+
			"every interval, so it takes read-only tools only", domain.PyRepr(name)))
	}
	if schema, isMap := tool["inputSchema"].(map[string]any); isMap {
		if where, msg, bad := schemaProblem(schema, args); bad {
			prefix := ""
			if where != "" {
				prefix = where + ": "
			}
			return domain.Refused(fmt.Sprintf("arguments for %s: %s%s", domain.PyRepr(name), prefix, msg))
		}
	}
	return nil
}
