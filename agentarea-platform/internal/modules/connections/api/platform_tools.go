package api

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
)

// ErrNotFound: the workspace has no such connection, instance or spec.
var ErrNotFound = errors.New("not found")

// CatalogConnection is one of the caller's connections made from a catalog item.
type CatalogConnection struct {
	ID, Kind, Name string
}

// CatalogConnections lists the caller's connections made from catalog items.
type CatalogConnections interface {
	// CatalogConnections is readable_catalog_connections: per item id, the
	// connections the graph lets the caller read, oldest first.
	CatalogConnections(ctx context.Context, c authn.Caller, itemIDs []string) (map[string][]CatalogConnection, error)
}

// ConnectAction is a link a person must open before the connection can be used.
type ConnectAction struct {
	URL, Message string
	// ExistingConnections are the caller's other connections from the same
	// catalog item; nil when there are none.
	ExistingConnections []CatalogConnection
}

// MCPSpec is an MCP server spec as mcp_servers_get_spec returns it.
type MCPSpec struct {
	ID, Name, Description, Version string
	Tags                           []any
	IsPublic                       bool
	RemoteURL, DockerImageURL      *string
	Status                         string
	EnvSchema                      []any
	RegistryURL                    *string
}

// SpecListing is list_specs' filters; nil is no filter.
type SpecListing struct {
	IsPublic      *bool
	Tag, Search   *string
	Limit, Offset int
}

// PlatformMCPServers is what the platform mcp_servers toolset calls: the MCP
// server specs, which are catalog entries, not connections (ADR-0071). Each
// method checks
// what the tool's authorization marker demands (the REST route's relation);
// documents are checked with the REST bodies' rules. A refusal is an error
// whose text the toolset reports.
type PlatformMCPServers interface {
	// GetSpec returns ErrNotFound for an unknown spec; a tenant spec needs
	// read on it, catalog data does not.
	GetSpec(ctx context.Context, c authn.Caller, specID string) (MCPSpec, error)
	// CreateSpec takes an MCPServerCreate document; the caller owns the spec.
	CreateSpec(ctx context.Context, c authn.Caller, doc json.RawMessage) (MCPSpec, error)
	// UpdateSpec takes an MCPServerUpdate document; ErrNotFound for a spec
	// the workspace does not have.
	UpdateSpec(ctx context.Context, c authn.Caller, specID string, doc json.RawMessage) (MCPSpec, error)
	// DeleteSpec is false when there was no such spec.
	DeleteSpec(ctx context.Context, c authn.Caller, specID string) (bool, error)
	// ListSpecs is a page of the readable workspace specs then the catalog, and the total.
	ListSpecs(ctx context.Context, c authn.Caller, q SpecListing) ([]MCPSpec, int, error)
}

// PlatformConnectionTools is what the platform connections toolset calls
// (ADR-0071): a connection of either kind, each one the JSON object the
// /connections API answers with. doc is a /connections create or patch body;
// kind "" lists both kinds. List is one page and the total.
type PlatformConnectionTools interface {
	List(ctx context.Context, c authn.Caller, kind string, limit, offset int) ([]json.RawMessage, int, error)
	Get(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error)
	Create(ctx context.Context, c authn.Caller, doc json.RawMessage) (json.RawMessage, error)
	Update(ctx context.Context, c authn.Caller, id string, doc json.RawMessage) (json.RawMessage, error)
	Delete(ctx context.Context, c authn.Caller, id string) error
	// DiscoverTools reads the connection's tools again and answers as
	// POST /connections/{id}/discover-tools does; an MCP server waiting on a
	// sign-in or a key also carries ActionRequired.
	DiscoverTools(ctx context.Context, c authn.Caller, id string) (json.RawMessage, *ConnectAction, error)
}

// AppPublish are an apps_publish call's arguments: every file of the app by
// its name; an empty AppID makes a new app.
type AppPublish struct {
	AppID string            `json:"app_id"`
	Files map[string]string `json:"files"`
	Note  string            `json:"note"`
	Slug  string            `json:"slug"`
}

// PublishedApp is an app whose Version is live, and the page it opens on.
type PublishedApp struct {
	ID, Name, URL string
	Version       int
}

