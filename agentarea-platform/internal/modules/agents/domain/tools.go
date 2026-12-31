package domain

// Tool types of ToolConfig's discriminated union. A task is a saved task, named by its
// settings' TaskDefinitionID. A connection of either kind
// is one type named by the connection's id; the run reads the kind from the
// connection (ADR-0071).
const (
	ToolCode       = "code"
	ToolConnection = "connection"
	ToolAgent      = "agent"
	ToolTask       = "task"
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

// What an agent may do with a file or folder agentarea/context lists: FileWrite reads as well.
const (
	FileRead  = "read"
	FileWrite = "write"
)

// ToolFile is a file or a folder of the workspace's files agentarea/context
// gives the agent; "/" is all of them.
type ToolFile struct{ Path, Access string }

// Settings is every tool type's settings; a type reads and renders only its own.
type Settings struct {
	RequiresUserConfirmation *bool
	DisabledMethods          *[]string
	ImageModelID             *string
	VideoModelID             *string
	Models                   *[]ToolModel
	// Files are what agentarea/context may reach; nil is all the workspace's files.
	Files               *[]ToolFile
	Allowed             *[]ToolPermission
	DescriptionOverride *string
	// AgentID is the agent a delegate hands work to; of a task, the agent the saved task
	// runs, filled in when the tool is saved.
	AgentID          *string
	TaskDefinitionID *string
	A2AURL           *string
	AuthSecretName   *string
	LoadMode         *string
}

// Tool is one ToolConfig. Settings is nil when the config carries none.
type Tool struct {
	Type     string
	Name     string
	Settings *Settings
}

// ToolTypes lists the union's tags in declaration order.
func ToolTypes() []string { return []string{ToolCode, ToolConnection, ToolAgent, ToolTask} }
