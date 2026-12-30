package service

import (
	"context"
	"errors"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

// BundleFiles is what a bundle deploy reads and writes of the workspace's files.
func (s *Service) BundleFiles() catalogapi.BundleFiles { return bundleFiles{s} }

type bundleFiles struct{ s *Service }

func (bundleFiles) FileProblem(path string) string {
	if strings.HasPrefix(path, "projects/") {
		return "a project's folder is written by its members, not by a bundle"
	}
	if _, err := domain.ResolveWritePath(path, ""); err != nil {
		return err.Error()
	}
	return ""
}

func (f bundleFiles) FileExists(ctx context.Context, c authn.Caller, path string) (bool, error) {
	return f.s.art.Exists(ctx, c.Workspace.ID(), path)
}

func (f bundleFiles) CreateFile(ctx context.Context, c authn.Caller, path, content string) (bool, error) {
	if problem := f.FileProblem(path); problem != "" {
		return false, &catalogapi.BundleRefusal{Msg: problem}
	}
	ws := c.Workspace.ID()
	made := false
	err := f.s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		if err := f.s.d.Events.LockPath(ctx, sess, path); err != nil {
			return err
		}
		taken, err := f.s.art.Exists(ctx, ws, path)
		if err != nil || taken {
			return err
		}
		err = f.s.art.EnsureWritableFile(ctx, ws, path)
		var conflict *domain.ConflictError
		if errors.As(err, &conflict) {
			return &catalogapi.BundleRefusal{Msg: conflict.Msg}
		}
		if err != nil {
			return err
		}
		if _, err := f.s.art.Put(ctx, ws, path, []byte(content), "", nil); err != nil {
			return err
		}
		made = true
		return f.s.d.Events.Insert(ctx, sess, domain.ArtifactEvent{Path: path, Action: domain.ActionCreated,
			ActorType: domain.ActorUser, CreatedBy: c.UserID, CreatedAt: f.s.d.Now()})
	})
	return made && err == nil, err
}

func (f bundleFiles) DeleteFile(ctx context.Context, c authn.Caller, path string) error {
	return f.s.art.Delete(ctx, c.Workspace.ID(), path, userActor(c.UserID))
}
