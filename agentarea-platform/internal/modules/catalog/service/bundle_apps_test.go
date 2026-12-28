package service

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

type fakeBundleApps struct {
	log   *deployLog
	names map[string]string
	n     int
	// problem and notReady are what the plan is told of any app.
	problem  string
	notReady []string
	// asked are the connections of the apps the plan checked.
	asked []map[string]string
}

func (f *fakeBundleApps) AppName(_ context.Context, _ authn.Caller, id string) (string, bool, error) {
	n, ok := f.names[id]
	return n, ok, nil
}

func (f *fakeBundleApps) AppProblem(_ context.Context, _ authn.Caller, s catalogapi.BundleAppSpec) (string, []string, error) {
	f.asked = append(f.asked, s.Connections)
	return f.problem, f.notReady, nil
}

func appText(s catalogapi.BundleAppSpec) string {
	return fmt.Sprintf("%v conn%v index=%q note=%q", slices.Sorted(maps.Keys(s.Files)), s.Connections, s.Files["index.html"], s.Note)
}

func (f *fakeBundleApps) CreateApp(_ context.Context, _ authn.Caller, s catalogapi.BundleAppSpec) (string, error) {
	f.n++
	id := fmt.Sprintf("app-%d", f.n)
	f.names[id] = id
	f.log.add("create app %s %s", id, appText(s))
	return id, nil
}

func (f *fakeBundleApps) UpdateApp(_ context.Context, _ authn.Caller, id string, s catalogapi.BundleAppSpec) error {
	if _, ok := f.names[id]; !ok {
		return catalogapi.ErrBundleEntityGone
	}
	f.log.add("update app %s %s", id, appText(s))
	return nil
}

func (f *fakeBundleApps) DeleteApp(_ context.Context, _ authn.Caller, id string) error {
	delete(f.names, id)
	f.log.add("delete app %s", id)
	return nil
}

const pulseManifest = "name: Shop pulse\nabout: Orders and errors\nuses:\n  crm: {why: Shows orders, read: [listOrders]}\n" +
	"  agentarea: {why: Shows tasks, read: [runs_list]}\n"

func appFiles() StrPairs {
	return StrPairs{
		{EntryFile, "schema_version: 2\nname: shop\nconnections: {include: ./connections/*.yaml}\napps: {include: ./apps/**}\n" +
			"projects:\n  owners: {apps: [pulse], connections: [crm]}\n"},
		{"connections/crm.yaml", "kind: openapi\nname: crm\nbase_url: https://crm.example\nspec_url: https://crm.example/openapi.json\n"},
		{"apps/pulse/app.yaml", pulseManifest},
		{"apps/pulse/index.html", "<p>1</p>"},
	}
}

func loadApps(t *testing.T, files StrPairs) Bundle {
	t.Helper()
	b, issues, err := LoadBundleFolder(files)
	if err != nil || len(issues) != 0 {
		t.Fatalf("issues = %+v, err = %v", issues, err)
	}
	return b
}

