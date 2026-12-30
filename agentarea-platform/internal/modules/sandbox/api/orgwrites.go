package api

import (
	"context"
	"fmt"
)

// OrgWrites saves a task's files into the workspace's files: the library
// every task reads and the projects' folders (ADR-0061).
type OrgWrites interface {
	// SaveFromTask copies the task's file at in.From to the workspace file at
	// in.Path, as actor. It applies only while the file at in.Path is still at
	// in.BaseVersion, "" meaning no file there; otherwise *VersionConflict.
	// The version it replaces stays in the file's history, to restore.
	// ErrFileNotFound when the task holds nothing at in.From.
	SaveFromTask(ctx context.Context, workspaceID string, actor Actor, in SaveFromTask) (SavedFile, error)
}

// SaveFromTask is one file to save. BaseVersion is the version of the file
// the agent read, as SavedFile.Version or VersionConflict.Current give it.
// Reason is why the file changes, for its history.
type SaveFromTask struct {
	TaskID, From, Path, BaseVersion, Reason string
}

// SavedFile is a saved file: its path, its new version (the sha256 of its
// bytes), its size and whether it was created or modified.
type SavedFile struct {
	Path, Version, Action string
	Size                  int64
}

// VersionConflict refuses a save whose base version is not the file's.
// Current is "" when the file is gone; ChangedBy names the last writer.
type VersionConflict struct {
	Path, Base, Current, ChangedBy string
}

func (e *VersionConflict) Error() string {
	switch {
	case e.Current == "":
		return fmt.Sprintf("%s no longer exists; it was removed after version %s was read", e.Path, e.Base)
	case e.Base == "":
		return fmt.Sprintf("%s already exists at version %s%s; read it and pass that version as base_version to replace it",
			e.Path, e.Current, e.by())
	default:
		return fmt.Sprintf("%s changed since version %s was read: it is now at version %s%s; read it again before saving",
			e.Path, e.Base, e.Current, e.by())
	}
}

func (e *VersionConflict) by() string {
	if e.ChangedBy == "" {
		return ""
	}
	return ", last changed by " + e.ChangedBy
}
