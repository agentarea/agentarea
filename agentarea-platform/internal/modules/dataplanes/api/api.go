// Package api is what other modules may import from dataplanes: where a
// workspace's workloads run and how its own machines are reached (ADR-0075).
// Nothing else of dataplanes is importable.
package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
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

// Placement is where a workspace's workloads go.
type Placement struct {
	// OnMachines: the workspace runs its workloads on its own machines only.
	OnMachines bool
	// Connected are the machines the workspace may use now: connected,
	// admitted by its selector and by the graph, oldest first.
	Connected []string
}

// Machines answers where workloads run.
type Machines interface {
	Placement(ctx context.Context, workspaceID string) (Placement, error)
	// Usable is nil when the workspace may send machineID a workload now;
	// ErrUnavailable (wrapped) when it may not, any other error when that
	// could not be decided.
	Usable(ctx context.Context, workspaceID, machineID string) error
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
