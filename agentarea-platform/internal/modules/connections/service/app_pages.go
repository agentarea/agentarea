package service

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/mcpserve"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpclient"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpserver"
)

// appCSS is what every page of an app starts with: the look the app runtime
// gives a screen (mcp-servers/mcp-apps-runtime/scripts/build.ts makes the same
// file; the test holds them together).
//
//go:embed app_page.css
var appCSS string

const (
	appPageMIME = "text/html;profile=mcp-app"
	appPageURI  = "ui://app/"
)

// publishPage publishes files as the next version of an app the platform serves itself.
func (s *Service) publishPage(ctx context.Context, c authn.Caller, inst domain.Instance, files AppFiles) (int, error) {
	by := c.Email
	if by == "" {
		by = "user:" + c.UserID
	}
	version := 0
	err := s.changePage(ctx, c, inst, func(ctx context.Context, tx db.Session, id uuid.UUID) error {
		var err error
		version, err = s.d.AppVersions.Publish(ctx, tx, id, files.Files, files.Note, by, c.UserID, s.d.Now())
		return err
	})
	return version, err
}

func (s *Service) usePageVersion(ctx context.Context, c authn.Caller, inst domain.Instance, version int) error {
	return s.changePage(ctx, c, inst, func(ctx context.Context, tx db.Session, id uuid.UUID) error {
		n, err := strconv.ParseInt(strconv.Itoa(version), 10, 32)
		if err != nil {
			return &domain.Invalid{Msg: "There is no version " + strconv.Itoa(version)}
		}
		ok, err := s.d.AppVersions.Use(ctx, tx, id, int32(n))
		if err == nil && !ok {
			err = &domain.Invalid{Msg: "There is no version " + strconv.Itoa(version)}
		}
		return err
	})
}

// changePage runs change under the instance's lock, so versions are numbered one at a time.
func (s *Service) changePage(ctx context.Context, c authn.Caller, inst domain.Instance, change func(context.Context, db.Session, uuid.UUID) error) error {
	id := uuid.MustParse(inst.ID)
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, tx db.Session) error {
		if _, ok, err := s.d.Instances.Lock(ctx, tx, id); err != nil {
			return err
		} else if !ok {
			return ErrInstanceNotFound()
		}
		return change(ctx, tx, id)
	})
}

func (s *Service) livePage(ctx context.Context, ws scope.Workspace, inst domain.Instance) (domain.AppVersion, bool, error) {
	sess, release, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return domain.AppVersion{}, false, err
	}
	defer release()
	return s.d.AppVersions.Live(ctx, sess, uuid.MustParse(inst.ID))
}

func (s *Service) pageSource(ctx context.Context, c authn.Caller, inst domain.Instance) (json.RawMessage, error) {
	live, ok, err := s.livePage(ctx, c.Workspace, inst)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &domain.Invalid{Msg: "Nothing is published yet"}
	}
	return json.Marshal(map[string]any{"version": live.Version, "note": live.Note, "files": live.Files})
}

func (s *Service) pageVersions(ctx context.Context, c authn.Caller, inst domain.Instance) (json.RawMessage, error) {
	sess, release, err := s.d.DB.Read(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	defer release()
	list, err := s.d.AppVersions.List(ctx, sess, uuid.MustParse(inst.ID))
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(list))
	for i, v := range list {
		out[i] = map[string]any{"version": v.Version, "note": v.Note, "who": v.PublishedBy, "at": v.At, "live": v.Live}
	}
	return json.Marshal(map[string]any{"versions": out})
}

// pageServer is the MCP server of an app the platform serves itself: a tool
// that opens each screen, and the screens. Like a container's, it answers
// whoever reaches it: the caller was checked on the way.
func (s *Service) pageServer(inst domain.Instance) http.Handler {
	return &mcpserver.Endpoint{
		Info: mcpserver.Info{Name: inst.Name, Version: "1", Resources: true}, Log: s.d.Log,
		Backend: func(r *http.Request) (mcpserver.Backend, error) {
			ws, err := scope.NewWorkspace(inst.WorkspaceID, "")
			if err != nil {
				return nil, err
			}
			live, ok, err := s.livePage(r.Context(), ws, inst)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, &mcpserver.Refusal{Msg: "The app has no published version"}
			}
			m, err := ParseApp(live.Files)
			return appPages{m: m, live: live}, err
		},
	}
}

// appTileCSS lines a tile up with the title the dashboard draws above it.
const appTileCSS = "body{padding:4px 14px 12px}"

type appPages struct {
	m    AppManifest
	live domain.AppVersion
}

var _ mcpserver.ResourceBackend = appPages{}

func (a appPages) ListTools(context.Context) ([]mcpserver.Tool, error) {
	tool := func(name, title, page string, extra map[string]any) mcpserver.Tool {
		meta := map[string]any{
			"ui": map[string]any{"resourceUri": appPageURI + page}, mcpclient.BuiltFromFilesMetaKey: true, mcpclient.PageMetaKey: strconv.Itoa(a.live.Version), mcpclient.PageAuthorMetaKey: a.live.AuthorID,
		}
		for k, v := range extra {
			meta[k] = v
		}
		return mcpserver.Tool{Meta: meta, Tool: mcpserve.Tool{
			Name: name, Title: title, Description: a.m.About, InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Annotations: map[string]any{"readOnlyHint": true},
		}}
	}
	open := map[string]any{mcpclient.StandaloneMetaKey: true}
	if tiles := a.m.AllTiles(); len(tiles) > 0 {
		list := make([]any, len(tiles))
		for i, t := range tiles {
			list[i] = map[string]any{"name": t.Name(), "title": t.Title, "size": t.Size, "resourceUri": appPageURI + t.Page, "opens": t.Tool()}
		}
		open[mcpclient.TilesMetaKey] = list
	}
	tools := []mcpserver.Tool{tool(AppOpenTool, a.m.Name, AppIndexFile, open)}
	for _, v := range a.m.Views {
		tools = append(tools, tool(v.Tool(), v.Title, v.Page, nil))
	}
	return tools, nil
}

func (a appPages) CallTool(ctx context.Context, name string, _ json.RawMessage) (any, error) {
	tools, err := a.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tools {
		if t.Name == name {
			return map[string]any{"content": []any{map[string]any{"type": "text", "text": t.Title + "\n" + a.m.About}}}, nil
		}
	}
	return nil, &mcpserver.Refusal{Msg: "The app has no screen " + name}
}

func (a appPages) ListResources(context.Context) ([]json.RawMessage, error) {
	var out []json.RawMessage
	for file := range a.live.Files {
		if file == AppManifestFile {
			continue
		}
		raw, err := json.Marshal(map[string]any{"uri": appPageURI + file, "name": file, "mimeType": appPageMIME})
		if err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, nil
}

func (a appPages) ReadResource(_ context.Context, uri string) (json.RawMessage, bool, error) {
	for file, body := range a.live.Files {
		if file == AppManifestFile || appPageURI+file != uri {
			continue
		}
		css := appCSS
		if slices.ContainsFunc(a.m.AllTiles(), func(t AppTile) bool { return t.Page == file }) {
			css += appTileCSS
		}
		raw, err := json.Marshal(map[string]any{"contents": []any{
			map[string]any{"uri": uri, "mimeType": appPageMIME, "text": a.m.Page(css, body)},
		}})
		return raw, true, err
	}
	return nil, false, nil
}
