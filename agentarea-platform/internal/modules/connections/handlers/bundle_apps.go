package handlers

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// BundleApps is what a bundle deploy reads and writes of apps; T is the apps
// toolset over the service in force.
type BundleApps struct{ T func() AppsToolset }

var _ catalogapi.BundleApps = BundleApps{}

func appRefusal(err error) error {
	var invalid *domain.Invalid
	var spec *domain.SpecInvalid
	var forbidden *domain.Forbidden
	switch {
	case errors.As(err, &invalid), errors.As(err, &spec), errors.As(err, &forbidden), errors.Is(err, authz.ErrDenied):
		return &catalogapi.BundleRefusal{Msg: validationText(toolRefusal(err)).Error()}
	}
	return err
}

func (b BundleApps) AppName(ctx context.Context, c authn.Caller, id string) (string, bool, error) {
	return service.BundleMCPs{S: func() *service.Service { return b.T().Svc }}.InstanceName(ctx, c, id)
}

func (b BundleApps) AppProblem(ctx context.Context, c authn.Caller, spec catalogapi.BundleAppSpec) (string, []string, error) {
	m, err := service.ParseApp(spec.Files)
	var invalid *domain.Invalid
	if errors.As(err, &invalid) {
		return invalid.Msg, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	t := b.T()
	var notReady []string
	for _, name := range slices.Sorted(maps.Keys(m.Uses)) {
		use := m.Uses[name]
		if use.Connection != "" {
			return "app.yaml: uses." + name + ".connection: the deploy sets it; name a connection of the bundle in uses instead", nil, nil
		}
		if use.Connection = spec.Connections[name]; use.Connection == "" && name != service.WorkspaceSource {
			continue
		}
		reads, found, err := t.toolsOf(ctx, c, name, use)
		if err != nil {
			return "", nil, err
		}
		if found != 1 {
			notReady = append(notReady, name)
			continue
		}
		if err := readable(name, use, reads); err != nil {
			return err.Error(), nil, nil
		}
	}
	return "", notReady, nil
}

func (b BundleApps) CreateApp(ctx context.Context, c authn.Caller, spec catalogapi.BundleAppSpec) (string, error) {
	return b.publish(ctx, c, nil, spec)
}

func (b BundleApps) UpdateApp(ctx context.Context, c authn.Caller, id string, spec catalogapi.BundleAppSpec) error {
	u, err := uuid.Parse(id)
	if err != nil {
		return catalogapi.ErrBundleEntityGone
	}
	_, err = b.publish(ctx, c, &u, spec)
	var gone *domain.NotFound
	if errors.As(err, &gone) {
		return catalogapi.ErrBundleEntityGone
	}
	return err
}

func (b BundleApps) publish(ctx context.Context, c authn.Caller, id *uuid.UUID, spec catalogapi.BundleAppSpec) (string, error) {
	files, err := service.BindUses(spec.Files, spec.Connections)
	if err != nil {
		return "", appRefusal(err)
	}
	in := service.AppFiles{Files: files, Note: spec.Note}
	if id == nil {
		in.Slug = spec.Key
	}
	out, err := b.T().Svc.PublishApp(ctx, c, id, in)
	return out.ID, appRefusal(err)
}

func (b BundleApps) DeleteApp(ctx context.Context, c authn.Caller, id string) error {
	u, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	return b.T().Svc.DropApp(ctx, c, u)
}
