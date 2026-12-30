package service

import (
	"context"
	"errors"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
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
	taken, err := f.s.art.Exists(ctx, ws, path)
	if err != nil || taken {
		return false, err
	}
	err = f.s.art.EnsureWritableFile(ctx, ws, path)
	var conflict *domain.ConflictError
	if errors.As(err, &conflict) {
		return false, &catalogapi.BundleRefusal{Msg: conflict.Msg}
	}
	if err != nil {
		return false, err
	}
	_, err = f.s.art.Put(ctx, ws, path, []byte(content), "", userActor(c.UserID))
	return err == nil, err
}

func (f bundleFiles) DeleteFile(ctx context.Context, c authn.Caller, path, content string) error {
	ws := c.Workspace.ID()
	now, _, err := f.s.art.Get(ctx, ws, path)
	if errors.Is(err, ErrFileNotFound) || (err == nil && string(now) != content) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.s.art.Delete(ctx, ws, path, userActor(c.UserID))
}
