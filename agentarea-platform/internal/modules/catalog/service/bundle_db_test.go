package service

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/store"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

type noModels struct{}

func (noModels) Model(context.Context, modelsapi.Principal, string) (modelsapi.ResolvedModel, error) {
	return modelsapi.ResolvedModel{}, modelsapi.ErrNotFound
}

func TestBundleInstallRecordsAndRedeploysByDigest(t *testing.T) {
	pools := openSyncDB(t)
	f := newDeployFixture(t)
	id := "bt-" + uuid.NewString()[:8]
	w, err := scope.NewWorkspace(id, id)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBundles(BundleDeps{DB: pools, Agents: f.agents, MCPs: fakeBundleMCPs{}, OpenAPIs: f.openapis, Triggers: f.triggers, Streams: f.streams, Tasks: f.tasks, Projects: f.projects, Apps: f.apps, Files: f.files, Rules: f.rules, Members: fakeMembers{},
		Models: noModels{}, ModelNames: demoModels(), Log: slog.New(slog.DiscardHandler),
		Admin:   func(context.Context) error { return nil },
		MayEdit: func(context.Context, authn.Caller, string, string) (bool, error) { return true, nil }})
	if err != nil {
		t.Fatal(err)
	}
	ctx := authn.WithCaller(context.Background(), authn.Caller{Principal: authn.Principal{UserID: "u"}, Workspace: w})

	first, err := b.AnalyzeText(ctx, demoBundle, demoValues(), BundleTarget{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := b.Install(ctx, first.Bundle, demoValues(), *first.PlanDigest, BundleTarget{})
	if err != nil {
		t.Fatal(err)
	}
	if res.InstalledBundleID == nil {
		t.Fatal("no installed_bundle_id")
	}

	into := BundleTarget{Into: res.InstalledBundleID}
	again, err := b.AnalyzeText(ctx, demoBundle, demoValues(), into)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range again.Entities {
		if e.Status != StatusUnchanged {
			t.Errorf("replan %s:%s = %s", e.Kind, e.Key, e.Status)
		}
	}

	changed, err := b.AnalyzeText(ctx, strings.Replace(demoBundle, "be helpful", "be brief", 1), demoValues(), into)
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.Install(ctx, changed.Bundle, demoValues(), *first.PlanDigest, into)
	var be *BundleError
	if !errors.As(err, &be) || be.Kind != BundlePlanChanged {
		t.Fatalf("stale digest: %v", err)
	}
	updated, err := b.Install(ctx, changed.Bundle, demoValues(), *changed.PlanDigest, into)
	if err != nil {
		t.Fatal(err)
	}
	if *updated.InstalledBundleID != *res.InstalledBundleID || updated.Entities[1].Action != ActionUpdated || len(f.agents.updates) != 1 {
		t.Fatalf("redeploy = %+v", updated)
	}
}

func newDBBundles(t *testing.T) (*Bundles, *deployFixture, context.Context) {
	t.Helper()
	pools := openSyncDB(t)
	f := newDeployFixture(t)
	id := "bt-" + uuid.NewString()[:8]
	w, err := scope.NewWorkspace(id, id)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBundles(BundleDeps{DB: pools, Agents: f.agents, MCPs: fakeBundleMCPs{}, OpenAPIs: f.openapis, Triggers: f.triggers, Streams: f.streams, Tasks: f.tasks, Projects: f.projects, Apps: f.apps, Files: f.files, Rules: f.rules, Members: fakeMembers{},
		Models: noModels{}, ModelNames: demoModels(), Log: slog.New(slog.DiscardHandler),
		Admin:   func(context.Context) error { return nil },
		MayEdit: func(context.Context, authn.Caller, string, string) (bool, error) { return true, nil }})
	if err != nil {
		t.Fatal(err)
	}
	return b, f, authn.WithCaller(context.Background(), authn.Caller{Principal: authn.Principal{UserID: "u"}, Workspace: w})
}

func issueCode(p ImportPreview) string {
	for _, i := range p.Issues {
		if i.Code != nil {
			return *i.Code
		}
	}
	return ""
}

func TestBundleInstallIsFoundByIDNotByName(t *testing.T) {
	b, _, ctx := newDBBundles(t)
	analyze := func(src string, target BundleTarget) ImportPreview {
		t.Helper()
		p, err := b.AnalyzeText(ctx, src, demoValues(), target)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := analyze(demoBundle, BundleTarget{})
	if first.Install != nil || first.ExistingInstall != nil || !first.Installable {
		t.Fatalf("first plan = %+v", first)
	}
	commit := "abc123"
	res, err := b.Install(ctx, first.Bundle, demoValues(), *first.PlanDigest, BundleTarget{Origin: &BundleOrigin{GitCommit: &commit}})
	if err != nil {
		t.Fatal(err)
	}
	id := *res.InstalledBundleID

	taken := analyze(demoBundle, BundleTarget{})
	if taken.Installable || taken.PlanDigest != nil || issueCode(taken) != CodeBundleExists || taken.ExistingInstall == nil ||
		taken.ExistingInstall.ID != id || taken.ExistingInstall.CreatedBy != "u" || *taken.ExistingInstall.UpdatedBy != "u" {
		t.Fatalf("plan for a taken name = %+v", taken)
	}
	if _, err := b.Install(ctx, first.Bundle, demoValues(), *first.PlanDigest, BundleTarget{}); !isPlanChanged(err) {
		t.Fatalf("install over a taken name: %v", err)
	}

	for _, into := range []string{id, "demo"} {
		p := analyze(demoBundle, BundleTarget{Into: &into})
		if !p.Installable || p.Install == nil || p.Install.ID != id || *p.Install.UpdatedBy != "u" {
			t.Fatalf("plan into %s = %+v", into, p)
		}
		if o, ok := p.Install.Origin.(wirejson.Object); !ok || mustJSON(t, o) != `{"git_commit":"abc123"}` {
			t.Fatalf("origin = %#v", p.Install.Origin)
		}
	}
	gone := uuid.NewString()
	if p := analyze(demoBundle, BundleTarget{Into: &gone}); issueCode(p) != CodeInstallNotFound ||
		p.Issues[0].Message != "bundle install "+gone+" not found; it was deleted — deploy without --into to create it again" {
		t.Fatalf("plan into a deleted install = %+v", p.Issues)
	}

	into := BundleTarget{Into: &id}
	stale := analyze(demoBundle, into)
	if _, err := b.Install(ctx, stale.Bundle, demoValues(), *stale.PlanDigest, into); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Install(ctx, stale.Bundle, demoValues(), *stale.PlanDigest, into); !isPlanChanged(err) {
		t.Fatalf("install over a newer revision: %v", err)
	}

	renamed := analyze(strings.Replace(demoBundle, "name: demo\n", "name: demo-renamed\n", 1), into)
	if _, err := b.Install(ctx, renamed.Bundle, demoValues(), *renamed.PlanDigest, into); err != nil {
		t.Fatal(err)
	}
	if p := analyze(strings.Replace(demoBundle, "name: demo\n", "name: demo-renamed\n", 1), BundleTarget{}); issueCode(p) != CodeBundleExists ||
		p.ExistingInstall.ID != id {
		t.Fatalf("renamed install not found by its new name: %+v", p.Issues)
	}
	copied := analyze(demoBundle, BundleTarget{})
	for _, issue := range copied.Issues {
		if strings.Contains(issue.Message, "skill") && strings.Contains(issue.Message, "belongs to bundle") {
			t.Fatalf("a second bundle may not name its skill as the first one does: %+v", copied.Issues)
		}
	}
	for _, e := range copied.Entities {
		if e.Kind == KindSkill && e.Status != StatusWillCreate {
			t.Fatalf("a second bundle took the first one's skill: %s %s", e.Key, e.Status)
		}
	}
}

func isPlanChanged(err error) bool {
	var be *BundleError
	return errors.As(err, &be) && be.Kind == BundlePlanChanged
}

// A second deploy of a bundle name while one runs is refused at once, not queued behind it.
func TestBundleInstallRefusesWhileADeployOfTheNameRuns(t *testing.T) {
	b, _, ctx := newDBBundles(t)
	c, _ := authn.CallerFrom(ctx)
	first, err := b.AnalyzeText(ctx, demoBundle, demoValues(), BundleTarget{})
	if err != nil {
		t.Fatal(err)
	}
	locked, release, held := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		held <- b.d.DB.Write(context.Background(), c.Workspace, func(ctx context.Context, sess db.Session) error {
			if err := db.XactLock(ctx, sess.Q(), installLockKey(c.Workspace.ID(), "demo")); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked
	_, err = b.Install(ctx, first.Bundle, demoValues(), *first.PlanDigest, BundleTarget{})
	close(release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	var be *BundleError
	if !errors.As(err, &be) || be.Kind != BundleDeployRunning || be.Msg != "a deploy of this bundle is running; try again when it finishes" {
		t.Fatalf("install while another runs: %v", err)
	}
	if _, err := b.Install(ctx, first.Bundle, demoValues(), *first.PlanDigest, BundleTarget{}); err != nil {
		t.Fatalf("install once it finished: %v", err)
	}
}

// A redeploy whose row was written meanwhile still records what it did, as a conflict, and asks for a new plan.
func TestARecordOverANewerRevisionIsKeptAsAConflict(t *testing.T) {
	b, _, ctx := newDBBundles(t)
	c, _ := authn.CallerFrom(ctx)
	theirs := InstallResult{BundleName: "demo", Entities: []InstalledEntity{
		{Kind: KindAgent, Key: "agent", Name: "Demo", Action: ActionCreated, ID: strp("agent-theirs")},
		{Kind: KindSkill, Key: "s1", Name: "Writer", Action: ActionCreated, ID: strp("skill-1")},
	}}
	pkg := mustParse(t, demoBundle)
	own := func(ctx context.Context, fn func(context.Context, db.Session) error) error {
		return b.d.DB.Write(ctx, c.Workspace, fn)
	}
	id, _, err := b.recordID(ctx, own, c, &pkg, theirs, "installed", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var row store.BundleRow
	if err := b.read(ctx, c, func(sess db.Session) error { row, _, err = b.rows.ByID(ctx, sess, id); return err }); err != nil {
		t.Fatal(err)
	}
	stale := row
	stale.UpdatedAt = row.UpdatedAt.Add(-time.Second)
	ours := InstallResult{BundleName: "demo", Entities: []InstalledEntity{
		{Kind: KindAgent, Key: "agent", Name: "Demo", Action: ActionCreated, ID: strp("agent-ours")},
	}}
	_, conflict, err := b.recordID(ctx, own, c, &pkg, ours, "installed", &stale, nil)
	if err != nil || !conflict {
		t.Fatalf("record over a newer revision: conflict %v, %v", conflict, err)
	}
	prior, issue, err := b.prior(ctx, mustRow(t, b, ctx, id))
	if err != nil || issue != nil {
		t.Fatal(err, issue)
	}
	if got := actions(prior.result); !reflect.DeepEqual(got, []string{"agent:agent:created:agent-ours", "agent:agent:orphaned:agent-theirs",
		"skill:s1:created:skill-1"}) {
		t.Fatalf("recorded = %v", got)
	}
}

func mustRow(t *testing.T, b *Bundles, ctx context.Context, id string) store.BundleRow {
	t.Helper()
	c, _ := authn.CallerFrom(ctx)
	var row store.BundleRow
	if err := b.read(ctx, c, func(sess db.Session) error {
		var err error
		row, _, err = b.rows.ByID(ctx, sess, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestBundleRowUpdateRefusesAStaleRevision(t *testing.T) {
	b, _, ctx := newDBBundles(t)
	c, _ := authn.CallerFrom(ctx)
	rec := store.BundleRecord{Name: "demo", SchemaVersion: BundleSchemaVersion, Status: "installed", Canonical: []byte(`{}`),
		InstallResult: []byte(`{}`)}
	var id string
	var row store.BundleRow
	err := b.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		var err error
		if id, err = b.rows.Insert(ctx, sess, "u", rec, time.Now()); err != nil {
			return err
		}
		row, _, err = b.rows.ByID(ctx, sess, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c2 := range []struct {
		seen time.Time
		want bool
	}{{row.UpdatedAt.Add(-time.Second), false}, {row.UpdatedAt, true}, {row.UpdatedAt, false}} {
		var ok bool
		if err := b.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
			var err error
			seen := c2.seen
			ok, err = b.rows.Update(ctx, sess, id, "u", &seen, rec, time.Now().Add(time.Minute))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if ok != c2.want {
			t.Fatalf("update seen %v = %v, want %v", c2.seen, ok, c2.want)
		}
	}
}

// A skill a bundle created stays that bundle's; one it only linked does not.
func TestBundleOwnedNamesTheBundleThatCreatedAnEntity(t *testing.T) {
	b, _, ctx := newDBBundles(t)
	c, _ := authn.CallerFrom(ctx)
	result := InstallResult{BundleName: "demo", Entities: []InstalledEntity{
		{Kind: KindSkill, Key: "s1", Name: "Writer", Action: ActionUnchanged, ID: strp("skill-owned")},
		{Kind: KindSkill, Key: "s2", Name: "Shared", Action: ActionReused, ID: strp("skill-linked")},
		{Kind: KindAgent, Key: "agent", Name: "Demo", Action: ActionCreated, ID: strp("agent-1")},
	}}
	pkg := mustParse(t, demoBundle)
	own := func(ctx context.Context, fn func(context.Context, db.Session) error) error {
		return b.d.DB.Write(ctx, c.Workspace, fn)
	}
	if _, _, err := b.recordID(ctx, own, c, &pkg, result, "installed", nil, nil); err != nil {
		t.Fatal(err)
	}
	got, err := Installs{DB: b.d.DB}.BundleOwned(ctx, c.Workspace, string(KindSkill), []string{"skill-owned", "skill-linked", "agent-1", "skill-other"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string]string{"skill-owned": "demo"}) {
		t.Fatalf("owned = %v", got)
	}
}
