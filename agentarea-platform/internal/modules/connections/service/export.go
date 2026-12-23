package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

var _ api.MCPExports = (*Service)(nil)

// ExportInstances is the instance list the workspace config export reads.
func (s *Service) ExportInstances(ctx context.Context, c authn.Caller) ([]api.ExportInstance, error) {
	rows, _, err := s.listInstances(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]api.ExportInstance, 0, len(rows))
	for _, inst := range rows {
		e := api.ExportInstance{ID: inst.ID, Name: inst.Name, Platform: inst.PlatformManaged(), EnvVars: inst.EnvVars()}
		if !e.Platform {
			spec, ok, err := s.serverSpec(ctx, c.Workspace, inst)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("MCP server spec %s not found", inst.ServerSpecID)
			}
			e.Spec = exportObject(transportSpec(spec, inst))
			e.ContextSigning = inst.JSONSpec["context_signing"] == true
			e.RunOn = inst.RunOn
			if e.Machine, err = s.machineName(ctx, c, inst); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// machineName is the name a bundle finds the machine inst runs on by:
// empty for the platform, and for a machine no bundle can find by its name
// (revoked, gone, sharing its name with another of the workspace's machines,
// or on a deployment without data planes now). An export of such a machine
// says run_on machine without one, which an import refuses until it names one.
func (s *Service) machineName(ctx context.Context, c authn.Caller, inst domain.Instance) (string, error) {
	if inst.DataplaneID == nil || s.d.Machines == nil {
		return "", nil
	}
	name, ok, err := s.d.Machines.Name(ctx, c.Workspace, *inst.DataplaneID)
	if err != nil || !ok {
		return "", err
	}
	ids, err := s.d.Machines.Named(ctx, c.Workspace, name)
	if err != nil {
		return "", err
	}
	if len(ids) != 1 || ids[0] != *inst.DataplaneID {
		return "", nil
	}
	return name, nil
}

// ExportOpenAPIs are the API connections the workspace sees, each with its
// spec when it has no spec URL; secret values are never read.
func (s *Service) ExportOpenAPIs(ctx context.Context, c authn.Caller) ([]api.ExportOpenAPI, error) {
	const page = 500
	var out []api.ExportOpenAPI
	for offset := int32(0); ; offset += page {
		views, err := s.ListConnections(ctx, c, ConnectionFilter{}, page, offset)
		if err != nil {
			return nil, err
		}
		for _, v := range views {
			conn := v.Connection
			e := api.ExportOpenAPI{ID: conn.ID, Name: conn.Name, BaseURL: conn.BaseURL, Platform: conn.PlatformManaged(),
				SpecURL: conn.SpecURL, Variables: conn.URLVariables, Auth: conn.AuthConfigID != nil}
			if conn.Description != nil {
				e.Description = *conn.Description
			}
			if e.Platform {
				out = append(out, e)
				continue
			}
			// A header other than the safe ones is a secret to a bundle, as to a
			// connection written today.
			for _, h := range conn.CustomHeaders {
				e.Headers = append(e.Headers, exportParam(h.Name, h.Secret || BundleOpenAPIs{}.HeaderIsSecret(h.Name), h.Value))
			}
			for _, q := range conn.CustomQuery {
				e.Query = append(e.Query, exportParam(q.Name, q.Secret, q.Value))
			}
			// A spec URL the export cannot ship as it is gives way to the stored spec.
			if conn.SpecURL == nil || strings.ContainsAny(*conn.SpecURL, "?#@") {
				full, ok, err := s.fullConnection(ctx, c.Workspace, uuid.MustParse(conn.ID))
				if err != nil {
					return nil, err
				}
				if ok {
					e.Spec = full.SpecContent
				}
			}
			out = append(out, e)
		}
		if len(views) < page {
			return out, nil
		}
	}
}

func exportParam(name string, secret bool, value *string) api.ExportParam {
	if secret {
		return api.ExportParam{Name: name, Secret: true}
	}
	return api.ExportParam{Name: name, Value: value}
}

// exportObject is a spec as an object with its keys sorted at every level.
func exportObject(m map[string]any) wirejson.Object {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(wirejson.Object, 0, len(keys))
	for _, k := range keys {
		out = append(out, wirejson.Member{Key: k, Value: exportValue(m[k])})
	}
	return out
}

func exportValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return exportObject(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = exportValue(e)
		}
		return out
	}
	return v
}
