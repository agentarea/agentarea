package domain

import "errors"

// Project is a workspace's grouping of agents, skills and connections
// (agentarea_projects/domain/models.py). Ids are canonical UUID strings.
type Project struct {
	ID              string
	WorkspaceID     string
	CreatedBy       string
	Name            string
	Description     *string
	Instructions    *string
	ParentProjectID *string
	Skills          []Ref
	Connections     []Ref
	Agents          []Ref
}

// Ref is a linked child the project's workspace can see. Kind is a
// connection's (mcp or openapi). App is set on a connection of one project
// read on its own.
type Ref struct {
	ID   string
	Name string
	Kind string
	App  *AppAccess
}

// What a caller may do with an app (a connection linked to a folder).
const (
	AppNone     = "none"
	AppReadOnly = "read_only"
	AppFull     = "full"
)

// AppAccess is whether an app is shared into the folder, and what the caller
// may do with it: AppNone, AppReadOnly or AppFull.
type AppAccess struct {
	Shared bool
	Access string
}

// ErrCannotManageFolder refuses sharing into a folder its caller reads but does not manage.
var ErrCannotManageFolder = errors.New("folder is not managed by the caller")

// ErrCannotShareApp refuses sharing a connection its caller does not manage,
// or a personal one they did not add.
var ErrCannotShareApp = errors.New("connection may not be shared by the caller")

// ErrAppNotLinked refuses sharing a connection the folder does not link.
var ErrAppNotLinked = errors.New("connection is not linked to the folder")

// Links are the child ids linked to one project, before visibility.
type Links struct {
	Skills      []string
	Connections []string
	Agents      []string
}

// New is ProjectCreate after validation: Name is stripped and non-empty.
type New struct {
	Name            string
	Description     *string
	Instructions    *string
	ParentProjectID *string
}

// Field is a nullable field of a partial update: Set when the key was sent.
type Field struct {
	Set   bool
	Value *string
}

// Patch is ProjectUpdate's exclude_unset dump. Name may be left out but
// never set to null.
type Patch struct {
	Name            *string
	Description     Field
	Instructions    Field
	ParentProjectID Field
}

// Node is a project's name, instructions and parent (get_instructions).
type Node struct {
	Name            string
	Instructions    *string
	ParentProjectID *string
}

// ErrProjectNotFound is the route's HTTPException(404, "Project not found").
var ErrProjectNotFound = errors.New("Project not found")

// ErrNotWritable refuses a change to a folder its caller reads but may not
// change.
var ErrNotWritable = errors.New("folder is not writable by the caller")

// Rights are what the caller may do with a project beyond reading it.
type Rights struct {
	CanWrite  bool
	CanManage bool
}

// NotFoundError is the service's NotFoundError(f"{label} not found").
type NotFoundError struct{ Label string }

func (e *NotFoundError) Error() string { return e.Label + " not found" }

// CycleDetail is the BadRequestError of a parent that would close a cycle.
const CycleDetail = "A project cannot be nested under itself or its own subproject"

// ErrCycle refuses nesting a project under itself or its own subproject.
var ErrCycle = errors.New("project nesting cycle")

// LinkKind names one of a project's link tables.
type LinkKind int

const (
	LinkSkill LinkKind = iota
	// LinkConnection links a connection of either kind (ADR-0071).
	LinkConnection
	LinkAgent
	// LinkMCPInstance is LinkConnection for an MCP server only: the
	// /mcp-instances routes and tool, which refuse an API connection until
	// they go (ADR-0071 stage 3).
	LinkMCPInstance
)

// Label is the child's name in a NotFoundError.
func (k LinkKind) Label() string {
	switch k {
	case LinkSkill:
		return "Skill"
	case LinkConnection:
		return "Connection"
	case LinkMCPInstance:
		return "MCP instance"
	case LinkAgent:
		return "Agent"
	}
	return "Agent"
}

// GraphProject is what the graph records of a project.
type GraphProject struct {
	ID          string
	WorkspaceID string
	CreatedBy   string
	ParentID    *string
}
