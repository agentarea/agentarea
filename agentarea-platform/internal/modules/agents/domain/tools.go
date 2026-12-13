package domain

// Tool types of ToolConfig's discriminated union. A connection of either kind
// is one type named by the connection's id; the run reads the kind from the
// connection (ADR-0071).
const (
	ToolCode       = "code"
	ToolConnection = "connection"
	ToolAgent      = "agent"
)

// ToolPermission is one tool of a connection an agent may call.
type ToolPermission struct {
	ToolName                 string
	RequiresUserConfirmation *bool
}

// ToolModel is a model a code toolset may call (agentarea/llm) and the
// reasoning and output budget it calls it with unless a call says otherwise.
type ToolModel struct {
	ModelID            string
	ReasoningEffort    *string
	ReasoningMaxTokens *int
	MaxTokens          *int
}

// Settings is every tool type's settings; a type reads and renders only its own.
type Settings struct {
	RequiresUserConfirmation *bool
	DisabledMethods          *[]string
	ImageModelID             *string
	VideoModelID             *string
	Models                   *[]ToolModel
	Allowed                  *[]ToolPermission
	DescriptionOverride      *string
	AgentID                  *string
	A2AURL                   *string
	AuthSecretName           *string
	LoadMode                 *string
}

// Tool is one ToolConfig. Settings is nil when the config carries none.
type Tool struct {
	Type     string
	Name     string
	Settings *Settings
	// Kind is the connection kind a request named a connection entry by
	// ("mcp" or "openapi" from the API's per-kind tool types, "" for a
	// connection entry): a name binds to a connection of that kind only. It
	// is never stored or rendered.
	Kind string
}

// ToolTypes lists the union's tags in declaration order.
func ToolTypes() []string { return []string{ToolCode, ToolConnection, ToolAgent} }
