package service

import "context"

// ReleaseTaskServers stops the MCP servers that ran for the task alone: it
// ended, and what they held may be what another task waits for.
func (s *Service) ReleaseTaskServers(ctx context.Context, p Principal, taskID string) error {
	if s.d.Servers == nil {
		return nil
	}
	return s.d.Servers.ReleaseTask(ctx, p.WorkspaceID, taskID)
}
