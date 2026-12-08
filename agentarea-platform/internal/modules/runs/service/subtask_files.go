package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

const attachmentsDir = "inputs/attachments"

// DeliveredFile is a file a subtask delivered into its parent's workspace. Wanted is the path
// the subtask wrote it at, set when another subtask had written that path in the meantime.
type DeliveredFile struct {
	Path   string `json:"path"`
	Wanted string `json:"wanted,omitempty"`
}

// taskFileView is where a task's files are read and written: its live sandbox, or, when it has
// none, its file store, which holds what its sandbox saved when it went and from which a sandbox
// started for it later is hydrated. Neither starts a sandbox.
type taskFileView struct {
	s        *Service
	ws, task string
	live     bool
	paths    []string
}

func (s *Service) filesOf(ctx context.Context, ws, task string) (taskFileView, error) {
	paths, live, err := s.d.Runtime.ListLiveFiles(ctx, ws, task, "")
	if err != nil {
		return taskFileView{}, err
	}
	if !live {
		if s.d.Workspace == nil {
			return taskFileView{}, errors.New("a task with no sandbox is read from its task workspace; this deployment has none")
		}
		if paths, err = s.d.Workspace.List(ctx, ws, task, ""); err != nil {
			return taskFileView{}, fmt.Errorf("list the files of task %s: %w", task, err)
		}
	}
	return taskFileView{s: s, ws: ws, task: task, live: live, paths: paths}, nil
}

// read is ErrFileNotFound when the task holds no file at f; a sandbox gone since the listing
// is read from the store.
func (t taskFileView) read(ctx context.Context, f string) ([]byte, error) {
	if t.live {
		data, live, err := t.s.d.Runtime.ReadLiveFile(ctx, t.ws, t.task, f)
		if live || err != nil {
			return data, err
		}
	}
	if t.s.d.Workspace == nil {
		return nil, fmt.Errorf("%w: %s", sandboxapi.ErrFileNotFound, f)
	}
	data, _, err := t.s.d.Workspace.Get(ctx, t.ws, t.task, f)
	return data, err
}

func (t taskFileView) write(ctx context.Context, f string, data []byte) error {
	if t.live {
		_, err := t.s.d.Runtime.PutFile(ctx, t.ws, t.task, f, data)
		return err
	}
	return t.s.d.Workspace.PutFiles(ctx, t.ws, t.task, []sandboxapi.WorkspaceFile{{Path: f, Data: data}}, sandboxapi.WriteOptions{})
}

// HandOverFiles gives a subtask, in its own workspace, a copy of its parent's: the parent's
// attachments and every file of its sandbox, or of what its sandbox saved when it has none, but
// what the platform keeps per task and package caches (shared). It returns the digest of each
// file handed over, the base DeliverFiles tells the subtask's changes by.
func (s *Service) HandOverFiles(ctx context.Context, p Principal, parentTaskID, childTaskID string) (map[string]string, error) {
	if s.d.Runtime == nil || s.d.Workspace == nil {
		return nil, errors.New("subtask files need the sandbox runtime and the task workspace")
	}
	ws := p.WorkspaceID
	if err := s.d.Workspace.ImportPrefix(ctx, ws, childTaskID, "tasks/"+parentTaskID+"/files/"+attachmentsDir, attachmentsDir, sandboxapi.WriteOptions{}); err != nil {
		return nil, fmt.Errorf("hand the parent's attachments to subtask %s: %w", childTaskID, err)
	}
	base := map[string]string{}
	attached, err := s.d.Workspace.DownloadURLs(ctx, ws, childTaskID, attachmentsDir, time.Minute)
	if err != nil && !errors.Is(err, sandboxapi.ErrFileNotFound) {
		return nil, fmt.Errorf("list the attachments handed to subtask %s: %w", childTaskID, err)
	}
	for _, f := range attached {
		base[f.Path] = f.SHA256
	}
	parent, err := s.filesOf(ctx, ws, parentTaskID)
	if err != nil {
		return nil, err
	}
	for _, f := range parent.paths {
		if !shared(f) || (!parent.live && strings.HasPrefix(f, attachmentsDir+"/")) {
			continue
		}
		data, err := parent.read(ctx, f)
		if errors.Is(err, sandboxapi.ErrFileNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s of the parent task: %w", f, err)
		}
		if _, err := s.d.Runtime.PutFile(ctx, ws, childTaskID, f, data); err != nil {
			return nil, fmt.Errorf("hand %s to subtask %s: %w", f, childTaskID, err)
		}
		base[f] = digest(data)
	}
	return base, nil
}

