package handlers

import (
	"context"
	"encoding/json"
	"errors"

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
}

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
	out, err := t.Svc.PublishApp(ctx, c, id, service.AppFiles{AppYAML: in.AppYAML, ScreenHTML: in.ScreenHTML, Note: in.Note})
	if err != nil {
		return api.PublishedApp{}, validationText(toolRefusal(err))
	}
	return t.published(ctx, c, out)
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
