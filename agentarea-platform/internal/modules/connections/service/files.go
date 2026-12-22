package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

var errNoFiles = errors.New("the MCP runtime of this process keeps no files")

// errCannotManageFiles refuses the kept files to a caller who does not manage
// the connection (403).
var errCannotManageFiles = &domain.Forbidden{Msg: "This server's files may hold logins, so only someone who manages " +
	"the connection can replace or delete them. Ask its creator or a manager of its folder."}

// RequireFilesManage is the check of the routes that replace the files a
// connection's MCP server keeps: they decide whose logins its agents use, so
// editing the connection is not enough. No route gives the files out: a login
// read from them works outside AgentArea, past its policies and its log.
func (s *Service) RequireFilesManage(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	err := s.Require(ctx, c, "manage", "connection", id.String())
	if !errors.Is(err, authz.ErrDenied) {
		return err
	}
	it, err := s.readableItem(ctx, c, id)
	if err != nil {
		return err
	}
	if it.platformManaged() {
		return editRefusal(it.Kind, true)
	}
	return errCannotManageFiles
}

// PushFiles replaces the files a connection's MCP server starts with.
func (s *Service) PushFiles(ctx context.Context, c authn.Caller, id uuid.UUID, archive []byte) error {
	return s.changeFiles(ctx, c, id, "mcp_instance.files_push", func(rt RuntimeFiles) error { return rt.PushState(ctx, id.String(), archive) })
}

// AddFiles adds files to those a connection's MCP server starts with.
func (s *Service) AddFiles(ctx context.Context, c authn.Caller, id uuid.UUID, archive []byte) error {
	return s.changeFiles(ctx, c, id, "mcp_instance.files_add", func(rt RuntimeFiles) error { return rt.AddState(ctx, id.String(), archive) })
}

// ClearFiles deletes the files a connection's MCP server starts with.
func (s *Service) ClearFiles(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	return s.changeFiles(ctx, c, id, "mcp_instance.files_delete", func(rt RuntimeFiles) error { return rt.ClearState(ctx, id.String()) })
}

func (s *Service) changeFiles(ctx context.Context, c authn.Caller, id uuid.UUID, action string, change func(RuntimeFiles) error) error {
	rt, err := s.filesOf(ctx, c, id)
	if err != nil {
		return err
	}
	if err := change(rt); err != nil {
		return err
	}
	return s.auditFiles(ctx, c, action, id)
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
