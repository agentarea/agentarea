package service

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpclient"
)

// AppGuide is what whoever writes an app's files reads first.
//
//go:embed app_guide.md
var AppGuide string

// The build tools of the app runtime (mcp-servers/mcp-apps-runtime), served
// only to a call whose caller context carries manage.
const (
	appToolPublish    = "app_publish"
	appToolSource     = "app_source"
	appToolVersions   = "app_versions"
	appToolUseVersion = "app_use_version"
)

// ErrNotAnApp is a connection that is not an app built from files.
var ErrNotAnApp = &domain.Invalid{Msg: "This connection is not an app built from files; only apps_publish makes one"}

// AppFiles are the files an app is made of, by name, and what changed in them.
// Slug is what a new app is called in its links; empty takes it from its name.
type AppFiles struct {
	Files map[string]string
	Note  string
	Slug  string
}

// runtimeFiles are the files as the app runtime names them.
type runtimeFiles struct {
	AppYAML    string `json:"app_yaml"`
	ScreenHTML string `json:"screen_html"`
	Note       string `json:"note"`
}

// PublishedApp is an app after a publish.
type PublishedApp struct {
	ID      string
	Slug    *string
	Name    string
	Version int
}

// person is c as the person themselves: for a run, whoever it works for.
func person(c authn.Caller) authn.Caller {
	c.Subject = nil
	return c
}

// PublishApp publishes files as the app id's new version, or, with no id, as
// a new app: a connection, the person's own until they share it, also when an
// agent built it for them. An app with tables runs on the app runtime; one
// without runs nothing, the platform serves its pages. A new app whose files
// are refused leaves no connection behind.
func (s *Service) PublishApp(ctx context.Context, c authn.Caller, id *uuid.UUID, files AppFiles) (PublishedApp, error) {
	m, err := ParseApp(files.Files)
	if err != nil {
		return PublishedApp{}, err
	}
	if id != nil {
		if files.Slug != "" {
			return PublishedApp{}, &domain.Invalid{Msg: "slug is for a new app: the links of a published one do not change"}
		}
		inst, err := s.editableApp(ctx, c, *id)
		if err != nil {
			return PublishedApp{}, err
		}
		if m.KeepsData() != domain.IsContainer(inst.Transport) {
			return PublishedApp{}, &domain.Invalid{Msg: "An app is with tables or without them from its first version: publish this one as a new app"}
		}
		before := inst.Name
		if m.Name != inst.Name {
			if before, err = s.appName(ctx, c, inst); err != nil {
				return PublishedApp{}, err
			}
		}
		version, err := s.publishVersion(ctx, c, inst, files)
		if err != nil {
			return PublishedApp{}, err
		}
		if inst, err = s.followName(ctx, c, inst, before, m.Name); err != nil {
			return PublishedApp{}, err
		}
		return s.published(ctx, c, inst, version, "mcp_instance.app_publish")
	}
	spec := map[string]any{"type": domain.TransportPage}
	if m.KeepsData() {
		spec = map[string]any{
			"type": domain.TransportDocker, "image": domain.AppImage,
			domain.StorageSpecKey: map[string]any{"enabled": true}, domain.ContextSpecKey: map[string]any{"enabled": true},
		}
	}
	v, err := s.CreateInstance(ctx, c, InstanceCreate{
		Name: m.Name, JSONSpec: spec, Page: !m.KeepsData(),
		// An empty app has no tools yet; published verifies it once it has.
		VerifiedByCaller: true, OwnedByPerson: true, SlugBase: appSlug(files.Slug, m.Name),
	})
	if err != nil {
		return PublishedApp{}, err
	}
	version, err := s.publishVersion(ctx, c, v.Instance, files)
	if err == nil && c.ActsAsAgent() {
		err = s.letAgentEdit(ctx, c, v.Instance.ID)
	}
	if err != nil {
		if derr := s.dropApp(context.WithoutCancel(ctx), person(c), v.Instance); derr != nil {
			s.d.Log.ErrorContext(ctx, "an app whose first publish failed was not deleted", "instance_id", v.Instance.ID, "error", derr)
		}
		return PublishedApp{}, err
	}
	return s.published(ctx, c, v.Instance, version, "mcp_instance.app_publish")
}

// appSlug is what a new app is called in its links: asked, or its name when
// nothing is asked. "app" when neither has a Latin letter or a digit, and never
// what /connections/{id} reads as something else: an id, or its own route.
func appSlug(asked, name string) string {
	if asked == "" {
		asked = name
	}
	slug := scope.EntitySlug(asked)
	switch {
	case slug == scope.EntitySlugFallback:
		return "app"
	case scope.IsUUIDShaped(slug), slug == "tool-policies":
		return "app-" + slug
	}
	return slug
}

