package service

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

const (
	// appManifest is the file that makes a directory an app.
	appManifest = "app.yaml"
	// workspaceSource is the name in an app's uses that means the workspace itself.
	workspaceSource = "agentarea"
)

// BundleApp is an app the bundle publishes: its files by name. The names in
// its app.yaml's uses are keys of the bundle's connections.
type BundleApp struct {
	Key, Name string
	Files     StrPairs
}

func (a BundleApp) specKey() string      { return a.Key }
func (a BundleApp) renamedFrom() *string { return nil }

func (a BundleApp) dump() wirejson.Object {
	return wirejson.Object{{Key: "key", Value: a.Key}, {Key: "name", Value: a.Name}, {Key: "files", Value: a.Files.object()}}
}

func bundleAppFrom(c *checker, v any, loc []any) (BundleApp, bool) {
	o, ok := c.model(v, "BundleApp", loc)
	if !ok {
		return BundleApp{}, false
	}
	f := fields{o, loc}
	before := c.count()
	out := BundleApp{Key: c.entityKey(f, "app"), Name: c.requiredStr(f, "name", 1, BundleMaxNameLength)}
	if v, ok := f.get("files"); !ok {
		c.missing(f.at("files"))
	} else {
		out.Files, _ = c.strDict(v, f.at("files"))
	}
	c.extra(o, []string{"key", "name", "files"}, loc)
	return out, c.count() == before
}

// uses are the names app.yaml reads connections by, the workspace's own left
// out; none for one that does not parse, which its owner refuses.
func (a BundleApp) uses() []string {
	text, _ := a.Files.Get(appManifest)
	data, err := yamlMapping(appManifest, text)
	if err != nil {
		return nil
	}
	v, _ := data.Get("uses")
	o, _ := v.(wirejson.Object)
	var out []string
	for _, m := range o {
		if m.Key != workspaceSource {
			out = append(out, m.Key)
		}
	}
	return out
}

func (a BundleApp) detail() *string {
	uses := a.uses()
	if len(uses) == 0 {
		return nil
	}
	return strp("reads " + strings.Join(uses, ", "))
}

// spec is the app as its owner publishes it; id is the connection behind a
// key of the bundle, "" for one that is not there yet.
func (a BundleApp) spec(b *Bundle, id func(entityRef) string) catalogapi.BundleAppSpec {
	out := catalogapi.BundleAppSpec{Key: a.Key, Files: map[string]string{}, Connections: map[string]string{}, Note: "Deployed with " + b.Name}
	for _, f := range a.Files {
		out.Files[f.Key] = f.Value
	}
	for _, d := range b.connectionDeps(a.uses()) {
		out.Connections[d.key] = id(d)
	}
	return out
}

func (a *bundleAnalyzer) analyzeApps(ctx context.Context, b *Bundle, entities *[]PreviewEntity, issues *[]PreviewIssue) error {
	for _, app := range b.Apps {
		for _, name := range app.uses() {
			if _, ok := b.connectionKind(name); !ok {
				*issues = append(*issues, blockIssue(app.Key, fmt.Sprintf("app '%s' uses unknown connection '%s'; declare it in connections, "+
					"with existing: true for one the workspace has", app.Key, name)))
			}
		}
		status, err := a.plan(ctx, KindApp, app, b.connectionDeps(app.uses()), nil)
		if err != nil {
			return err
		}
		*entities = append(*entities, PreviewEntity{Kind: KindApp, Key: app.Key, Name: app.Name, Status: status, Detail: app.detail()})
		if a.checks == nil || !writes(status) {
			continue
		}
		problem, notReady, err := a.checks.appProblem(ctx, app.spec(b, func(r entityRef) string {
			if id := a.current(r); id != nil && *id != notYetCreated {
				return *id
			}
			return ""
		}))
		if err != nil {
			return err
		}
		if problem != "" {
			*issues = append(*issues, blockIssue(app.Key, fmt.Sprintf("app '%s': %s", app.Key, problem)))
		}
		for _, name := range notReady {
			*issues = append(*issues, warnIssue(app.Key, fmt.Sprintf("app '%s' reads '%s', which is not ready to use: until someone signs in to it, "+
				"the app shows nothing from it", app.Key, name)))
		}
	}
	return nil
}

