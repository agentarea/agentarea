// Package domain of dataplanes: a workspace's own machines (ADR-0075), their
// join tokens and keys, and where the workspace's workloads run; standard
// library and this module only.
package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// Secret kinds: a join token is pasted into machines, a key is one machine's own.
const (
	JoinTokenKind = "aadpj_"
	KeyKind       = "aadpk_"
	secretBytes   = 32
	prefixLength  = 8
)

// A machine not revoked holds a place under its workspace's cap while it was
// seen within SeenWithin, or, never connected, joined within JoinedWithin.
const (
	SeenWithin   = 30 * 24 * time.Hour
	JoinedWithin = 24 * time.Hour
)

// Executions say where a workspace's workloads run.
const (
	ExecutionPlatform   = "platform"
	ExecutionDataplanes = "dataplanes"
)

// InternalSuffix names a machine's host to the control plane's transport.
const InternalSuffix = api.InternalSuffix

// Errors the service and the edge share.
var (
	ErrJoinTokenNotFound = errors.New("join token not found")
	ErrDataplaneNotFound = errors.New("data plane not found")
	// ErrRegistryCredentialNotFound is a registry credential the workspace has not.
	ErrRegistryCredentialNotFound = errors.New("registry credential not found")
	// ErrRegistryCredentialExists is a second credential for one registry.
	ErrRegistryCredentialExists = errors.New("the workspace already has a credential for this registry")
	// ErrJoinRefused is any join token that does not admit a machine; the
	// reason is not told to the caller.
	ErrJoinRefused = errors.New("join token refused")
	// ErrKeyRefused is any key that does not open a socket.
	ErrKeyRefused = api.ErrKeyRefused
	// ErrRevoked is the key of a machine its workspace revoked: only this
	// refusal makes a machine remove its workloads and stop.
	ErrRevoked = fmt.Errorf("%w: data plane revoked", ErrKeyRefused)
	// ErrMachineLimit is a join into a workspace that has its maximum of live machines.
	ErrMachineLimit = errors.New("the workspace has its maximum number of data planes; revoke one first")
	// ErrOff is a deployment that has no data planes (no tunnel secret).
	ErrOff = errors.New("data planes are not enabled on this deployment")
	// ErrNotConnected is a machine with no live socket to the control plane.
	ErrNotConnected = api.ErrNotConnected
)

// InvalidError is a request the service will not carry out, with its reason.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

// JoinToken admits machines into its workspace until it expires, is revoked
// or has admitted MaxUses of them.
type JoinToken struct {
	ID          string
	WorkspaceID string
	Name        string
	Prefix      string
	CreatedBy   string
	CreatedAt   time.Time
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	// Labels are given to every machine that joins with the token.
	Labels map[string]string
	// MaxUses caps the machines the token admits; nil: the workspace's cap only.
	MaxUses *int
	Uses    int
}

// NewJoinToken is what an admin asks for when creating a join token.
type NewJoinToken struct {
	Name      string
	ExpiresAt *time.Time
	Labels    map[string]string
	MaxUses   *int
}

// Usable refuses a revoked or expired token.
func (t JoinToken) Usable(now time.Time) error {
	switch {
	case t.RevokedAt != nil:
		return fmt.Errorf("%w: revoked", ErrJoinRefused)
	case t.ExpiresAt != nil && !now.Before(*t.ExpiresAt):
		return fmt.Errorf("%w: expired", ErrJoinRefused)
	}
	return nil
}

// Dataplane is one machine of a workspace.
type Dataplane struct {
	ID          string
	WorkspaceID string
	JoinTokenID string
	Name        string
	// Labels are set by the workspace's admins, and placement selects by them.
	Labels map[string]string
	// ReportedLabels are what the machine says of itself; they select nothing.
	ReportedLabels map[string]string
	Version        string
	Backend        string
	// Roles and Harnesses are what the machine reported in its last hello.
	Roles     []string
	Harnesses []string
	CreatedAt time.Time
	LastSeenAt     *time.Time
	RevokedAt      *time.Time
}

// Selector narrows a workspace's machines by label; empty selects all.
type Selector map[string]string

