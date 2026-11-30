package domain

import (
	"context"
	"log/slog"
)

// Why the platform read a secret on a workload's behalf.
const (
	ReadForContainerStart  = "container_start"
	ReadForURLInstanceCall = "url_instance_call"
	ReadForToolCall        = "tool_call"
	ReadForHealthCheck     = "health_check"
	ReadForPlatformToolset = "platform_toolset"
	ReadForOpenAPICall     = "openapi_call"
)

// SecretRead is the audit record of a read of secrets on a workload's behalf: whose,
// which names and why, never a value.
type SecretRead struct {
	WorkspaceID  string
	InstanceID   string
	ConnectionID string
	Purpose      string
	Names        []string
}

// Log writes the record at info as audit=secret_accessed; a read of no secret is not one.
func (r SecretRead) Log(ctx context.Context, log *slog.Logger) {
	if len(r.Names) == 0 || log == nil {
		return
	}
	attrs := []any{"audit", "secret_accessed", "workspace_id", r.WorkspaceID, "purpose", r.Purpose, "secret_names", r.Names}
	if r.InstanceID != "" {
		attrs = append(attrs, "instance_id", r.InstanceID)
	}
	if r.ConnectionID != "" {
		attrs = append(attrs, "connection_id", r.ConnectionID)
	}
	log.InfoContext(ctx, "secret accessed", attrs...)
}
