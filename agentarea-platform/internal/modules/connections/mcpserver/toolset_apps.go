package mcpserver

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

type appIDArgs struct {
	AppID string `json:"app_id"`
}

func appJSON(a connectionsapi.PublishedApp) map[string]any {
	return map[string]any{"app_id": a.ID, "name": a.Name, "version": a.Version, "url": a.URL}
}

// appToolsets are what of the workspace itself an app may read: its work, not
// its rules, people or keys. The screen that runs apps mounts the same ones
// (WORKSPACE_TOOLSETS in the webapp's lib/pages/viewer-tools.ts).
//
//nolint:gochecknoglobals // a fixed list
var appToolsets = []string{"agents", "runs", "task_definitions", "projects", "triggers", "streams", "stream_events", "inbox"}

// AppReads are the tools of appToolsets, by whether each only reads.
func (p Providers) AppReads() map[string]bool {
	out := map[string]bool{}
	for _, s := range p.specs("") {
		if !s.on || !slices.Contains(appToolsets, s.Name) {
			continue
		}
		for method, d := range s.defs() {
			out[s.Name+"_"+method] = d.effect == effectRead
		}
	}
	return out
}

// appRead is a tool that answers with what p reads of one app.
func appRead(title string, read func(context.Context, authn.Caller, string) (json.RawMessage, error)) toolDef {
	return toolDef{title: title, effect: effectRead, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
		in, err := decodeArgs[appIDArgs](args)
		if err != nil {
			return nil, err
		}
		out, err := read(ctx, c, in.AppID)
		if err != nil {
			return nil, connectionNotFound(err)
		}
		return out, nil
	}}
}

// appTools is the apps toolset: apps built from files, each a connection on
// the app runtime.
func appTools(p connectionsapi.PlatformApps) map[string]toolDef {
	return map[string]toolDef{
		"guide": {title: "How to build an app", effect: effectRead, call: func(context.Context, authn.Caller, json.RawMessage) (any, error) {
			return p.Guide(), nil
		}},
		"publish": {title: "Publish an app", effect: effectWrite, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[connectionsapi.AppPublish](args)
			if err != nil {
				return nil, err
			}
			out, err := p.Publish(ctx, c, in)
			if err != nil {
				return nil, connectionNotFound(err)
			}
			return appJSON(out), nil
		}},
		"source":   appRead("Read an app's files", p.Source),
		"versions": appRead("List an app's versions", p.Versions),
		"use_version": {title: "Publish an earlier version", effect: effectWrite, idempotent: true, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				appIDArgs
				Version int `json:"version"`
			}](args)
			if err != nil {
				return nil, err
			}
			out, err := p.UseVersion(ctx, c, in.AppID, in.Version)
			if err != nil {
				return nil, connectionNotFound(err)
			}
			return appJSON(out), nil
		}},
	}
}
