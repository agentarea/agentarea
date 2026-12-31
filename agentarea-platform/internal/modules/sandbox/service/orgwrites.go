package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

// OrgWrites saves task files into the workspace's files.
func (s *Service) OrgWrites() api.OrgWrites { return orgWrites{s} }

type orgWrites struct{ s *Service }

// source is the object a save copies from: the task's own file, or a
// sandbox file staged under staging/ first.
type source struct {
	key, sha, contentType string
	size                  int64
	staged                bool
}

func (w orgWrites) SaveFromTask(ctx context.Context, workspaceID string, actor api.Actor, in api.SaveFromTask) (api.SavedFile, error) {
	s := w.s
	dest, err := domain.ResolveWritePath(in.Path, "")
	if err != nil {
		return api.SavedFile{}, err
	}
	if in.BaseVersion != "" && !isSHA256(in.BaseVersion) {
		return api.SavedFile{}, &InvalidPathError{Msg: "base_version is not a version a read or a save returned"}
	}
	if err := s.art.EnsureWritableFile(ctx, workspaceID, dest); err != nil {
		return api.SavedFile{}, err
	}
	destKey, err := s.art.writeKey(workspaceID, dest)
	if err != nil {
		return api.SavedFile{}, err
	}
	src, err := w.source(ctx, workspaceID, in.TaskID, in.From)
	if err != nil {
		return api.SavedFile{}, err
	}
	if src.staged {
		defer func() {
			if err := s.d.Blob.Delete(context.WithoutCancel(ctx), src.key); err != nil {
				s.d.Log.WarnContext(ctx, "Failed to remove a staged file", "key", src.key, "error", err)
			}
		}()
	}
	ws, err := workspaceScope(workspaceID)
	if err != nil {
		return api.SavedFile{}, err
	}
	saved := api.SavedFile{Path: dest, Version: src.sha, Size: src.size}
	err = s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		if err := s.d.Events.LockPath(ctx, sess, dest); err != nil {
			return err
		}
		head, err := s.art.Head(ctx, workspaceID, dest)
		if err != nil {
			return err
		}
		current := ""
		if head != nil {
			current = head.SHA256
		}
		if current != in.BaseVersion {
			return &api.VersionConflict{Path: dest, Base: in.BaseVersion, Current: current, ChangedBy: w.lastWriter(ctx, sess, dest, current)}
		}
		saved.Action = domain.ActionCreated
		var previous *string
		if head != nil {
			saved.Action = domain.ActionModified
			kept, err := s.art.KeepVersion(ctx, workspaceID, dest)
			if err != nil {
				return err
			}
			previous = &kept
		}
		if err := s.d.Blob.Copy(ctx, src.key, destKey, blob.CopyOptions{}); err != nil {
			return err
		}
		var reason *string
		if in.Reason != "" {
			reason = &in.Reason
		}
		return s.d.Events.Insert(ctx, sess, domain.ArtifactEvent{
			Path: dest, Action: saved.Action, ActorType: actor.ActorType, CreatedBy: actor.UserID,
			AgentID: actor.AgentID, TaskID: actor.TaskID, CreatedAt: s.d.Now(),
			Reason: reason, PreviousPath: previous,
		})
	})
	if err != nil {
		return api.SavedFile{}, err
	}
	return saved, nil
}

// source finds from among the task's files, else in its live sandbox, where
// it is staged so the copy that applies is server-side like the other.
func (w orgWrites) source(ctx context.Context, workspaceID, taskID, from string) (source, error) {
	s := w.s
	at, err := s.ws.locate(ctx, workspaceID, taskID, from)
	if err == nil {
		return source{key: at.key, sha: at.sha, size: at.size, contentType: at.contentType}, nil
	}
	if !errors.Is(err, ErrFileNotFound) {
		return source{}, err
	}
	clean, err := normalize(from)
	if err != nil {
		return source{}, err
	}
	dl, err := s.TaskFiles().ReadFile(ctx, workspaceID, taskID, clean, false)
	var tfe *api.TaskFileError
	if errors.As(err, &tfe) && tfe.Status == 404 {
		return source{}, ErrFileNotFound
	}
	if err != nil {
		return source{}, err
	}
	defer func() { _ = dl.Body.Close() }()
	key, err := s.art.key(workspaceID, "staging/agent-writes/"+s.d.NewHex())
	if err != nil {
		return source{}, err
	}
	ct := domain.ContentTypeOf(clean)
	sha, size, err := spoolPut(ctx, s.d.Blob, key, dl.Body, ct, s.ws.Limits.MaxFileBytes)
	if err != nil {
		return source{}, fmt.Errorf("staging %s: %w", clean, err)
	}
	return source{key: key, sha: sha, size: size, contentType: ct, staged: true}, nil
}

// lastWriter names who last changed path, when its history says.
func (w orgWrites) lastWriter(ctx context.Context, sess db.Session, path, current string) string {
	if current == "" {
		return ""
	}
	evs, err := w.s.d.Events.History(ctx, sess, path)
	if err != nil || len(evs) == 0 {
		return ""
	}
	e := evs[0]
	who := "user " + e.CreatedBy
	if e.ActorType == domain.ActorAgent && e.AgentID != nil {
		who = "agent " + *e.AgentID
		if e.TaskID != nil {
			who += " in task " + *e.TaskID
		}
	}
	return who + " at " + EventTime(e.CreatedAt)
}

// spoolPut writes body to key through a temporary file, so the store gets a
// sized, seekable body, with its sha256 as metadata; at most limit bytes.
func spoolPut(ctx context.Context, store blob.Store, key string, body io.Reader, contentType string, limit int64) (string, int64, error) {
	spool, err := os.CreateTemp("", "agentarea-org-file-*")
	if err != nil {
		return "", 0, err
	}
	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(spool, h), io.LimitReader(body, limit+1))
	if err != nil {
		return "", 0, err
	}
	if n > limit {
		return "", 0, fmt.Errorf("%w: the file is larger than %d bytes", api.ErrWorkspaceQuota, limit)
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return "", 0, err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if err := store.Put(ctx, key, spool, n, blob.PutOptions{
		ContentType: contentType, Metadata: map[string]string{"sha256": digest}, SHA256: digest,
	}); err != nil {
		return "", 0, err
	}
	return digest, n, nil
}
