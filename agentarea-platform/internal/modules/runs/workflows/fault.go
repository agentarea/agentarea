package workflows

import modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"

// Whose failure a failed task is, so the app it serves can tell an outage of the platform
// from something its workspace has to change and from an agent that gave up.
const (
	FaultPlatform  = "platform"
	FaultWorkspace = "workspace"
	FaultAgent     = "agent"
)

// faultOfError is whose failure the error that ended the run is.
func (r *agentRun) faultOfError(err error) string {
	if code, _, ok := governanceDenial(err); ok {
		if code == "billing_unavailable" || code == "billing_error" || code == "account_unresolved" {
			return FaultPlatform
		}
		return FaultWorkspace
	}
	if cause, _ := llmFailure(err)["cause"].(string); cause != "" {
		return r.faultOfModelCause(cause)
	}
	switch appErrorType(err) {
	case ErrRunInputExceedsWindow, ErrSpendCapReached, errSpendCapRefused, ErrBudgetExceeded, ErrTokenBudgetExceeded, ErrToolCallLimitExceeded, runnerUnboundType:
		return FaultWorkspace
	case ErrUnfinishedReply, ErrLoopDetected:
		return FaultAgent
	}
	return FaultPlatform
}

// faultOfModelCause is whose a classified model-call failure is: a provider refusing the
// platform's own account is the platform's, the workspace's own provider is the workspace's.
func (r *agentRun) faultOfModelCause(cause string) string {
	switch cause {
	case "pricing_unavailable", "usage_unavailable", "credentials_undecryptable":
		return FaultPlatform
	case "context_window_exceeded", "provider_content_policy", "policy_incomplete":
		return FaultWorkspace
	}
	if r.cfg.Model.ManagedBy == modelsapi.ManagedByPlatform {
		return FaultPlatform
	}
	return FaultWorkspace
}

// faultOfReason is whose a run that stopped without an error is, by its failure reason.
func faultOfReason(reason string) string {
	switch reason {
	case "", "cancelled":
		return ""
	case ReasonIteration, ReasonBudget, ReasonTokens, ReasonToolCalls, ReasonMonthlyCap, ReasonLLMRunCap,
		"capability_unavailable", "unmet_prerequisite", "input_timeout", "blocked":
		return FaultWorkspace
	}
	return FaultAgent
}