// appName is the name the app's live version gives itself.
func (s *Service) appName(ctx context.Context, c authn.Caller, inst domain.Instance) (string, error) {
	raw, err := s.sourceOf(ctx, c, inst)
	if err != nil {
		return "", err
	}
	var live struct {
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(raw, &live); err != nil {
		return "", err
	}
	m, err := ParseApp(live.Files)
	return m.Name, err
}

// followName renames the app's connection from before, what the last version
// called itself, to now. A connection a person renamed keeps their name.
func (s *Service) followName(ctx context.Context, c authn.Caller, inst domain.Instance, before, now string) (domain.Instance, error) {
	if inst.Name != before || now == before {
		return inst, nil
	}
	v, err := s.UpdateInstance(ctx, c, uuid.MustParse(inst.ID), InstancePatchIn{Name: &now})
	return v.Instance, err
}

// DropApp deletes the app id with everything it was made of.
func (s *Service) DropApp(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	inst, err := s.GetInstance(ctx, c, id)
	if err != nil {
		return err
	}
	return s.dropApp(ctx, c, inst)
}

// letAgentEdit lets the agent that built an app publish its next versions. It
// gives no use of the app: anyone who may run the agent would reach the
// person's data through it.
func (s *Service) letAgentEdit(ctx context.Context, c authn.Caller, id string) error {
	w, err := s.instanceGraphWriter()
	if err != nil {
		return err
	}
	return authz.GrantResourceOwner(ctx, w, id, c.Workspace.ID(), c.GraphSubject(), []string{authz.RelReader, authz.RelWriter})
}

// dropApp deletes a connection PublishApp made and the server it made for it.
func (s *Service) dropApp(ctx context.Context, c authn.Caller, inst domain.Instance) error {
	if err := s.DeleteInstance(ctx, c, uuid.MustParse(inst.ID)); err != nil {
		return err
	}
	return s.DeleteSpec(ctx, c, inst.ServerSpecID)
}

func (s *Service) publishVersion(ctx context.Context, c authn.Caller, inst domain.Instance, files AppFiles) (int, error) {
	if inst.Transport == domain.TransportPage {
		return s.publishPage(ctx, c, inst, files)
	}
	args, err := json.Marshal(runtimeFiles{AppYAML: files.Files[AppManifestFile], ScreenHTML: files.Files[AppIndexFile], Note: files.Note})
	if err != nil {
		return 0, err
	}
	raw, err := s.buildTool(ctx, c, inst, appToolPublish, args)
	if err != nil {
		return 0, err
	}
	var out struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return 0, fmt.Errorf("read the app runtime's answer: %w", err)
	}
	return out.Version, nil
}

// UseAppVersion publishes an earlier version of the app again.
func (s *Service) UseAppVersion(ctx context.Context, c authn.Caller, id uuid.UUID, version int) (PublishedApp, error) {
	inst, err := s.editableApp(ctx, c, id)
	if err != nil {
		return PublishedApp{}, err
	}
	before, err := s.appName(ctx, c, inst)
	if err != nil {
		return PublishedApp{}, err
	}
	if inst.Transport == domain.TransportPage {
		err = s.usePageVersion(ctx, c, inst, version)
	} else {
		_, err = s.buildTool(ctx, c, inst, appToolUseVersion, json.RawMessage(fmt.Sprintf(`{"version":%d}`, version)))
	}
	if err != nil {
		return PublishedApp{}, err
	}
	now, err := s.appName(ctx, c, inst)
	if err != nil {
		return PublishedApp{}, err
	}
	if inst, err = s.followName(ctx, c, inst, before, now); err != nil {
		return PublishedApp{}, err
	}
	return s.published(ctx, c, inst, version, "mcp_instance.app_use_version")
}

// AppSource is the app's published version: its number, note and files by name.
func (s *Service) AppSource(ctx context.Context, c authn.Caller, id uuid.UUID) (json.RawMessage, error) {
	inst, err := s.editableApp(ctx, c, id)
	if err != nil {
		return nil, err
	}
	return s.sourceOf(ctx, c, inst)
}

func (s *Service) sourceOf(ctx context.Context, c authn.Caller, inst domain.Instance) (json.RawMessage, error) {
	if inst.Transport == domain.TransportPage {
		return s.pageSource(ctx, c, inst)
	}
	raw, err := s.buildTool(ctx, c, inst, appToolSource, json.RawMessage(`{}`))
	if err != nil {
		return nil, err
	}
	var live struct {
		Version int `json:"version"`
		runtimeFiles
	}
	if err := json.Unmarshal(raw, &live); err != nil {
		return nil, fmt.Errorf("read the app runtime's answer: %w", err)
	}
	return json.Marshal(map[string]any{"version": live.Version, "note": live.Note,
		"files": map[string]string{AppManifestFile: live.AppYAML, AppIndexFile: live.ScreenHTML}})
}

