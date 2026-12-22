package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

var errNoFiles = errors.New("the MCP runtime of this process keeps no files")

// PullFiles is the tar of the files a connection's MCP server keeps between
// runs, nil when it has none yet. They may hold logins: the route asks for
// the right to edit the connection.
func (s *Service) PullFiles(ctx context.Context, c authn.Caller, id uuid.UUID) ([]byte, error) {
	rt, err := s.filesOf(ctx, c, id)
	if err != nil {
		return nil, err
	}
	files, err := rt.PullState(ctx, id.String())
	if err != nil || files == nil {
		return nil, err
	}
	return files, s.auditFiles(ctx, c, "mcp_instance.files_pull", id)
}

// PushFiles replaces the files a connection's MCP server starts with.
func (s *Service) PushFiles(ctx context.Context, c authn.Caller, id uuid.UUID, archive []byte) error {
	rt, err := s.filesOf(ctx, c, id)
	if err != nil {
		return err
	}
	if err := rt.PushState(ctx, id.String(), archive); err != nil {
		return err
	}
	return s.auditFiles(ctx, c, "mcp_instance.files_push", id)
}

// KeepTaskFiles makes the files of the copy a task runs, such as the logins a
// person made in its browser, those every later start begins with.
func (s *Service) KeepTaskFiles(ctx context.Context, c authn.Caller, id uuid.UUID, taskID string) error {
	rt, err := s.filesOf(ctx, c, id)
	if err != nil {
		return err
	}
	if err := s.EnterTask(ctx, c, id, taskID, false); err != nil {
		return err
	}
	if err := rt.KeepTaskState(ctx, id.String(), taskID); err != nil {
		return err
	}
	return s.auditFiles(ctx, c, "mcp_instance.files_keep", id)
}

func (s *Service) auditFiles(ctx context.Context, c authn.Caller, action string, id uuid.UUID) error {
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, tx db.Session) error {
		return s.auditWrite(ctx, tx, c, action, "mcp_instance", id.String())
	})
}

func (s *Service) filesOf(ctx context.Context, c authn.Caller, id uuid.UUID) (RuntimeFiles, error) {
	inst, err := s.instanceIn(ctx, c.Workspace, id)
	if err != nil {
		return nil, err
	}
	if inst.PlatformManaged() {
		return nil, &domain.Forbidden{Msg: inst.Name + " is managed by the platform"}
	}
	// The files of a personal connection are its owner's logins, whoever may edit it.
	if err := s.requireCredentialOwner(ctx, c, inst.ID); err != nil {
		return nil, err
	}
	if inst.Transport != domain.TransportDocker && inst.Transport != domain.TransportCommand {
		return nil, &domain.Invalid{Msg: "only an MCP server AgentArea starts keeps files"}
	}
	rt, ok := s.d.Runtime.(RuntimeFiles)
	if !ok {
		return nil, errNoFiles
	}
	return rt, nil
}
