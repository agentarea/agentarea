package service

import (
	"context"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

// PlatformFiles is api.PlatformFiles over the artifact store.
func (s *Service) PlatformFiles() api.PlatformFiles { return platformFiles{s} }

type platformFiles struct{ s *Service }

func (f platformFiles) ListFiles(ctx context.Context, ws scope.Workspace, prefix string, maxItems int) ([]api.PlatformFile, error) {
	if maxItems <= 0 {
		return []api.PlatformFile{}, nil
	}
	if domain.IsReservedPath(prefix) {
		return []api.PlatformFile{}, nil
	}
	var exclude []string
	if prefix == "" {
		exclude = reservedRoots()
	}
	objs, err := f.s.art.List(ctx, ws.ID(), prefix, maxItems, exclude)
	if err != nil {
		return nil, apiErr(err)
	}
	out := make([]api.PlatformFile, 0, len(objs))
	for _, o := range objs {
		if domain.IsReservedPath(o.Path) {
			continue
		}
		out = append(out, api.PlatformFile{Path: o.Path, Size: o.Size, ContentType: o.ContentType, LastModified: o.LastModified})
	}
	return out, nil
}

// FileExists is true only for what the download URL serves.
func (f platformFiles) FileExists(ctx context.Context, ws scope.Workspace, path string) (bool, error) {
	return f.s.served(ctx, ws, path)
}

func (f platformFiles) ReadFile(ctx context.Context, ws scope.Workspace, path string) ([]byte, error) {
	taskID, rel, isTask, err := domain.TaskWorkspacePath(path)
	switch {
	case err != nil:
		return nil, api.ErrFileNotFound
	case isTask:
		data, _, err := f.s.ws.Get(ctx, ws.ID(), taskID, rel)
		if errors.Is(err, api.ErrWorkspaceInvalid) {
			return nil, api.ErrFileNotFound
		}
		return data, apiErr(err)
	case domain.IsReservedPath(path):
		return nil, api.ErrFileNotFound
	}
	data, _, err := f.s.art.Get(ctx, ws.ID(), path)
	return data, apiErr(err)
}

func (f platformFiles) PlanUploads(ctx context.Context, ws scope.Workspace, actorUserID string, entries []api.UploadEntry) ([]api.PlannedUpload, error) {
	return f.s.PlanUploads(ctx, ws, actorUserID, entries)
}

func (f platformFiles) ArchiveFile(ctx context.Context, ws scope.Workspace, path string) (string, error) {
	if domain.IsReservedPath(path) {
		return "", api.ErrFileNotFound
	}
	if err := domain.EnsureNotReadOnly(path); err != nil {
		return "", &api.ReadOnlyError{Msg: err.Error()}
	}
	ok, err := f.FileExists(ctx, ws, path)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", api.ErrFileNotFound
	}
	archived, err := f.s.art.Archive(ctx, ws.ID(), path, nil)
	return archived, apiErr(err)
}

func (f platformFiles) DownloadURL(ws scope.Workspace, path string) string {
	return f.s.downloadURL(ws, path)
}
