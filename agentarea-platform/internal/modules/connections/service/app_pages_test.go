package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpclient"
)

const releasesApp = `name: Releases
about: What came out this week
uses:
  github: { why: Show the releases, read: [list_releases] }
views:
  - { page: week.html, title: By week }
tiles:
  - { page: count.html, title: This week, size: small }
  - { page: latest.html, title: Latest, size: medium, opens: week.html }
`

func releases(index string) AppFiles {
	return AppFiles{Note: "n", Files: map[string]string{
		AppManifestFile: releasesApp, AppIndexFile: index, "week.html": "<p>week</p>", "count.html": "<b>3</b>", "latest.html": "<b>v1</b>",
	}}
}

// An app without tables runs nothing: publishing it starts no server, and its
// screens are answered by the platform itself.
func TestAnAppWithoutTablesIsServedByThePlatform(t *testing.T) {
	f, fake := newAppFixture(t)
	ctx := context.Background()
	app, err := f.svc.PublishApp(ctx, f.c, nil, releases("<h1>one</h1>"))
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(app.ID)
	inst, err := f.svc.instanceIn(ctx, f.c.Workspace, id)
	if err != nil {
		t.Fatal(err)
	}
	if inst.Transport != domain.TransportPage || inst.Verification.Status != domain.VerifySucceeded || len(fake.calls) != 0 {
		t.Fatalf("transport %s, verification %+v, runtime calls %v", inst.Transport, inst.Verification, fake.calls)
	}
	tools := map[string]map[string]any{}
	for _, tool := range domain.ToolMaps(inst.Tools) {
		meta, _ := tool["_meta"].(map[string]any)
		tools[tool["name"].(string)] = meta
	}
	if open := tools["open"]; open[mcpclient.StandaloneMetaKey] != true || !reflect.DeepEqual(open[mcpclient.TilesMetaKey], []any{
		map[string]any{"name": "count", "title": "This week", "size": "small", "resourceUri": "ui://app/count.html", "opens": "open"},
		map[string]any{"name": "latest", "title": "Latest", "size": "medium", "resourceUri": "ui://app/latest.html", "opens": "week"},
	}) || open[mcpclient.PageMetaKey] != "1" || open[mcpclient.PageAuthorMetaKey] != f.c.UserID {
		t.Fatalf("open: %v", open)
	}
	if week := tools["week"]; week == nil || week[mcpclient.StandaloneMetaKey] != nil || len(tools) != 2 {
		t.Fatalf("tools: %v", tools)
	}
	page := func(uri string) string {
		t.Helper()
		up, err := f.svc.UpstreamFor(ctx, f.c.Workspace, inst, nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := withClient(ctx, up, func(cl *mcpclient.Client) (json.RawMessage, error) {
			return cl.Request(ctx, "resources/read", map[string]any{"uri": uri})
		})
		if err != nil {
			t.Fatal(err)
		}
		var out struct {
			Contents []struct{ MimeType, Text string }
		}
		if err := json.Unmarshal(raw, &out); err != nil || len(out.Contents) != 1 || out.Contents[0].MimeType != appPageMIME {
			t.Fatalf("%s: %s %v", uri, raw, err)
		}
		return out.Contents[0].Text
	}
	html := page("ui://app/index.html")
	if !strings.Contains(html, `id="agentarea">{"reads":{"github":["list_releases"]},"why":{"github":"Show the releases"}}</script>`) || !strings.Contains(html, "<h1>one</h1>") {
		t.Fatalf("index: %s", html)
	}
	if strings.Contains(html, appTileCSS) || !strings.Contains(page("ui://app/count.html"), appTileCSS) {
		t.Fatal("the styles of a tile are a tile's alone")
	}

	if again, err := f.svc.PublishApp(ctx, f.c, &id, releases("<h1>two</h1>")); err != nil || again.Version != 2 {
		t.Fatalf("second publish %+v, %v", again, err)
	}
	if !strings.Contains(page("ui://app/index.html"), "<h1>two</h1>") {
		t.Fatal("the second version is not the live one")
	}
	if _, err := f.svc.UseAppVersion(ctx, f.c, id, 1); err != nil {
		t.Fatal(err)
	}
	var source struct {
		Version int
		Files   map[string]string
	}
	raw, err := f.svc.AppSource(ctx, f.c, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &source); err != nil || source.Version != 1 || source.Files[AppIndexFile] != "<h1>one</h1>" || source.Files[AppManifestFile] != releasesApp {
		t.Fatalf("source %s, %v", raw, err)
	}
	if _, err := f.svc.UseAppVersion(ctx, f.c, id, 9); err == nil {
		t.Fatal("a version that is not there was published")
	}
	if raw, err := f.svc.AppSource(ctx, f.c, id); err != nil || !strings.Contains(string(raw), `"version":1`) {
		t.Fatalf("a refused version took the live one away: %s, %v", raw, err)
	}
	if raw, err := f.svc.AppVersions(ctx, f.c, id); err != nil || strings.Count(string(raw), `"live":true`) != 1 || strings.Count(string(raw), `"version":`) != 2 {
		t.Fatalf("versions %s, %v", raw, err)
	}
	if _, err := f.svc.PublishApp(ctx, f.c, &id, appOf(goodApp, "<p></p>")); err == nil {
		t.Fatal("an app of pages took tables")
	}
}

func TestOnlyPublishingMakesAnAppOfPages(t *testing.T) {
	f, _ := newAppFixture(t)
	_, err := f.svc.CreateInstance(context.Background(), f.c, InstanceCreate{Name: "x", JSONSpec: map[string]any{"type": domain.TransportPage}})
	var refused *domain.SpecInvalid
	if !errors.As(err, &refused) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseAppSaysWhatIsWrong(t *testing.T) {
	head := "name: A\nabout: b\n"
	index := map[string]string{AppIndexFile: "<p></p>"}
	for name, c := range map[string]struct {
		yaml  string
		files map[string]string
		want  string
	}{
		"no file":          {"", index, "app.yaml is missing"},
		"unknown key":      {head + "server: x\n", index, "server"},
		"no about":         {"name: A\n", index, "about is missing"},
		"no index":         {head, nil, "index.html is missing"},
		"use without why":  {head + "uses: { github: { read: [a] } }\n", index, "uses.github.why"},
		"use without read": {head + "uses: { github: { why: x } }\n", index, "uses.github.read"},
		"change":           {head + "uses: { github: { why: x, read: [a], change: [b] } }\n", index, "change"},
		"tile not there":   {head + "tile: tile.html\n", index, "tile.html is missing"},
		"tile elsewhere":   {head + "tile: ../tile.html\n", index, "not a page name"},
		"tile is index":    {head + "tile: index.html\n", index, "already a screen"},
		"tile and tiles":   {head + "tile: a.html\ntiles: [{ page: b.html, title: B, size: small }]\n", index, "not both"},
		"tile no title":    {head + "tiles: [{ page: b.html, size: small }]\n", index, "has no title"},
		"tile size":        {head + "tiles: [{ page: b.html, title: B, size: wide }]\n", index, "small, medium or large"},
		"tile to nowhere":  {head + "tiles: [{ page: b.html, title: B, size: small, opens: c.html }]\n", index, "not a screen in views"},
		"view called open": {head + "views: [{ page: open.html, title: O }]\n", index, "taken by index.html"},
		"extra file":       {head, map[string]string{AppIndexFile: "<p></p>", "b.html": "<p></p>"}, "b.html is not a file"},
		"tables and uses":  {goodApp + "tile: tile.html\n", index, "an app with tables"},
		"reminders alone":  {head + "reminders: { a: {} }\n", index, "reminders need tables"},
	} {
		files := map[string]string{AppManifestFile: c.yaml}
		for k, v := range c.files {
			files[k] = v
		}
		if _, err := ParseApp(files); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestASingleTileIsMediumAndNamedAfterTheApp(t *testing.T) {
	m, err := ParseApp(map[string]string{AppManifestFile: "name: A\nabout: b\ntile: t.html\n", AppIndexFile: "<p></p>", "t.html": "<p></p>"})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.AllTiles(); len(got) != 1 || got[0] != (AppTile{Page: "t.html", Title: "A", Size: "medium"}) {
		t.Fatalf("tiles %+v", got)
	}
}

func TestBindUsesPointsNamesAtConnections(t *testing.T) {
	files := releases("<p></p>").Files
	bound, err := BindUses(files, map[string]string{"github": "c-1", "other": "c-2"})
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseApp(bound)
	if err != nil {
		t.Fatal(err)
	}
	if use := m.Uses["github"]; use.Target("github") != "c-1" || use.Why != "Show the releases" || len(m.Uses) != 1 {
		t.Fatalf("uses %+v", m.Uses)
	}
	if !strings.Contains(m.Page("", ""), `"connections":{"github":"c-1"}`) {
		t.Fatalf("page %s", m.Page("", ""))
	}
	if files[AppManifestFile] != releasesApp {
		t.Fatal("the author's files changed")
	}
	plain, err := ParseApp(files)
	if err != nil {
		t.Fatal(err)
	}
	if use := plain.Uses["github"]; use.Target("github") != "github" || strings.Contains(plain.Page("", ""), `"connections"`) {
		t.Fatalf("an app that names no connection: %+v", plain.Uses)
	}
}

// A new version may rename the app; a name a person gave it stays.
func TestAnAppFollowsItsNameUntilAPersonRenamesIt(t *testing.T) {
	f, _ := newAppFixture(t)
	ctx := context.Background()
	named := func(name string) AppFiles {
		app := releases("<p></p>")
		app.Files[AppManifestFile] = strings.Replace(releasesApp, "name: Releases", "name: "+name, 1)
		return app
	}
	app, err := f.svc.PublishApp(ctx, f.c, nil, named("Releases"))
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(app.ID)
	nameIs := func(want string) {
		t.Helper()
		inst, err := f.svc.instanceIn(ctx, f.c.Workspace, id)
		if err != nil || inst.Name != want {
			t.Fatalf("name %q, want %q (%v)", inst.Name, want, err)
		}
	}
	if _, err := f.svc.PublishApp(ctx, f.c, &id, named("Weekly")); err != nil {
		t.Fatal(err)
	}
	nameIs("Weekly")
	mine := "Mine"
	if _, err := f.svc.UpdateInstance(ctx, f.c, id, InstancePatchIn{Name: &mine}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PublishApp(ctx, f.c, &id, named("Monthly")); err != nil {
		t.Fatal(err)
	}
	nameIs("Mine")
}

// What an app declares cannot close the script it is declared in.
func TestAPagesDeclarationStaysInItsScript(t *testing.T) {
	m := AppManifest{Lang: "en", Uses: map[string]AppUse{"</script><b>": {Read: []string{"a"}}}}
	if html := m.Page("", ""); strings.Contains(html, "</script><b>") {
		t.Fatal(html)
	}
}

// The runtime's screens and the platform's pages look the same.
func TestAppPagesLookAsTheRuntimesScreens(t *testing.T) {
	read := func(path string) string {
		raw, err := os.ReadFile("../../../../../mcp-servers/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	variables := regexp.MustCompile(`(?s)\n(:root \{.*?\n\})`).FindStringSubmatch(read("mcp-apps-kit/theme.css"))
	if variables == nil || variables[1]+"\n"+read("mcp-apps-runtime/browser/base.css") != appCSS {
		t.Fatal("app_page.css is not the :root block of mcp-apps-kit/theme.css followed by mcp-apps-runtime/browser/base.css")
	}
}

func TestAnAppOpensByItsSlug(t *testing.T) {
	f, _ := newAppFixture(t)
	f.svc.d.AppURL = "https://app.example.com/"
	ctx := context.Background()
	publish := func(name, slug string) PublishedApp {
		t.Helper()
		app, err := f.svc.PublishApp(ctx, f.c, nil, AppFiles{Slug: slug, Files: map[string]string{
			AppManifestFile: "name: " + name + "\nabout: b\n", AppIndexFile: "<p></p>",
		}})
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	first := publish("Shop pulse", "")
	for want, app := range map[string]PublishedApp{
		"shop-pulse": first, "shop-pulse-2": publish("Shop pulse", ""), "app": publish("Пульт", ""), "pult": publish("Пульт", "Pult"),
	} {
		if app.Slug == nil || *app.Slug != want {
			t.Errorf("%s: slug %v, want %s", app.Name, app.Slug, want)
		}
	}
	if url, err := f.svc.AppURL("ws", first); err != nil || url != "https://app.example.com/w/ws/apps/shop-pulse/open" {
		t.Fatalf("url %s, %v", url, err)
	}
	id := uuid.MustParse(first.ID)
	renamed := AppFiles{Files: map[string]string{AppManifestFile: "name: Pulse\nabout: b\n", AppIndexFile: "<p></p>"}}
	if app, err := f.svc.PublishApp(ctx, f.c, &id, renamed); err != nil || app.Name != "Pulse" || *app.Slug != "shop-pulse" {
		t.Fatalf("renamed %+v, %v", app, err)
	}
	renamed.Slug = "pulse"
	var inv *domain.Invalid
	if _, err := f.svc.PublishApp(ctx, f.c, &id, renamed); !errors.As(err, &inv) {
		t.Fatalf("a published app took a new slug: %v", err)
	}
	for _, ref := range []string{"shop-pulse", first.ID} {
		if it, err := f.svc.ItemRef(ctx, f.c, ref); err != nil || it.Instance.Instance.ID != first.ID {
			t.Fatalf("%s: %+v, %v", ref, it, err)
		}
	}
	var gone *domain.NotFound
	if _, err := f.svc.ItemRef(ctx, f.c, "nothing"); !errors.As(err, &gone) {
		t.Fatalf("an unknown slug: %v", err)
	}
	f.graph.denied = map[string]bool{first.ID: true}
	if _, err := f.svc.ItemRef(ctx, f.c, "shop-pulse"); !errors.As(err, &gone) {
		t.Fatalf("an app the caller may not read: %v", err)
	}
}

func TestAnAppSlugNeverReadsAsSomethingElse(t *testing.T) {
	for _, name := range []string{"0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f", "tool-policies"} {
		if got := appSlug("", name); got != "app-"+name {
			t.Errorf("slug %s", got)
		}
	}
}
