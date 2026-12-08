package app

import "context"

// lateFolderLinks reads identity's folder links once it is built: connections
// is built first.
type lateFolderLinks struct{ m *moduleSet }

func (l lateFolderLinks) LinkWorkspace(ctx context.Context, token string) (string, error) {
	return l.m.identity.FolderLinks().LinkWorkspace(ctx, token)
}
