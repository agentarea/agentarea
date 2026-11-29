package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

// MoveReport counts what MoveManifestsToFiles did.
type MoveReport struct {
	Tasks, Copied, Present, SkillFiles int
	Failed                             []string
}

type legacyPointer struct {
	WorkspaceID string `json:"workspace_id"`
	TaskID      string `json:"task_id"`
	ManifestURI string `json:"manifest_uri"`
}

type legacyManifest struct {
	Entries []struct {
		RelativePath string `json:"relative_path"`
		ObjectURI    string `json:"object_uri"`
		SHA256       string `json:"sha256"`
		Size         int64  `json:"size"`
		ContentType  string `json:"content_type"`
		Deleted      bool   `json:"deleted"`
	} `json:"entries"`
}

// MoveManifestsToFiles gives every task written in the manifest layout
// (current.json naming a manifest of content-addressed objects) its files at
// files/{path}, where Workspaces reads them. Nothing is deleted, so it can run
// before and after a deploy; a second run copies only what is missing. Skill
// copies are left out: an activated skill is now a reference, made again when
// the skill is activated again.
func MoveManifestsToFiles(ctx context.Context, st blob.Store, dryRun bool) (MoveReport, error) {
	var report MoveReport
	for info, err := range st.List(ctx, "workspaces/") {
		if err != nil {
			return report, err
		}
		parts := strings.Split(info.Key, "/")
		if len(parts) != 5 || parts[2] != "tasks" || parts[4] != "current.json" {
			continue
		}
		report.Tasks++
		if err := moveTask(ctx, st, parts[1], parts[3], dryRun, &report); err != nil {
			report.Failed = append(report.Failed, fmt.Sprintf("%s/%s: %v", parts[1], parts[3], err))
		}
	}
	return report, nil
}

func moveTask(ctx context.Context, st blob.Store, workspaceID, taskID string, dryRun bool, report *MoveReport) error {
	w := &Workspaces{Blob: st}
	prefix := domain.TaskKeyPrefix(workspaceID, taskID)
	var pointer legacyPointer
	if err := w.getJSONLoose(ctx, prefix+"/current.json", &pointer); err != nil {
		return fmt.Errorf("current.json: %w", err)
	}
	manifestKey, ok := legacyKey(pointer.ManifestURI, prefix+"/manifests/")
	if !ok || pointer.WorkspaceID != workspaceID || pointer.TaskID != taskID {
		return errors.New("current.json names a manifest outside the task")
	}
	var m legacyManifest
	if err := w.getJSONLoose(ctx, manifestKey, &m); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	for _, e := range m.Entries {
		if e.Deleted {
			continue
		}
		clean, err := domain.NormalizeWorkspacePath(e.RelativePath)
		if err != nil || clean != e.RelativePath {
			return fmt.Errorf("entry %q is not a clean path", e.RelativePath)
		}
		if strings.HasPrefix(clean, domain.TaskSkillsDir+"/") {
			report.SkillFiles++
			continue
		}
		src, ok := legacyKey(e.ObjectURI, prefix+"/objects/")
		if !ok || !isSHA256(e.SHA256) || src != prefix+"/objects/"+e.SHA256 {
			return fmt.Errorf("entry %q names an object outside the task", e.RelativePath)
		}
		dest := domain.TaskFilesPrefix(workspaceID, taskID) + clean
		if have, err := st.Stat(ctx, dest); err == nil && have.SHA256 == e.SHA256 && have.Size == e.Size {
			report.Present++
			continue
		} else if err != nil && !errors.Is(err, blob.ErrNotFound) {
			return err
		}
		if !dryRun {
			ct := e.ContentType
			if ct == "" {
				ct = domain.ContentTypeOf(clean)
			}
			if err := st.Copy(ctx, src, dest, blob.CopyOptions{Replace: true, ContentType: ct, Metadata: map[string]string{"sha256": e.SHA256}}); err != nil {
				return fmt.Errorf("copy %s: %w", clean, err)
			}
		}
		report.Copied++
	}
	return nil
}

// legacyKey is the key an s3:// URI names, when it is under prefix.
func legacyKey(uri, prefix string) (string, bool) {
	rest, ok := strings.CutPrefix(uri, "s3://")
	if !ok {
		return "", false
	}
	_, key, ok := strings.Cut(rest, "/")
	if !ok || !strings.HasPrefix(key, prefix) || containsString(strings.Split(key, "/"), "..") {
		return "", false
	}
	return key, true
}

// getJSONLoose reads a JSON object, ignoring fields this reader has no use for.
func (w *Workspaces) getJSONLoose(ctx context.Context, key string, v any) error {
	rc, _, err := w.Blob.Get(ctx, key)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	return json.NewDecoder(io.LimitReader(rc, 16<<20)).Decode(v)
}
