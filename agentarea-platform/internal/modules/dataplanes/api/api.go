// Package api is what other modules may import from dataplanes: whether a
// workload may go to a workspace's own machine, which machine a connection
// may name, and how a machine is reached (ADR-0075, ADR-0077). Nothing else
// of dataplanes is importable.
package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// InternalSuffix names a machine's host API to the control plane: the host
// <machine id>.<InternalSuffix> is reached through the machine's socket by the
// transport dataplanes wraps around the caller's, never through DNS.
const InternalSuffix = "dataplanes.agentarea.internal"

// BaseURL is machineID's host API as the control plane addresses it.
func BaseURL(machineID string) string { return "http://" + machineID + "." + InternalSuffix }

// Roles a machine reports in its hello (ADR-0076).
const (
	// RoleMCP: the machine hosts MCP workloads.
	RoleMCP = "mcp"
	// RoleHarness: the machine runs the turns of the harness clients bound to it.
	RoleHarness = "harness"
)

// ErrKeyRefused is any key that is not a live machine's.
var ErrKeyRefused = errors.New("data plane key refused")

// ErrUnavailable is a machine the workspace cannot use now: not connected,
// revoked, gone, or not the workspace's.
var ErrUnavailable = errors.New("the data plane is not available")

// ErrNotConnected is a machine with no live socket to the control plane.
var ErrNotConnected = fmt.Errorf("%w: not connected", ErrUnavailable)

// ErrReconnecting is a machine whose socket ended so recently that it may
// still come back before it is lost: its workloads stay bound to it.
var ErrReconnecting = fmt.Errorf("%w: reconnecting", ErrNotConnected)

// ErrNotChoosable is a machine a connection may not name: not the
// workspace's, revoked, gone, one that runs no MCP servers, or one the graph
// does not let the caller manage.
var ErrNotChoosable = errors.New("the workspace has no such machine")

// ErrNoMachine is a workload that none of its workspace's machines can take
// now; the wrapping error says why.
var ErrNoMachine = errors.New("no machine of the workspace can take this MCP server")

// ErrNoRoom is the ErrNoMachine that ends when another workload stops: every
// connected machine is too full.
var ErrNoRoom error = noRoom{}

type noRoom struct{}

func (noRoom) Error() string        { return ErrNoMachine.Error() }
func (noRoom) Is(target error) bool { return target == ErrNoMachine }

// CapacityPath is where a machine's host API reports its Capacity.
const CapacityPath = "/dataplane/v1/capacity"

// Capacity is a machine's memory and CPUs as it reports them, in its hello
// and while it is connected.
type Capacity struct {
	MemoryTotalBytes     int64 `json:"memory_total_bytes"`
	MemoryAvailableBytes int64 `json:"memory_available_bytes"`
	// DefaultMemoryBytes is the memory limit of a workload that sets none.
	DefaultMemoryBytes int64 `json:"default_memory_bytes"`
	CPUs               int   `json:"cpus,omitempty"`
}

// Sane is a report placement can go by: some memory, none of it negative,
// no more free than there is.
func (c Capacity) Sane() bool {
	return c.MemoryTotalBytes > 0 && c.MemoryAvailableBytes >= 0 && c.MemoryAvailableBytes <= c.MemoryTotalBytes &&
		c.DefaultMemoryBytes >= 0 && c.CPUs >= 0
}

// Machines answers whether a workload may go to a machine.
type Machines interface {
	// Usable is nil when the workspace may send machineID a workload now;
	// ErrUnavailable (wrapped) when it may not, any other error when that
	// could not be decided.
	Usable(ctx context.Context, workspaceID, machineID string) error
	// Candidates are the workspace's machines a workload that runs on any
	// of them may go to now: connected, running MCP servers, bound to the
	// workspace in the graph, and with a recent capacity report. Fittest
	// chooses among them. ErrNoMachine (wrapped, saying why) when there are
	// none.
	Candidates(ctx context.Context, workspaceID string) ([]Candidate, error)
	// PullAuth is the credential the workspace registered for image's
	// registry, resolved now; nil when it registered none, and the image is
	// pulled anonymously. Only a workload on the workspace's own machine is
	// sent one.
	PullAuth(ctx context.Context, workspaceID, image string) (*RegistryAuth, error)
}

// Lifecycle is told when a machine of workspaceID opens its socket, and
// when it ends with no process holding the machine; the MCP runtime
// implements it.
type Lifecycle interface {
	Connected(ctx context.Context, workspaceID, machineID string) error
	Lost(ctx context.Context, machineID string) error
}

// Machine is one machine of a workspace as other modules read it.
type Machine struct {
	ID          string
	WorkspaceID string
	Revoked     bool
	// Roles and Harnesses are what the machine reported in its last hello.
	Roles     []string
	Harnesses []string
	// OwnerID is the person whose own machine it is; "" for the workspace's.
	OwnerID string
}

// Has reports whether the machine reported role.
func (m Machine) Has(role string) bool { return slices.Contains(m.Roles, role) }

// Identities are machines by id and by key, for the modules that serve a machine's harness role.
type Identities interface {
	// Machine is the workspace's machine, false when it has none.
	Machine(ctx context.Context, workspaceID, machineID string) (Machine, bool, error)
	// AuthenticateMachine is the live machine a key belongs to, bound to its
	// workspace by the graph; ErrKeyRefused (wrapped) for any other key.
	AuthenticateMachine(ctx context.Context, key string) (Machine, error)
}

// BoundMachines reads the machine a client is being bound to, in the binding's transaction.
type BoundMachines interface {
	// LockedMachine is the session workspace's machine, held against a concurrent revoke
	// until the session's transaction ends; false when it has none.
	LockedMachine(ctx context.Context, s db.Session, machineID string) (Machine, bool, error)
}

// Held is a machine's socket this process holds: Done is closed when it no
// longer holds it, and Transport reaches the machine's host API through this
// socket only, never through another process.
type Held struct {
	WorkspaceID string
	MachineID   string
	Done        <-chan struct{}
	Transport   http.RoundTripper
}

// Holder is told each time this process starts holding a machine's socket.
type Holder interface {
	Held(ctx context.Context, h Held)
}

// Choices is how an MCP connection names the machine it runs on (ADR-0077).
type Choices interface {
	// Choose is nil when c may name machineID for a workload of its
	// workspace: a machine of that workspace, not revoked, which the graph
	// lets c manage. ErrNotChoosable (wrapped) when not, any other error when
	// that could not be decided.
	Choose(ctx context.Context, c authn.Caller, machineID string) error
	// ChooseAny is nil when c may run a connection on any of its
	// workspace's machines: the graph lets c manage them. authz.ErrDenied
	// (wrapped) when not, ErrNotChoosable on a deployment without them.
	ChooseAny(ctx context.Context, c authn.Caller) error
	// Leave is nil when c may move a connection off machineID, or, "", off
	// any of its workspace's machines: the graph lets c manage that machine,
	// or the workspace's machines. A machine revoked or gone holds nothing to
	// keep. authz.ErrDenied (wrapped) when not, any other error when that
	// could not be decided.
	Leave(ctx context.Context, c authn.Caller, machineID string) error
	// Named are the ids of ws's machines, not revoked, called name.
	Named(ctx context.Context, ws scope.Workspace, name string) ([]string, error)
	// Name is the name of ws's machine id, revoked or not; false when ws has none by id.
	Name(ctx context.Context, ws scope.Workspace, id string) (string, bool, error)
}
