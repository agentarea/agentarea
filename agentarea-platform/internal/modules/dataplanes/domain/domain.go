// Package domain of dataplanes: a workspace's own machines (ADR-0075), their
// join tokens and keys; standard library and this module only.
package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// Secret kinds: a join token is pasted into machines, a key is one machine's own.
const (
	JoinTokenKind = "aadpj_"
	// PersonalJoinTokenKind is a kind of its own so that a process of a release without
	// personal machines refuses it, rather than join the workspace's.
	PersonalJoinTokenKind = "aadpm_"
	KeyKind               = "aadpk_"
	// PersonalKeyKind is a personal machine's key: a release that knows no personal machines
	// refuses it rather than serve the machine as the workspace's.
	PersonalKeyKind = "aadpo_"
	secretBytes     = 32
	prefixLength    = 8
)

// A machine not revoked holds a place under its workspace's cap while it was
// seen within SeenWithin, or, never connected, joined within JoinedWithin.
const (
	SeenWithin   = 30 * 24 * time.Hour
	JoinedWithin = 24 * time.Hour
)

// PersonalJoinWithin is how long a personal join token admits its one machine, at most;
// MaxPersonalMachines caps the live machines one member has in a workspace.
const (
	PersonalJoinWithin  = 10 * time.Minute
	MaxPersonalMachines = 5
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
	// ErrOffHere is a workspace the deployment does not let have data planes.
	ErrOffHere = errors.New("data planes are not enabled for this workspace")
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
	// MaxUses caps the machines the token admits; nil: the workspace's cap only.
	MaxUses *int
	Uses    int
	// Personal: the machine it admits is its creator's own.
	Personal bool
}

// NewJoinToken is what an admin asks for when creating a join token.
type NewJoinToken struct {
	Name      string
	ExpiresAt *time.Time
	MaxUses   *int
	Personal  bool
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
	// OwnerID is the person whose own machine it is; "" for the workspace's.
	OwnerID string
	Name    string
	Version string
	Backend string
	// Roles and Harnesses are what the machine reported in its last hello.
	Roles      []string
	Harnesses  []string
	CreatedAt  time.Time
	LastSeenAt *time.Time
	RevokedAt  *time.Time
	// Capacity is what the machine last reported, at CapacityAt; nil when it
	// reported none.
	Capacity   *api.Capacity
	CapacityAt *time.Time
}

// Has reports whether the machine reported role.
func (d Dataplane) Has(role string) bool {
	return slices.Contains(d.Roles, role)
}

// Hello is what a machine says when its socket opens: who it is as its own
// configuration says, and the token its host API answers to.
type Hello struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Backend   string `json:"backend"`
	HostToken string `json:"host_token"`
	// Capacity is the machine's memory and CPUs; an older machine sends none.
	Capacity *api.Capacity `json:"capacity,omitempty"`
	// Roles are what the machine does; none is RoleMCP, what every machine
	// did before it could say.
	Roles []string `json:"roles,omitempty"`
	// Harnesses are the kinds of harness client the machine runs turns of.
	Harnesses []string `json:"harnesses,omitempty"`
	// Personal: the machine takes itself for its owner's own, and runs CLIs on the ground
	// that only its owner's turns reach it.
	Personal bool `json:"personal,omitempty"`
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
	Token   string `json:"token"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Backend string `json:"backend"`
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

// IsKey is whether s is a machine's key, of the workspace's or a person's own.
func IsKey(s string) bool { return IsSecret(s, KeyKind) || IsSecret(s, PersonalKeyKind) }

// IsSecret reports whether s has the shape of a secret of kind.
func IsSecret(s, kind string) bool {
	body, ok := strings.CutPrefix(s, kind)
	if !ok || len(body) != 2*secretBytes {
		return false
	}
	_, err := hex.DecodeString(body)
	return err == nil
}

var machineIDRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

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
