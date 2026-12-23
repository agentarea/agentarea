package api

import (
	"context"
	"io"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// PlatformFile is one stored object as workspace_files_list shows it;
// ContentType is "" when unknown.
type PlatformFile struct {
	Path         string
	Size         int64
	ContentType  string
	LastModified *string
}

// FileStream is a stored file's content, read once.
type FileStream struct {
	Body        io.ReadCloser
	ContentType string
	// Size is -1 when unknown.
	Size int64
}

// StagedUpload is where to PUT a file, with Headers, and the ID it is read by.
type StagedUpload struct {
	ID, URL   string
	Headers   map[string]string
	ExpiresIn time.Duration
}

// ReadOnlyError is WorkspaceReadOnlyError: the path belongs to an MCP app.
type ReadOnlyError struct{ Msg string }

func (e *ReadOnlyError) Error() string { return e.Msg }

// PlatformFiles is what the platform workspace_files toolset calls
// (tools/files_toolset.py) over the workspace artifact store.
type PlatformFiles interface {
	// ListFiles is ArtifactService.list: at most maxItems objects under prefix.
	ListFiles(ctx context.Context, ws scope.Workspace, prefix string, maxItems int) ([]PlatformFile, error)
	// FileExists is false for a path the store refuses.
	FileExists(ctx context.Context, ws scope.Workspace, path string) (bool, error)
	// ReadFile is the object's bytes: ErrFileNotFound or ErrInvalidPath when it cannot.
	ReadFile(ctx context.Context, ws scope.Workspace, path string) ([]byte, error)
	// OpenFile streams a file of the workspace, checked as it is read, a task's
	// files left out: ErrFileNotFound or ErrInvalidPath when it cannot. The caller closes Body.
	OpenFile(ctx context.Context, ws scope.Workspace, path string) (FileStream, error)
	// StageUpload presigns a PUT of a file owner sends through a connection. It
	// is kept apart from the workspace's files, for owner alone, and deleted
	// after a day; ErrInvalidPath for a name or digest the store refuses.
	StageUpload(ctx context.Context, ws scope.Workspace, owner, name, sha256, contentType string) (StagedUpload, error)
	// OpenStaged streams a file owner staged, by its StagedUpload.ID.
	OpenStaged(ctx context.Context, ws scope.Workspace, owner, id string) (FileStream, error)
	PlanUploads(ctx context.Context, ws scope.Workspace, actorUserID string, entries []UploadEntry) ([]PlannedUpload, error)
	// ArchiveFile moves the object into .trash/, where it can be restored, and
	// returns its path there: *ReadOnlyError for an app's path,
	// ErrFileNotFound when it is not stored.
	ArchiveFile(ctx context.Context, ws scope.Workspace, path string) (string, error)
	// DownloadURL is the API URL that downloads path in ws, which carries its slug.
	DownloadURL(ws scope.Workspace, path string) string
}