// shared is a file that passes between a task and its subtasks: not what the platform puts in a
// task for that task alone, nor package caches and the like, which a subtask rebuilds.
func shared(f string) bool {
	for _, own := range []string{"inputs/skills/", "inputs/tool-outputs/"} {
		if strings.HasPrefix(f, own) {
			return false
		}
	}
	if sandboxapi.InCache(f) {
		return false
	}
	for _, part := range strings.Split(f, "/") {
		if part == ".git" {
			return false
		}
	}
	return true
}

// DeliverFiles copies every file a subtask created or changed (shared) into its parent's
// workspace at the same path. A path another subtask wrote after this one was handed its files keeps that file,
// and this one's goes next to it as "name (2).ext". base is HandOverFiles' result. Either task
// may have no sandbox by then: the subtask's files are then what its sandbox saved, and the
// parent's are written into its file store.
func (s *Service) DeliverFiles(ctx context.Context, p Principal, childTaskID, parentTaskID string, base map[string]string) ([]DeliveredFile, error) {
	if s.d.Runtime == nil {
		return nil, errors.New("subtask files need the sandbox runtime")
	}
	ws := p.WorkspaceID
	child, err := s.filesOf(ctx, ws, childTaskID)
	if err != nil {
		return nil, err
	}
	var parent *taskFileView
	var taken map[string]bool
	var out []DeliveredFile
	for _, f := range child.paths {
		if !shared(f) {
			continue
		}
		data, err := child.read(ctx, f)
		if errors.Is(err, sandboxapi.ErrFileNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s of subtask %s: %w", f, childTaskID, err)
		}
		sum := digest(data)
		was, handed := base[f]
		if handed && was == sum {
			continue
		}
		if parent == nil {
			files, err := s.filesOf(ctx, ws, parentTaskID)
			if err != nil {
				return nil, fmt.Errorf("list the parent task's files: %w", err)
			}
			parent = &files
		}
		current, err := parent.read(ctx, f)
		var now string
		switch {
		case errors.Is(err, sandboxapi.ErrFileNotFound):
		case err != nil:
			return nil, fmt.Errorf("read %s of the parent task: %w", f, err)
		default:
			now = digest(current)
		}
		if now == sum {
			continue
		}
		target := f
		if now != was {
			if taken == nil {
				taken = make(map[string]bool, len(parent.paths))
				for _, p := range parent.paths {
					taken[p] = true
				}
			}
			target = freeName(f, taken)
		}
		if err := parent.write(ctx, target, data); err != nil {
			return nil, fmt.Errorf("deliver %s of subtask %s: %w", f, childTaskID, err)
		}
		if taken != nil {
			taken[target] = true
		}
		d := DeliveredFile{Path: target}
		if target != f {
			d.Wanted = f
		}
		out = append(out, d)
	}
	return out, nil
}

// freeName is f, or "name (n).ext" with the smallest n from 2 that no file takes.
func freeName(f string, taken map[string]bool) string {
	dir, file := path.Split(f)
	ext := path.Ext(file)
	stem := strings.TrimSuffix(file, ext)
	for n := 2; ; n++ {
		if c := fmt.Sprintf("%s%s (%d)%s", dir, stem, n, ext); !taken[c] {
			return c
		}
	}
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