// Matches reports whether labels carry every label the selector names.
func (s Selector) Matches(labels map[string]string) bool {
	for k, v := range s {
		if got, ok := labels[k]; !ok || got != v {
			return false
		}
	}
	return true
}

// Settings say where a workspace's workloads run.
type Settings struct {
	Execution string
	Selector  Selector
}

// DefaultSettings are a workspace that never chose: the platform.
func DefaultSettings() Settings { return Settings{Execution: ExecutionPlatform, Selector: Selector{}} }

// Validate refuses an unknown execution and a selector the platform would ignore.
func (s Settings) Validate() error {
	switch s.Execution {
	case ExecutionPlatform:
		if len(s.Selector) > 0 {
			return &InvalidError{Msg: "a selector applies to execution on data planes only"}
		}
	case ExecutionDataplanes:
	default:
		return &InvalidError{Msg: fmt.Sprintf("execution must be %q or %q", ExecutionPlatform, ExecutionDataplanes)}
	}
	return validateLabels(s.Selector)
}

// Hello is what a machine says when its socket opens: who it is as its own
// configuration says, and the token its host API answers to.
type Hello struct {
	Name      string            `json:"name"`
	Labels    map[string]string `json:"labels"`
	Version   string            `json:"version"`
	Backend   string            `json:"backend"`
	HostToken string            `json:"host_token"`
	// Roles are what the machine does; none is RoleMCP, what every machine
	// did before it could say.
	Roles []string `json:"roles,omitempty"`
	// Harnesses are the kinds of harness client the machine runs turns of.
	Harnesses []string `json:"harnesses,omitempty"`
}

// RolesOrMCP are a machine's roles: the reported ones, or RoleMCP when it named none.
func (h Hello) RolesOrMCP() []string {
	if len(h.Roles) == 0 {
		return []string{api.RoleMCP}
	}
	return h.Roles
}

const maxHarnesses = 16

func harnessRE() *regexp.Regexp { return regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`) }

// ValidateRoles refuses a role no machine has, a repeated one, and
// harnesses on a machine that runs none or not named as a harness kind.
func (h Hello) ValidateRoles() error {
	seen := map[string]bool{}
	for _, r := range h.Roles {
		if (r != api.RoleMCP && r != api.RoleHarness) || seen[r] {
			return &InvalidError{Msg: fmt.Sprintf("role %q is not mcp or harness, or is repeated", r)}
		}
		seen[r] = true
	}
	switch {
	case seen[api.RoleHarness] && len(h.Harnesses) == 0:
		return &InvalidError{Msg: "a machine with the harness role names the harnesses it runs"}
	case !seen[api.RoleHarness] && len(h.Harnesses) > 0:
		return &InvalidError{Msg: "only a machine with the harness role runs harnesses"}
	case len(h.Harnesses) > maxHarnesses:
		return &InvalidError{Msg: fmt.Sprintf("at most %d harnesses", maxHarnesses)}
	}
	names := map[string]bool{}
	for _, k := range h.Harnesses {
		if !harnessRE().MatchString(k) || names[k] {
			return &InvalidError{Msg: fmt.Sprintf("harness %q is not a harness kind, or is repeated", k)}
		}
		names[k] = true
	}
	return nil
}

// JoinRequest is what a machine sends with a join token.
type JoinRequest struct {
	Token   string            `json:"token"`
	Name    string            `json:"name"`
	Labels  map[string]string `json:"labels"`
	Version string            `json:"version"`
	Backend string            `json:"backend"`
}

// Joined is the machine's own identity, its key shown once.
type Joined struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Key         string `json:"key"`
}

// NewSecret returns a random secret of kind, the prefix shown to people, and
// the hash that is stored.
func NewSecret(kind string) (secret, prefix, hash string, err error) {
	b := make([]byte, secretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", "", "", fmt.Errorf("generate a data plane secret: %w", err)
	}
	secret = kind + hex.EncodeToString(b) // pragma: allowlist secret
	return secret, secret[:len(kind)+prefixLength], HashSecret(secret), nil
}

// HashSecret is what a secret is stored and looked up by.
func HashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// IsSecret reports whether s has the shape of a secret of kind.
func IsSecret(s, kind string) bool {
	body, ok := strings.CutPrefix(s, kind)
	if !ok || len(body) != 2*secretBytes {
		return false
	}
	_, err := hex.DecodeString(body)
	return err == nil
}

var (
	labelKeyRE   = regexp.MustCompile(`^([a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*/)?[A-Za-z0-9]([-A-Za-z0-9_.]*[A-Za-z0-9])?$`)
	labelValueRE = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9_.]*[A-Za-z0-9])?$`)
	machineIDRE  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

const (
	maxLabelPart = 63
	maxLabels    = 32
	// reservedLabels are the platform's own label keys.
	reservedLabels = "agentarea.io/"
)

// ParseLabels reads k=v pairs; a key appears once.
func ParseLabels(pairs []string) (map[string]string, error) {
	out := make(map[string]string, len(pairs))
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			return nil, &InvalidError{Msg: fmt.Sprintf("label %q is not key=value", p)}
		}
		if _, dup := out[k]; dup {
			return nil, &InvalidError{Msg: fmt.Sprintf("label %q is given twice", k)}
		}
		out[k] = v
	}
	return out, validateLabels(out)
}

