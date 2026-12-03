package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"

	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

const (
	inputsDir      = "inputs/"
	outputsDir     = "outputs/"
	attachmentsDir = "inputs/attachments"
)


// DeliveredFile is a file a subtask delivered into its parent's workspace. Wanted is the path
// the subtask wrote it at, set when another subtask had written that path in the meantime.
type DeliveredFile struct {
	Path   string `json:"path"`
	Wanted string `json:"wanted,omitempty"`
}

// HandOverFiles gives a subtask, in its own workspace, what its parent works with: the parent's
// attachments and every file under inputs/ and outputs/ of its sandbox. The parent's other files
// are its own. It returns the digest of each outputs/ file handed over, the base DeliverFiles
// tells the subtask's changes by.
func (s *Service) HandOverFiles(ctx context.Context, p Principal, parentTaskID, childTaskID string) (map[string]string, error) {
	if s.d.Runtime == nil || s.d.Workspace == nil {
		return nil, errors.New("subtask files need the sandbox runtime and the task workspace")
	}
	ws := p.WorkspaceID
	if err := s.d.Workspace.ImportPrefix(ctx, ws, childTaskID, "tasks/"+parentTaskID+"/files/"+attachmentsDir, attachmentsDir, sandboxapi.WriteOptions{}); err != nil {
		return nil, fmt.Errorf("hand the parent's attachments to subtask %s: %w", childTaskID, err)
	}
	base := map[string]string{}
	paths, live, err := s.d.Runtime.ListLiveFiles(ctx, ws, parentTaskID, "")
	if err != nil || !live {
		return base, err
	}
	for _, f := range paths {
		if !handedOver(f) {
			continue
		}
		data, _, err := s.d.Runtime.ReadFile(ctx, ws, parentTaskID, f)
		if errors.Is(err, sandboxapi.ErrFileNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s of the parent task: %w", f, err)
		}
		if _, err := s.d.Runtime.PutFile(ctx, ws, childTaskID, f, data); err != nil {
			return nil, fmt.Errorf("hand %s to subtask %s: %w", f, childTaskID, err)
		}
		if strings.HasPrefix(f, outputsDir) {
			base[f] = digest(data)
		}
	}
	return base, nil
}

func handedOver(f string) bool {
	if strings.HasPrefix(f, outputsDir) {
		return true
	}
	if !strings.HasPrefix(f, inputsDir) {
		return false
	}
	// Not handed over: what the platform puts in a task for that task alone, and attachments,
	// which go by a copy in object storage.
	for _, own := range []string{"inputs/skills/", "inputs/tool-outputs/", attachmentsDir + "/"} {
		if strings.HasPrefix(f, own) {
			return false
		}
	}
	return true
}

// DeliverFiles copies what a subtask changed under outputs/ into its parent's workspace at the
// same path. A path another subtask wrote after this one was handed its files keeps that file,
// and this one's goes next to it as "name (2).ext". base is HandOverFiles' result.
func (s *Service) DeliverFiles(ctx context.Context, p Principal, childTaskID, parentTaskID string, base map[string]string) ([]DeliveredFile, error) {
	if s.d.Runtime == nil {
		return nil, errors.New("subtask files need the sandbox runtime")
	}
	ws := p.WorkspaceID
	// The sandbox manager lists a whole workspace ("") or a normalized path, never "outputs/".
	paths, live, err := s.d.Runtime.ListLiveFiles(ctx, ws, childTaskID, "")
	if err != nil || !live {
		return nil, err
	}
	var taken map[string]bool
	var out []DeliveredFile
	for _, f := range paths {
		if !strings.HasPrefix(f, outputsDir) {
			continue
		}
		data, _, err := s.d.Runtime.ReadFile(ctx, ws, childTaskID, f)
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
		current, _, err := s.d.Runtime.ReadFile(ctx, ws, parentTaskID, f)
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
				if taken, err = s.parentOutputs(ctx, ws, parentTaskID); err != nil {
					return nil, err
				}
			}
			target = freeName(f, taken)
		}
		if _, err := s.d.Runtime.PutFile(ctx, ws, parentTaskID, target, data); err != nil {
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

func (s *Service) parentOutputs(ctx context.Context, ws, parentTaskID string) (map[string]bool, error) {
	paths, err := s.d.Runtime.ListFiles(ctx, ws, parentTaskID, "")
	if err != nil {
		return nil, fmt.Errorf("list the parent task's outputs: %w", err)
	}
	taken := make(map[string]bool, len(paths))
	for _, f := range paths {
		taken[f] = true
	}
	return taken, nil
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
