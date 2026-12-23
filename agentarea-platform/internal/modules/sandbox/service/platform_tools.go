package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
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

func (f platformFiles) OpenFile(ctx context.Context, ws scope.Workspace, path string) (api.FileStream, error) {
	if domain.IsReservedPath(path) {
		return api.FileStream{}, api.ErrFileNotFound
	}
	v, err := f.s.art.Open(ctx, ws.ID(), path)
	if err != nil {
		return api.FileStream{}, apiErr(err)
	}
	return api.FileStream{Body: v.Body, ContentType: v.ContentType, Size: v.Size}, nil
}

const (
	callUploads   = "staging/calls/"
	callUploadTTL = 24 * time.Hour
)

// stagedPath is where owner's upload id is; an id that is not <hex>/<name> is refused.
func stagedPath(owner, id string) (string, error) {
	dir, name, ok := strings.Cut(id, "/")
	raw, err := hex.DecodeString(dir)
	if owner == "" || !ok || err != nil || len(raw) != 16 || name == "" || domain.PosixName(name) != name {
		return "", fmt.Errorf("%w: %s", api.ErrInvalidPath, domain.PyRepr(id))
	}
	return callUploads + fmt.Sprintf("%x", sha256.Sum256([]byte(owner))) + "/" + id, nil
}

func (f platformFiles) StageUpload(ctx context.Context, ws scope.Workspace, owner, name, digest, contentType string) (api.StagedUpload, error) {
	if !isSHA256(digest) {
		return api.StagedUpload{}, fmt.Errorf("%w: sha256 must be a 64-character lowercase hex digest", api.ErrInvalidPath)
	}
	id := f.s.d.NewHex() + "/" + domain.PosixName(name)
	p, err := stagedPath(owner, id)
	if err != nil {
		return api.StagedUpload{}, err
	}
	f.dropStaleUploads(ctx, ws)
	if contentType == "" {
		contentType = domain.ContentTypeOf(name)
	}
	put, err := f.s.art.PresignedPutURL(ctx, ws.ID(), p, blob.PutOptions{ContentType: contentType, SHA256: digest,
		Metadata: map[string]string{"sha256": digest}}, AttachmentTTL)
	if err != nil {
		return api.StagedUpload{}, apiErr(err)
	}
	return api.StagedUpload{ID: id, URL: put.URL, Headers: put.Headers, ExpiresIn: AttachmentTTL}, nil
}

// dropStaleUploads deletes the workspace's staged uploads past callUploadTTL;
// a failure is logged and left to the next upload.
func (f platformFiles) dropStaleUploads(ctx context.Context, ws scope.Workspace) {
	scoped, err := f.s.art.scope(ws.ID())
	if err == nil {
		for info, listErr := range scoped.List(ctx, callUploads) {
			if err = listErr; err != nil {
				break
			}
			if f.s.d.Now().Sub(info.LastModified) < callUploadTTL {
				continue
			}
			if err = scoped.Delete(ctx, info.Key); err != nil {
				break
			}
		}
	}
	if err != nil {
		f.s.d.Log.WarnContext(ctx, "could not delete stale staged uploads", "workspace_id", ws.ID(), "error", err)
	}
}

func (f platformFiles) OpenStaged(ctx context.Context, ws scope.Workspace, owner, id string) (api.FileStream, error) {
	p, err := stagedPath(owner, id)
	if err != nil {
		return api.FileStream{}, err
	}
	scoped, err := f.s.art.scope(ws.ID())
	if err != nil {
		return api.FileStream{}, err
	}
	info, err := scoped.Stat(ctx, p)
	if errors.Is(err, blob.ErrNotFound) || err == nil && f.s.d.Now().Sub(info.LastModified) >= callUploadTTL {
		return api.FileStream{}, api.ErrFileNotFound
	}
	if err != nil {
		return api.FileStream{}, err
	}
	v, err := f.s.art.Open(ctx, ws.ID(), p)
	if err != nil {
		return api.FileStream{}, apiErr(err)
	}
	return api.FileStream{Body: v.Body, ContentType: v.ContentType, Size: v.Size}, nil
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
