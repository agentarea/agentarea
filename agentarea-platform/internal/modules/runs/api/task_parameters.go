package api

// The task parameters a run reads for itself. A key read anywhere is named here, so TaskAsk can leave exactly these out of what the model is told.
const (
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

	ParamDeliveryAddress  = "delivery_address"
	ParamSession          = "session"
	ParamFollowUpMessage  = "follow_up_message"
	ParamTriggerEvent     = "trigger_event"
	ParamTriggerEventFile = "trigger_event_file"
)

// ReservedTaskParameters are RESERVED_TASK_PARAMETERS, sorted: only the trigger that received an event writes them.
func ReservedTaskParameters() []string {
	return []string{ParamDeliveryAddress, ParamFollowUpMessage, ParamSession, ParamTriggerEvent, ParamTriggerEventFile}
}

// RunReadParameters are the other task parameters a run reads.
func RunReadParameters() []string {
	return []string{
		ParamMCPs, ParamMCP, ParamMCPServers, ParamSkills, ParamFiles, ParamAttachments, ParamModelOverride,
		ParamReasoningEffort, ParamReasoningMaxToken, ParamSuccessCriteria, ParamInteraction, ParamMaxIterations,
		ParamTriggerID, ParamTriggerType, ParamSource,
	}
}