// ValidateLabels refuses labels a machine or a selector may not carry.
func ValidateLabels(labels map[string]string) error { return validateLabels(labels) }

func validateLabels(labels map[string]string) error {
	if len(labels) > maxLabels {
		return &InvalidError{Msg: fmt.Sprintf("at most %d labels", maxLabels)}
	}
	for k, v := range labels {
		name := k
		if i := strings.LastIndex(k, "/"); i >= 0 {
			name = k[i+1:]
		}
		switch {
		case !labelKeyRE.MatchString(k) || len(name) > maxLabelPart:
			return &InvalidError{Msg: fmt.Sprintf("label key %q is not a valid label key", k)}
		case strings.HasPrefix(k, reservedLabels):
			return &InvalidError{Msg: fmt.Sprintf("label key %q is reserved", k)}
		case !labelValueRE.MatchString(v) || len(v) > maxLabelPart:
			return &InvalidError{Msg: fmt.Sprintf("label %q has a value that is not a valid label value", k)}
		}
	}
	return nil
}

// InternalHost is the host the control plane addresses machine id's host API at.
func InternalHost(id string) string { return id + "." + InternalSuffix }

// MachineOfHost is the machine a host (with or without a port) names.
func MachineOfHost(host string) (string, bool) {
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	id, ok := strings.CutSuffix(host, "."+InternalSuffix)
	if !ok || !machineIDRE.MatchString(id) {
		return "", false
	}
	return id, true
}

// LeastLoaded is the machine of ids with the fewest workloads, the first of
// equals; "" for none.
func LeastLoaded(ids []string, load map[string]int64) string {
	best, bestLoad := "", int64(-1)
	for _, id := range ids {
		if n := load[id]; bestLoad < 0 || n < bestLoad {
			best, bestLoad = id, n
		}
	}
	return best
}

// SortedKeys are a label map's keys in order.
func SortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// LeaseValue is what the lease of a machine's socket holds: the internal
// address of the process that holds the socket and the socket's own id.
func LeaseValue(holderURL, connID string) string { return holderURL + " " + connID }

// ParseLease reads a LeaseValue.
func ParseLease(v string) (holderURL, connID string, ok bool) {
	holderURL, connID, ok = strings.Cut(v, " ")
	return holderURL, connID, ok && holderURL != "" && connID != ""
}

// RegistryCredential is how a workspace's machines pull images from one
// registry: the user, and the workspace secret holding the password or token,
// read when a workload starts.
type RegistryCredential struct {
	ID          string
	WorkspaceID string
	Registry    string
	Username    string
	SecretID    string
	CreatedBy   string
	CreatedAt   time.Time
}

// JoinThrottledError is a join refused for coming too often.
type JoinThrottledError struct{ RetryAfter int }

func (e *JoinThrottledError) Error() string {
	return fmt.Sprintf("too many joins; retry in %d seconds", e.RetryAfter)
}