func TestLoadAppsFromAFolder(t *testing.T) {
	b := loadApps(t, appFiles())
	want := []BundleApp{{Key: "pulse", Name: "Shop pulse", Files: StrPairs{{"app.yaml", pulseManifest}, {"index.html", "<p>1</p>"}}}}
	if !reflect.DeepEqual(b.Apps, want) {
		t.Fatalf("apps = %+v", b.Apps)
	}
	if got := b.Apps[0].uses(); !reflect.DeepEqual(got, []string{"crm"}) {
		t.Errorf("uses = %v", got)
	}
	var c checker
	again, ok := bundleFrom(&c, b.Dump(), nil)
	if !ok || !reflect.DeepEqual(again.Apps, b.Apps) || !reflect.DeepEqual(again.Projects[0].Apps, []string{"pulse"}) {
		t.Fatalf("a dumped bundle reads as %+v (%v)", again, c.errs)
	}
	for name, c := range map[string]struct {
		files StrPairs
		want  string
	}{
		"no name":          {with(appFiles(), "apps/pulse/app.yaml", "about: x\n"), "name is required"},
		"an app in an app": {with(appFiles(), "apps/pulse/week/app.yaml", "name: Week\n"), "app directory apps/pulse/week is inside app directory apps/pulse"},
		"inline":           {with(appFiles(), EntryFile, "schema_version: 2\nname: shop\napps: {pulse: {about: x}}\n"), "an app is a directory of files"},
		"bad key": {StrPairs{{EntryFile, "schema_version: 2\nname: shop\napps: {include: ./apps/*/app.yaml}\n"},
			{"apps/1st/app.yaml", "name: First\n"}}, "app name '1st' must match"},
	} {
		if _, _, err := LoadBundleFolder(c.files); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestAppPlanChecksConnectionsAndFiles(t *testing.T) {
	f := newDeployFixture(t)
	plan := func(files StrPairs) ImportPreview {
		t.Helper()
		b := loadApps(t, files)
		p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, shapes: fakeShapes{}, supplied: wirejson.Object{}}).analyze(t.Context(), &b)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := plan(appFiles())
	for _, e := range p.Entities {
		if e.Kind == KindApp && (e.Status != StatusWillCreate || e.Name != "Shop pulse" || *e.Detail != "reads crm") {
			t.Errorf("app = %+v", e)
		}
	}
	if got := blockMessages(p); len(got) != 0 {
		t.Fatalf("blocks = %q", got)
	}
	if want := []map[string]string{{"crm": ""}}; !reflect.DeepEqual(f.apps.asked, want) {
		t.Errorf("a connection this deploy creates was checked as %v", f.apps.asked)
	}
	p = plan(with(appFiles(), "apps/pulse/app.yaml", strings.Replace(pulseManifest, "crm:", "sales:", 1)))
	if got := blockMessages(p); len(got) != 1 || !strings.Contains(got[0], "app 'pulse' uses unknown connection 'sales'") {
		t.Fatalf("blocks = %q", got)
	}
	f.apps.problem = "index.html is missing"
	if got := blockMessages(plan(appFiles())); !reflect.DeepEqual(got, []string{"app 'pulse': index.html is missing"}) {
		t.Fatalf("blocks = %q", got)
	}
	f.apps.problem, f.apps.notReady = "", []string{"crm"}
	p = plan(appFiles())
	warned := slices.ContainsFunc(p.Issues, func(i PreviewIssue) bool {
		return strings.Contains(i.Message, "app 'pulse' reads 'crm', which is not ready")
	})
	if len(blockMessages(p)) != 0 || !warned {
		t.Fatalf("issues = %+v", p.Issues)
	}
}

func TestAppInstallAndRedeploy(t *testing.T) {
	f := newDeployFixture(t)
	b := loadApps(t, appFiles())
	apps := func() []string {
		var out []string
		for _, c := range f.log.calls {
			if strings.Contains(c, "app") {
				out = append(out, c)
			}
		}
		f.log.calls = nil
		return out
	}
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	crm := ""
	for _, e := range res.Entities {
		if e.Kind == KindOpenAPI {
			crm = *e.ID
		}
	}
	members := fmt.Sprintf("conn[%s]", strings.Join(slices.Sorted(slices.Values([]string{crm, "app-1"})), ","))
	want := []string{
		fmt.Sprintf(`create app app-1 [app.yaml index.html] conn%v index="<p>1</p>" note="Deployed with shop"`, map[string]string{"crm": crm}),
		"create project project-1 owners agents[] " + members + " skills[]",
	}
	if got := apps(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
	redeploy := func(b Bundle) {
		t.Helper()
		in := &bundleInstaller{w: f.w, approved: map[entityRef]bool{{KindApp, "pulse"}: true}}
		if _, err := in.install(context.Background(), &b, wirejson.Object{}, &priorInstall{bundle: loadApps(t, appFiles()), result: res}, nil); err != nil {
			t.Fatal(err)
		}
	}
	redeploy(b)
	if got := apps(); len(got) != 0 {
		t.Fatalf("the same files published again: %q", got)
	}
	redeploy(loadApps(t, with(appFiles(), "apps/pulse/index.html", "<p>2</p>")))
	want = []string{fmt.Sprintf(`update app app-1 [app.yaml index.html] conn%v index="<p>2</p>" note="Deployed with shop"`, map[string]string{"crm": crm})}
	if got := apps(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
	if last := f.edits[len(f.edits)-1]; last != "mcp_instance:app-1" {
		t.Errorf("edit checks = %v", f.edits)
	}
}
