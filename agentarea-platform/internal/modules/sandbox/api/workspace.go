package api

import (
	"context"
	"errors"
	"io"
	"time"
)

// TaskWorkspace is a task's files under workspaces/{ws}/tasks/{task}/: one
// object per file, and each activated skill a reference to its immutable
// package. The sandbox manager hydrates a sandbox from it: the platform's inputs/ and
// the files a released sandbox saved.
type TaskWorkspace interface {
	// PutFiles writes the files; a path written again is replaced.
	PutFiles(ctx context.Context, workspaceID, taskID string, files []WorkspaceFile, opts WriteOptions) error
	// PutStream writes one file from body, read to its end, and returns its
	// size. The bytes are spooled to local disk to learn their size and
	// sha256, so a file of any size passes without being held in memory; one
	// over the file limit is refused (ErrWorkspaceQuota) and not stored.
	PutStream(ctx context.Context, workspaceID, taskID, path string, body io.Reader, contentType string, opts WriteOptions) (int64, error)
	// AttachObject copies a workspace object (a staging upload) into the
	// task by server-side copy, verified against src's sha256 and size.
	AttachObject(ctx context.Context, workspaceID, taskID, path string, src AttachSource, opts WriteOptions) error
	// ImportPrefix mirrors every object under workspaces/{ws}/{sourcePrefix}/
	// at targetPrefix/: changed files are copied, files gone from the
	// source are removed (import_workspace_prefix).
	ImportPrefix(ctx context.Context, workspaceID, taskID, sourcePrefix, targetPrefix string, opts WriteOptions) error
	// ReferenceSkill shows a skill's package at inputs/skills/{dir}/ without
	// copying it; activating the skill again repoints it.
	ReferenceSkill(ctx context.Context, workspaceID, taskID, dir string, pkg SkillPackage) error
	// List is the paths of the task's files under prefix ("" for all), sorted; activated
	// skills, which are references, are not among them.
	List(ctx context.Context, workspaceID, taskID, prefix string) ([]string, error)
	// Get reads a file, verified; ErrFileNotFound when absent.
	Get(ctx context.Context, workspaceID, taskID, path string) ([]byte, string, error)
	// Exists reports a file.
	Exists(ctx context.Context, workspaceID, taskID, path string) (bool, error)
	// Digest is a file's sha256; ErrFileNotFound when absent.
	Digest(ctx context.Context, workspaceID, taskID, path string) (string, error)
	// DownloadURLs presigns a GET of the file at path, or of each under it when path
	// is a folder, valid for ttl; ErrFileNotFound when the task holds nothing there.
	DownloadURLs(ctx context.Context, workspaceID, taskID, path string, ttl time.Duration) ([]FileURL, error)
	// ArtifactURL presigns a GET of the task's published artifact, valid for
	// ttl; ErrFileNotFound when the task holds no such artifact.
	ArtifactURL(ctx context.Context, workspaceID, taskID, artifactID string, ttl time.Duration) (FileURL, error)
}

// SkillPackage is a skill's immutable package: its key prefix in the
// artifacts bucket and its files.
type SkillPackage struct {
	Prefix string
	Files  []PackageFile
}

// PackageFile is one file of a skill package, relative to its prefix.
type PackageFile struct {
	Path        string
	Size        int64
	SHA256      string
	ContentType string
}

// FileURL is a presigned GET of one committed file.
type FileURL struct {
	Path, URL, SHA256 string
	Size              int64
}

// ErrWorkspaceInvalid is a refused path or reference and ErrWorkspaceQuota a
// write over the task's limits; errors returned wrap one of them.
var (
	ErrWorkspaceInvalid = errors.New("invalid_workspace_reference")
	ErrWorkspaceQuota   = errors.New("workspace_quota_exceeded")
)

// WorkspaceFile is one file to commit; ContentType "" is guessed from the path.
type WorkspaceFile struct {
	Path        string
	Data        []byte
	ContentType string
}

// AttachSource is a workspace-relative object key and its declared identity.
type AttachSource struct {
	Key         string
	SHA256      string
	Size        int64
	ContentType string
}

// WriteOptions: Actor, when set, records artifact events for the changed paths.
type WriteOptions struct {
	Actor *Actor
}

// Actor is ArtifactActor: a user, or an agent writing for its task's owner.
type Actor struct {
	UserID    string
	ActorType string
	AgentID   *string
	TaskID    *string
}
