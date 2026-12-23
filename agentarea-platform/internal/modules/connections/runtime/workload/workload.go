// Package workload is what an MCP workload backend runs: the spec the runtime
// builds, the status a backend reports, and the Backend port the docker,
// kubernetes and dataplane backends implement. Its JSON is the dataplane wire
// format, so the control plane and a remote host speak the same shapes.
package workload

import (
	"context"
	"errors"
	"fmt"
	"strings"

	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// ErrNotFound is a workload the backend does not run.
var ErrNotFound = errors.New("mcp workload not found")

// Workload states a backend reports.
const (
	StatusStarting = "starting"
	StatusRunning  = "running"
	StatusStopped  = "stopped"
)

// Backend runs MCP workloads. Create is an acknowledgment: the workload may
// still be starting when it returns, and the runtime polls Status until it runs.
type Backend interface {
	// Create starts the workload; creating one that already runs is not an error.
	Create(ctx context.Context, spec Spec) (Status, error)
	// Delete removes the workload; removing one that does not exist is not an error.
	Delete(ctx context.Context, instanceID string) error
	// Status reports the workload, or ErrNotFound.
	Status(ctx context.Context, instanceID string) (Status, error)
	// Reservation is what one workload of the default size reserves on the host.
	Reservation(ctx context.Context) (Reservation, error)
}

// Lister lists, by instance id, the workloads a backend runs that carry
// label=value.
type Lister interface {
	Instances(ctx context.Context, label, value string) ([]string, error)
}

// Spec is one MCP workload.
type Spec struct {
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	Port          int               `json:"port"`
	Environment   map[string]string `json:"environment,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
	Entrypoint    []string          `json:"entrypoint,omitempty"`
	Command       []string          `json:"command,omitempty"`
	Resources     Resources         `json:"resources,omitzero"`
	WritablePaths []string          `json:"writable_paths,omitempty"`
	// StatePath is the directory kept between runs (Stateful); "" keeps none.
	StatePath     string `json:"state_path,omitempty"`
	RuntimeClass  string `json:"runtime_class,omitempty"`
	IsolationTier string `json:"isolation_tier,omitempty"`
	InstanceID    string `json:"instance_id"`
	// ConnectionID is who the server is told it is (MCP_INSTANCE_ID), and whom
	// its storage and context keys are for; "" is InstanceID. A task's copy
	// has an InstanceID of its own.
	ConnectionID string `json:"connection_id,omitempty"`
	WorkspaceID  string `json:"workspace_id,omitempty"`
	ServiceName  string `json:"service_name"`
	// EgressExit is the exit the instance's json_spec names and
	// EgressRequired whether its server requires one, for the spec hook; they
	// never reach a backend.
	EgressExit     string `json:"-"`
	EgressRequired bool   `json:"-"`
	// PullAuth signs the pull of Image with the credential the workspace
	// registered for its registry. Only a workload on the workspace's own
	// machine carries one; the backend uses it for that pull and keeps it
	// nowhere: not on disk, not in a runtime's config, not in a Status.
	PullAuth *dataplanesapi.RegistryAuth `json:"pull_auth,omitempty"`
}

// Identity is the id the server is told it has.
func (s Spec) Identity() string {
	if s.ConnectionID != "" {
		return s.ConnectionID
	}
	return s.InstanceID
}

// PullRefusedError is a registry that would not let the host pull an image.
type PullRefusedError struct {
	Registry string
	Image    string
	// Authenticated: the pull carried the workspace's credential for Registry.
	Authenticated bool
}

func (e *PullRefusedError) Error() string {
	if e.Authenticated {
		return fmt.Sprintf("registry %s refused the workspace's credential for image %s", e.Registry, e.Image)
	}
	return fmt.Sprintf("registry %s refused to let this host pull image %s without a credential", e.Registry, e.Image)
}

// FailureReason is what the caller of the workload is told.
func (e *PullRefusedError) FailureReason() string { return e.Error() }

// NoRoomError is a host that carries as many workloads as it may: one that
// stops makes room.
type NoRoomError struct{ Limit int }

func (e *NoRoomError) Error() string {
	return fmt.Sprintf("maximum container limit reached (%d)", e.Limit)
}

// FailureReason is what the caller of the workload is told.
func (e *NoRoomError) FailureReason() string {
	return fmt.Sprintf("the host already runs %d MCP servers, the most it may", e.Limit)
}

// NoCapacity: only room is missing.
func (e *NoRoomError) NoCapacity() bool { return true }

// PullRefusal reports whether a runtime's or registry's text is a pull the
// registry would not authorise, as opposed to one that failed otherwise.
func PullRefusal(output string) bool {
	lowered := strings.ToLower(output)
	for _, hint := range []string{"pull access denied", "requested access to the resource is denied", "authentication required",
		"unauthorized", "denied:", "403 forbidden"} {
		if strings.Contains(lowered, hint) {
			return true
		}
	}
	return false
}

// Resources are the requests and limits of a workload.
type Resources struct {
	Requests ResourceList `json:"requests,omitzero"`
	Limits   ResourceList `json:"limits,omitzero"`
}

// ResourceList is a CPU and memory quantity pair.
type ResourceList struct {
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
}

// Status is a workload as its backend sees it. Message carries the workload's
// own startup output when it stopped, already redacted by the backend.
type Status struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Status      string            `json:"status"`
	InternalURL string            `json:"internal_url,omitempty"`
	Port        int               `json:"port"`
	Labels      map[string]string `json:"labels,omitempty"`
	Message     string            `json:"message,omitempty"`
}

// Reservation is the CPU and memory one default workload reserves.
type Reservation struct {
	CPUMillicores int64 `json:"cpu_millicores"`
	MemoryBytes   int64 `json:"memory_bytes"`
}
