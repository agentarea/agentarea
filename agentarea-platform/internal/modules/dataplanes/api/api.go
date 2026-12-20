// Package api is what other modules may import from dataplanes: where a
// workspace's workloads run and how its own machines are reached (ADR-0075).
// Nothing else of dataplanes is importable.
package api

import (
	"context"
	"errors"
	"fmt"
)

// InternalSuffix names a machine's host API to the control plane: the host
// <machine id>.<InternalSuffix> is reached through the machine's socket by the
// transport dataplanes wraps around the caller's, never through DNS.
const InternalSuffix = "dataplanes.agentarea.internal"

// BaseURL is machineID's host API as the control plane addresses it.
func BaseURL(machineID string) string { return "http://" + machineID + "." + InternalSuffix }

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
