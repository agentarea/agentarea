package api

import (
	"context"
	"io"
)

// CallFile is a file an operation call sends, read once.
type CallFile struct {
	// Name is the file's own name, without its folders.
	Name        string
	ContentType string
	// Size is -1 when unknown.
	Size int64
	// Body is closed once the call is over.
	Body io.ReadCloser
}

// UploadedFile starts the name of a file a caller uploaded for a call to send, as
// tools_upload_url answers it: "upload:<id>/<name>".
const UploadedFile = "upload:"

// CallFileRefused is a file its caller cannot send; Msg is the call's answer.
type CallFileRefused struct{ Msg string }

func (e *CallFileRefused) Error() string { return e.Msg }

// OpenCallFile opens the file a call's arguments name by path, as its caller may read it.
// A *CallFileRefused answers the caller; any other error is a failure to read.
type OpenCallFile func(ctx context.Context, path string) (CallFile, error)
