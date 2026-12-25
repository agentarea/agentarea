package api

import "fmt"

// The task parameters a run reads for itself. A key read anywhere is named here, so TaskAsk can leave exactly these out of what the model is told.
const (
	// ParamConnections selects connections of either kind for one run (ADR-0071);
	// ParamMCPs, ParamMCP and ParamMCPServers are its older names, still read.
	ParamConnections       = "connections"
	ParamMCPs              = "mcps"
	ParamMCP               = "mcp"
	ParamMCPServers        = "mcp_servers"
	ParamSkills            = "skills"
	ParamFiles             = "files"
	ParamAttachments       = "attachments"
	ParamModelOverride     = "model_override"
	ParamReasoningEffort   = "reasoning_effort"
	ParamReasoningMaxToken = "reasoning_max_tokens"
	ParamSuccessCriteria   = "success_criteria"
	ParamInteraction       = "interaction"
	ParamMaxIterations     = "max_iterations"
	ParamTriggerID         = "trigger_id"
	ParamTriggerType       = "trigger_type"
	ParamSource            = "source"

	ParamDeliveryAddress = "delivery_address"
	ParamSession         = "session"
	ParamFollowUpMessage = "follow_up_message"
	// ParamMessageContext is told to the agent with the task's first message, ParamFollowUpContext
	// with the follow-up; neither is part of what the person wrote.
	ParamMessageContext   = "message_context"
	ParamFollowUpContext  = "follow_up_context"
	ParamTriggerEvent     = "trigger_event"
	ParamTriggerEventFile = "trigger_event_file"
)

// ReservedTaskParameters are RESERVED_TASK_PARAMETERS, sorted: only the trigger that received an event writes them.
func ReservedTaskParameters() []string {
	return []string{ParamDeliveryAddress, ParamFollowUpContext, ParamFollowUpMessage, ParamMessageContext, ParamSession,
		ParamTriggerEvent, ParamTriggerEventFile}
}

// RunReadParameters are the other task parameters a run reads.
func RunReadParameters() []string {
	return []string{
		ParamConnections, ParamMCPs, ParamMCP, ParamMCPServers, ParamSkills, ParamFiles, ParamAttachments, ParamModelOverride,
		ParamReasoningEffort, ParamReasoningMaxToken, ParamSuccessCriteria, ParamInteraction, ParamMaxIterations,
		ParamTriggerID, ParamTriggerType, ParamSource,
	}
}

// ConnectionParams are the keys a run's selected connections are read from, in
// order: the first one present is the selection.
func ConnectionParams() []string {
	return []string{ParamConnections, ParamMCPs, ParamMCP, ParamMCPServers}
}

// allowedToolsKey narrows a selected connection to the tools (MCP) or operations (API) it lists.
const allowedToolsKey = "allowed_tools"

// refID is the id a selected resource is named by: the item itself, or its id under one of the
// names an object may give it.
func refID(item any) any {
	if m, ok := item.(map[string]any); ok {
		for _, k := range []string{"id", "instance_id", "skill_id"} {
			if v, ok := m[k]; ok && v != nil && v != "" {
				return v
			}
		}
	}
	return item
}

func selectedConnections(params map[string]any) []any {
	for _, k := range ConnectionParams() {
		if v := params[k]; v != nil {
			list, _ := v.([]any)
			return list
		}
	}
	return nil
}

// AllowedToolsOf is what an item of a task's connections narrows its connection to;
// listed is false when it leaves the connection whole. A list that
// cannot be read is listed and empty, which the run refuses.
func AllowedToolsOf(item any) (tools []string, listed bool) {
	m, ok := item.(map[string]any)
	if !ok || m[allowedToolsKey] == nil {
		return nil, false
	}
	list, _ := m[allowedToolsKey].([]any)
	tools = make([]string, 0, len(list))
	for _, v := range list {
		name, ok := v.(string)
		if !ok || name == "" {
			return []string{}, true
		}
		tools = append(tools, name)
	}
	return tools, true
}

// ConnectionTools are the tools a task's parameters narrow its connections to, by connection id;
// nil when they narrow none. Of a connection listed twice the first item counts, as for its id.
func ConnectionTools(params map[string]any) map[string][]string {
	var out map[string][]string
	seen := map[string]bool{}
	for _, item := range selectedConnections(params) {
		id := fmt.Sprint(refID(item))
		if seen[id] {
			continue
		}
		seen[id] = true
		if tools, listed := AllowedToolsOf(item); listed {
			if out == nil {
				out = map[string][]string{}
			}
			out[id] = tools
		}
	}
	return out
}

// ConnectionToolsProblem is why a task's parameters cannot narrow its connections, "" when they can.
func ConnectionToolsProblem(params map[string]any) string {
	for _, item := range selectedConnections(params) {
		if tools, listed := AllowedToolsOf(item); listed && len(tools) == 0 {
			return fmt.Sprintf("connections: allowed_tools of %v must list at least one tool or operation by name; leave it out to allow all of them", refID(item))
		}
	}
	return ""
}

// Metadata of a task an app starts for one of its end users: who that is, the
// app's own data, and which of the person's connected accounts to work through.
const (
	MetaEndUserID          = "end_user_id"
	MetaAppMetadata        = "app_metadata"
	MetaConnectionAccounts = "connection_accounts"
)

// EndUserMetadata are the keys every task made for the same end user carries: a
// subtask takes them over from its parent.
func EndUserMetadata() []string {
	return []string{MetaEndUserID, MetaAppMetadata, MetaConnectionAccounts}
}