// AppVersions is the app's versions, newest first.
func (s *Service) AppVersions(ctx context.Context, c authn.Caller, id uuid.UUID) (json.RawMessage, error) {
	inst, err := s.editableApp(ctx, c, id)
	if err != nil {
		return nil, err
	}
	if inst.Transport == domain.TransportPage {
		return s.pageVersions(ctx, c, inst)
	}
	return s.buildTool(ctx, c, inst, appToolVersions, json.RawMessage(`{}`))
}

// editableApp is the app id, which the caller must be able to edit: its files
// decide what everyone who opens it sees and runs. An agent edits it only for
// a person who may edit it themselves.
func (s *Service) editableApp(ctx context.Context, c authn.Caller, id uuid.UUID) (domain.Instance, error) {
	it, err := s.readableItem(ctx, c, id)
	if err != nil {
		return domain.Instance{}, err
	}
	if err := s.RequireConnectionEdit(ctx, c, id); err != nil {
		return domain.Instance{}, err
	}
	if c.ActsAsAgent() {
		if err := s.RequireConnectionEdit(ctx, person(c), id); err != nil {
			return domain.Instance{}, err
		}
	}
	if it.Instance == nil {
		return domain.Instance{}, ErrNotAnApp
	}
	inst := it.Instance.Instance
	if inst.Transport == domain.TransportPage {
		return inst, nil
	}
	spec, ok, err := s.serverSpec(ctx, c.Workspace, inst)
	if err != nil {
		return domain.Instance{}, err
	}
	if !ok || inst.Transport != domain.TransportDocker || transportSpec(spec, inst)["image"] != domain.AppImage {
		return domain.Instance{}, ErrNotAnApp
	}
	return inst, nil
}

// buildTool calls one of the app runtime's build tools for a caller who may
// edit the app, and returns its structured answer.
func (s *Service) buildTool(ctx context.Context, c authn.Caller, inst domain.Instance, tool string, args json.RawMessage) (json.RawMessage, error) {
	up, err := s.UpstreamFor(ctx, c.Workspace, inst, &CallerContext{UserID: c.UserID, UserEmail: c.Email, ClientID: c.ClientID, Tool: tool, Manage: true})
	if err != nil {
		return nil, err
	}
	var arguments map[string]any
	if err := decodeUseNumber(args, &arguments); err != nil {
		return nil, err
	}
	res, err := withClient(ctx, up, func(cl *mcpclient.Client) (*mcpclient.CallResult, error) {
		return cl.CallTool(ctx, mcpclient.Call{Name: tool, Arguments: arguments})
	})
	if err != nil {
		return nil, fmt.Errorf("the app runtime did not answer: %w", err)
	}
	if res.IsError {
		return nil, &domain.Invalid{Msg: contentText(res.Content)}
	}
	return json.Marshal(res.StructuredContent)
}

// published records that version of the app is live and stores the tools it serves now.
func (s *Service) published(ctx context.Context, c authn.Caller, inst domain.Instance, version int, action string) (PublishedApp, error) {
	if err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, tx db.Session) error {
		return s.auditWrite(ctx, tx, c, action, "mcp_instance", inst.ID)
	}); err != nil {
		return PublishedApp{}, err
	}
	_, v, err := s.DiscoverInstanceTools(ctx, c.Workspace, uuid.MustParse(inst.ID))
	if err != nil {
		return PublishedApp{}, err
	}
	if v.Status != domain.VerifySucceeded {
		msg := "not verified"
		if v.Error != nil {
			msg = v.Error.Message
		}
		return PublishedApp{}, &domain.Invalid{Msg: fmt.Sprintf("Version %d of the app %s is published, but its tools could not be read: %s", version, inst.ID, msg)}
	}
	return PublishedApp{ID: inst.ID, Slug: inst.Slug, Name: inst.Name, Version: version}, nil
}

func contentText(content []map[string]any) string {
	var parts []string
	for _, block := range content {
		if t, ok := block["text"].(string); ok && t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

// AppURL is the page the app opens on, in the workspace of that slug.
func (s *Service) AppURL(workspace string, a PublishedApp) (string, error) {
	base := strings.TrimRight(s.d.AppURL, "/")
	if base == "" {
		return "", errors.New("AGENTAREA_APP_URL is not set: an app's link has no page to point at")
	}
	ref := a.ID
	if a.Slug != nil {
		ref = *a.Slug
	}
	return base + "/w/" + workspace + "/apps/" + ref + "/open", nil
}