func (in *bundleInstaller) installApps(ctx context.Context) error {
	w := in.w
	apps := w.b.d.Apps
	in.appIDs = map[string]string{}
	for _, app := range in.pkg.Apps {
		deps := in.pkg.connectionDeps(app.uses())
		missing := ""
		for _, d := range deps {
			if in.connectionID(d.key) == "" {
				missing = fmt.Sprintf("%s '%s' was not created", d.kind, d.key)
			}
		}
		if missing != "" {
			if err := in.addSkipped(KindApp, app.Key, app.Name, missing); err != nil {
				return err
			}
			continue
		}
		fp, err := in.fingerprint(app)
		if err != nil {
			return err
		}
		spec := app.spec(in.pkg, func(r entityRef) string { return in.connectionID(r.key) })
		id, _, err := in.owned(ctx, KindApp, app.Key)
		if err != nil {
			return err
		}
		if id != nil {
			update, err := in.needsUpdate(KindApp, app, deps)
			if err != nil {
				return err
			}
			action := ActionUnchanged
			if update {
				if err := in.authorizeUpdate(ctx, KindApp, app.Key, *id); err != nil {
					return err
				}
				err := apps.UpdateApp(ctx, w.c, *id, spec)
				if errors.Is(err, catalogapi.ErrBundleEntityGone) {
					return installError(fmt.Sprintf("app '%s' disappeared mid-update", app.Key))
				}
				if err := refusedInstall(err); err != nil {
					return err
				}
				in.updatedInPlace = true
				action = ActionUpdated
			}
			in.appIDs[app.Key] = *id
			in.add(InstalledEntity{Kind: KindApp, Key: app.Key, Name: app.Name, Action: action, ID: id, Detail: app.detail(), Fingerprint: fp})
			continue
		}
		made, err := apps.CreateApp(ctx, w.c, spec)
		if err != nil {
			return refusedInstall(err)
		}
		in.track(fmt.Sprintf("app '%s'", app.Name), func(ctx context.Context) error { return apps.DeleteApp(ctx, w.c, made) })
		in.appIDs[app.Key] = made
		in.add(InstalledEntity{Kind: KindApp, Key: app.Key, Name: app.Name, Action: ActionCreated, ID: &made, Detail: app.detail(), Fingerprint: fp})
	}
	return nil
}

// readAppDir reads the app in dir: every file right in it, keyed by the
// directory's name.
func (l *folderLoad) readAppDir(dir string) error {
	p := path.Join(dir, appManifest)
	text, _ := l.files.Get(p)
	src := source{path: p, text: text}
	data, err := yamlMapping(p, text)
	if err != nil {
		return err
	}
	name, _ := data.Get("name")
	title, _ := name.(string)
	if pyStrip(title) == "" {
		return src.fail([]any{"name"}, "name is required: what people see in the list of apps")
	}
	key, err := l.objectName(wirejson.Object{{Key: "name", Value: path.Base(dir)}}, src, string(KindApp), "")
	if err != nil {
		return err
	}
	files := StrPairs{}
	for _, f := range sortedFiles(l.files) {
		if path.Dir(f.Key) != dir {
			continue
		}
		if other, taken := l.claimed[f.Key]; taken {
			return &BundleParseError{fmt.Sprintf("%s: selected by both %s and apps", f.Key, other)}
		}
		l.claimed[f.Key] = "apps"
		files = append(files, StrPair{Key: path.Base(f.Key), Value: f.Value})
	}
	var c checker
	app, ok := bundleAppFrom(&c, wirejson.Object{{Key: "key", Value: key}, {Key: "name", Value: pyStrip(title)}, {Key: "files", Value: files.object()}}, nil)
	if !ok {
		return src.checked("BundleApp", &c)
	}
	l.b.Apps = append(l.b.Apps, app)
	return nil
}
