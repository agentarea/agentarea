package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
)

// AppsToolset is api.PlatformApps over the connections service.
type AppsToolset struct {
	Svc   *service.Service
	Slugs identityapi.WorkspaceSlugs
	// WorkspaceTools are the platform's own tools an app may name under
	// workspaceSource, by whether each only reads.
	WorkspaceTools func() map[string]bool
}

// workspaceSource is the name in uses that means the workspace itself, not a
// connection.
const workspaceSource = "agentarea"

var _ api.PlatformApps = AppsToolset{}

func appID(id string) (uuid.UUID, error) {
	u, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, errors.New("app_id must be a UUID")
	}
	return u, nil
}

func (t AppsToolset) Guide() string { return service.AppGuide }

func (t AppsToolset) Publish(ctx context.Context, c authn.Caller, in api.AppPublish) (api.PublishedApp, error) {
	var id *uuid.UUID
	if in.AppID != "" {
		u, err := appID(in.AppID)
		if err != nil {
			return api.PublishedApp{}, err
		}
		id = &u
	}
	m, err := service.ParseApp(in.Files)
	if err != nil {
		return api.PublishedApp{}, validationText(toolRefusal(err))
	}
	if err := t.checkUses(ctx, c, m); err != nil {
		return api.PublishedApp{}, err
	}
	out, err := t.Svc.PublishApp(ctx, c, id, service.AppFiles{Files: in.Files, Note: in.Note})
	if err != nil {
		return api.PublishedApp{}, validationText(toolRefusal(err))
	}
	return t.published(ctx, c, out)
}

// checkUses refuses an app that names a connection or a tool that is not
// there for whoever publishes it, or a tool that may change something:
// whether it only reads is the tool's to say, not the app's.
func (t AppsToolset) checkUses(ctx context.Context, c authn.Caller, m service.AppManifest) error {
	for _, name := range slices.Sorted(maps.Keys(m.Uses)) {
		reads, err := t.toolsOf(ctx, c, name)
		if err != nil {
			return err
		}
		for _, tool := range m.Uses[name].Read {
			readOnly, ok := reads[tool]
			switch {
			case !ok && name == workspaceSource:
				return fmt.Errorf("app.yaml: uses.%s.read: an app cannot read the workspace with %s", name, tool)
			case !ok:
				return fmt.Errorf("app.yaml: uses.%s.read: the connection has no tool %s", name, tool)
			case !readOnly:
				return fmt.Errorf("app.yaml: uses.%s.read: %s is not marked read-only, and an app can only read", name, tool)
			}
		}
	}
	return nil
}

// toolsOf are the tools behind a name in uses, by whether each only reads.
func (t AppsToolset) toolsOf(ctx context.Context, c authn.Caller, name string) (map[string]bool, error) {
	if name == workspaceSource {
		return t.WorkspaceTools(), nil
	}
	found, err := ConnectorToolsToolset{Svc: t.Svc, Slugs: t.Slugs}.Searchable(ctx, c, &name)
	if err != nil {
		return nil, err
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("app.yaml: uses.%s: %d connections ready to use have this name; tools_search shows their names and ids", name, len(found))
	}
	reads := map[string]bool{}
	for _, tool := range found[0].Tools {
		reads[tool.Name] = tool.Hint == "read-only"
	}
	return reads, nil
}

func (t AppsToolset) UseVersion(ctx context.Context, c authn.Caller, id string, version int) (api.PublishedApp, error) {
	u, err := appID(id)
	if err != nil {
		return api.PublishedApp{}, err
	}
	out, err := t.Svc.UseAppVersion(ctx, c, u, version)
	if err != nil {
		return api.PublishedApp{}, toolRefusal(err)
	}
	return t.published(ctx, c, out)
}

func (t AppsToolset) published(ctx context.Context, c authn.Caller, a service.PublishedApp) (api.PublishedApp, error) {
	slug, err := slugOf(ctx, t.Slugs, c)()
	if err != nil {
		return api.PublishedApp{}, err
	}
	url, err := t.Svc.AppURL(slug, a.ID)
	if err != nil {
		return api.PublishedApp{}, err
	}
	return api.PublishedApp{ID: a.ID, Name: a.Name, Version: a.Version, URL: url}, nil
}

func (t AppsToolset) Source(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error) {
	return t.read(ctx, c, id, t.Svc.AppSource)
}

func (t AppsToolset) Versions(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error) {
	return t.read(ctx, c, id, t.Svc.AppVersions)
}

func (t AppsToolset) read(ctx context.Context, c authn.Caller, id string,
	read func(context.Context, authn.Caller, uuid.UUID) (json.RawMessage, error)) (json.RawMessage, error) {
	u, err := appID(id)
	if err != nil {
		return nil, err
	}
	out, err := read(ctx, c, u)
	if err != nil {
		return nil, toolRefusal(err)
	}
	return out, nil
}
