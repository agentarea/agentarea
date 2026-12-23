package workflows

import (
	"strings"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func (r *agentRun) loadTools(ctx workflow.Context, c ToolCall) error {
	args := parseArgs(c)
	var names []string
	if list, ok := args["tool_names"].([]any); ok {
		for _, n := range list {
			if s, isStr := n.(string); isStr && s != "" {
				names = append(names, s)
			}
		}
	}
	query, _ := args["query"].(string)
	text, matched, unknown := domain.LoadTools(r.cfg.OnDemand, names, query)
	r.toolMessage(c, text)
	r.emit(ctx, domain.EventToolResult, map[string]any{
		"tool_name": domain.ToolLoadTools, "tool_call_id": c.ID, "matched_names": orEmpty(matched),
		"unknown_names": orEmpty(unknown), "iteration": r.iteration,
	})
	return nil
}

// namesNoTool answers a call_tool that says no tool to call.
func (r *agentRun) namesNoTool(ctx workflow.Context, c ToolCall) error {
	r.refuseCall(ctx, c, "Not called: tool_name must be the exact name of a tool on demand.")
	return nil
}

// readyToCall reports a call that has the arguments its tool requires. A tool on demand
// called without them, as one whose parameters were not read is, answers with its
// declaration instead of reaching the connection.
func (r *agentRun) readyToCall(ctx workflow.Context, c ToolCall) bool {
	tool, held := domain.OnDemandTool(&r.cfg, c.Name)
	if !held {
		return true
	}
	missing := domain.MissingArgs(tool, parseArgs(c))
	if len(missing) == 0 {
		return true
	}
	r.refuseCall(ctx, c, "Not called: it needs "+strings.Join(missing, ", ")+".\n\n"+domain.ToolDeclaration(tool))
	return false
}

func (r *agentRun) refuseCall(ctx workflow.Context, c ToolCall, why string) {
	r.announce(ctx, c)
	r.toolMessage(c, why)
	r.emit(ctx, domain.EventToolResult, map[string]any{
		"tool_name": c.Name, "tool_call_id": c.ID, "success": false, "iteration": r.iteration, "error": why,
	})
}
