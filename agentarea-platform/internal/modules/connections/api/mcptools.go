package api

import (
	"context"
	"fmt"
	"io"
)

// MCPCall is one tools/call a run makes on an MCP server instance.
type MCPCall struct {
	WorkspaceID string
	UserID      string
	AgentID     string
	TaskID      string
	ToolCallID  string
	// InstanceID is the instance the binding names; a bundle routes to its member.
	InstanceID string
	// Tool is the server's own tool name (not the model-facing one).
	Tool string
	Args map[string]any
	// TaskMetadata is the run's metadata: its end_user_id and app_metadata
	// reach a server that takes caller context.
	TaskMetadata map[string]any
	Progress     func(progress float64, total *float64, message string)
	// Paid keys the payments of a 402 the agent's wallet answers; an empty
	// CallRef leaves a 402 unpaid.
	Paid PaidCall
	// Whole keeps structured content of any size, for a caller that is not an event.
	Whole bool
}

// MCPFile is a file a tool returned: inline (an image, audio, a resource's
// blob, a linked resource read in) as Data, or linked by URL, which Open
// fetches as a stream with the content type the answer gave. Name is the
// server's name for it, empty when it gave none.
type MCPFile struct {
	Name     string
	URI      string
	MimeType string
	Data     []byte
	Open     func(ctx context.Context) (io.ReadCloser, string, error)
}

// MCPResult is the call's outcome; a failed call is Success false, not an error.
type MCPResult struct {
	Success          bool
	Result           string
	Error            string
	ToolName         string
	ServerInstanceID string
	// Meta is the result's _meta (a cost the server reports).
	Meta                     map[string]any
	StructuredContent        any
	StructuredContentDropped bool
	Files                    []MCPFile
	Payments                 []Payment
}

// ServerUnreachableError is a call that never reached the instance's server:
// no connection, or a gateway that answered for it. Nothing ran, so the call
// may be made again once the server answers.
type ServerUnreachableError struct {
	Server string
	// NoCapacity: there is no room to start it until another server stops.
	NoCapacity bool
	Err        error
}

func (e *ServerUnreachableError) Error() string {
	return fmt.Sprintf("MCP server '%s' is unreachable: %v", e.Server, e.Err)
}
func (e *ServerUnreachableError) Unwrap() error { return e.Err }

// MCPTools runs tool calls on MCP server instances (execute_tool). The
// instance's endpoint, credentials and context signing are resolved per call.
type MCPTools interface {
	Call(ctx context.Context, call MCPCall) (MCPResult, error)
	// ReleaseTask stops the servers that ran for one task alone
	// (json_spec.per_task), once it ended.
	ReleaseTask(ctx context.Context, workspaceID, taskID string) error
}
