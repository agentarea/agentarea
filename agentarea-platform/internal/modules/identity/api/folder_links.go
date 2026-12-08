package api

import (
	"context"
	"errors"
)

// ErrFolderLinkNotFound: no folder link has the token.
var ErrFolderLinkNotFound = errors.New("folder link not found")

// FolderLinks resolves a folder link's MCP address to its workspace.
type FolderLinks interface {
	// LinkWorkspace returns ErrFolderLinkNotFound for an unknown token.
	LinkWorkspace(ctx context.Context, token string) (string, error)
}