// PlatformApps is what the platform apps toolset calls: apps built from
// files. The caller must be able to edit the app it reads or changes.
type PlatformApps interface {
	// Guide says how an app's files are written.
	Guide() string
	Publish(ctx context.Context, c authn.Caller, in AppPublish) (PublishedApp, error)
	UseVersion(ctx context.Context, c authn.Caller, id string, version int) (PublishedApp, error)
	// Source is the live version: version, note and files by name; Versions are all of them, newest first.
	Source(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error)
	Versions(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error)
}

// ConnectorTool is one tool of a connector; Hint is "destructive",
// "read-only" or empty.
type ConnectorTool struct {
	Name, Description, Title, Hint string
	InputSchema                    any
}

// Connector is an MCP server instance or an OpenAPI connection with its tools.
type Connector struct {
	ID, Name string
	Tools    []ConnectorTool
}

// ConnectorCall is what a connector's tool answered, or why it did not run:
// exactly one of Content (with IsError and StructuredContent),
// ConfirmationRequired and ActionRequired is set.
type ConnectorCall struct {
	ConnectorID, Connector, Tool string
	Content                      []map[string]any
	StructuredContent            any
	IsError                      bool
	ConfirmationRequired         bool
	ActionRequired               *ConnectAction
}

// ErrNoConnector: no connector has the id or name.
var ErrNoConnector = errors.New("no connector")

// AmbiguousConnectorError: more than one connector has the name.
type AmbiguousConnectorError struct{ IDs []string }

func (e *AmbiguousConnectorError) Error() string { return "ambiguous connector name" }

// UnknownToolError: the connector has no tool by that name; Names are its tools.
type UnknownToolError struct {
	Connector string
	Names     []string
}

func (e *UnknownToolError) Error() string { return e.Connector + " has no such tool" }

// ToolCallFailedError: the call did not reach an answer.
type ToolCallFailedError struct {
	Connector string
	Err       error
}

func (e *ToolCallFailedError) Error() string { return e.Err.Error() }
func (e *ToolCallFailedError) Unwrap() error { return e.Err }

// CallMode is which connector tools a call may run: with ReadOnly the
// read-only ones and no other, without it the others, a destructive one only
// with Confirm.
type CallMode struct {
	ReadOnly bool
	Confirm  bool
}

// WrongCallError: the tool is not one the call's mode runs. ReadOnly is the
// tool's own hint.
type WrongCallError struct {
	Connector string
	Tool      string
	ReadOnly  bool
}

func (e *WrongCallError) Error() string {
	if e.ReadOnly {
		return e.Tool + " on " + e.Connector + " is read-only"
	}
	return e.Tool + " on " + e.Connector + " is not marked read-only"
}

// PlatformConnectorTools is what the platform tools toolset calls
// (tools/connector_tools_toolset.py).
type PlatformConnectorTools interface {
	// Searchable is the connectors a search covers: the readable (or
	// platform-managed) verified MCP instances and active OpenAPI
	// connections, only the one named by connector when it is set.
	Searchable(ctx context.Context, c authn.Caller, connector *string) ([]Connector, error)
	// Call runs tool on the connector named by id or name after use_connection
	// on it; the workspace policy judges the call. ErrNoConnector,
	// *AmbiguousConnectorError, *UnknownToolError, *WrongCallError and
	// *ToolCallFailedError are the refusals.
	Call(ctx context.Context, c authn.Caller, connector, tool string, args json.RawMessage, mode CallMode) (ConnectorCall, error)
}

// PlatformCall is one call of a platform toolset method from a run: it acts
// as the run's agent in its workspace, attributed to the run's user.
type PlatformCall struct {
	WorkspaceID string
	UserID      string
	AgentID     string
	// TaskID is the run that calls: its files are what a tool such as send_message reads.
	TaskID string
	// Namespace is agentarea/<toolset>; Method the toolset's method.
	Namespace string
	Method    string
	Args      json.RawMessage
}

// PlatformResult is the call's tool result: its text, and whether it failed.
type PlatformResult struct {
	Text              string
	IsError           bool
	StructuredContent any
	// Files are the files a connector's tool answered with, through tools_call or tools_call_read.
	Files []MCPFile
}

// PlatformTools runs platform toolset methods for runs, the same tools
// /mcp/w/{workspace} serves.
type PlatformTools interface {
	// Call answers ErrUnknownPlatformTool for a namespace or method no
	// served toolset has.
	Call(ctx context.Context, call PlatformCall) (PlatformResult, error)
}

// ErrUnknownPlatformTool: no served platform toolset has the method.
var ErrUnknownPlatformTool = errors.New("unknown platform tool")
