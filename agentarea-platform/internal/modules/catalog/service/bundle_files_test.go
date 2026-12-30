package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

// fakeBundleFiles are the workspace's files by path.
type fakeBundleFiles map[string]string

func (f fakeBundleFiles) FileProblem(path string) string {
	if strings.HasPrefix(path, "projects/") {
		return "not here"
	}
	return ""
}

func (f fakeBundleFiles) FileExists(_ context.Context, _ authn.Caller, path string) (bool, error) {
	_, ok := f[path]
	return ok, nil
}

func (f fakeBundleFiles) CreateFile(_ context.Context, _ authn.Caller, path, content string) (bool, error) {
	if _, taken := f[path]; taken {
		return false, nil
	}
	f[path] = content
	return true, nil
}

func (f fakeBundleFiles) DeleteFile(_ context.Context, _ authn.Caller, path, content string) error {
	if f[path] == content {
		delete(f, path)
	}
	return nil
}

func dataFiles() StrPairs {
	return StrPairs{
		{EntryFile, "schema_version: 2\nname: watch\ndata: {include: ./data/**}\n"},
		{"data/competitors/acme.md", "# Acme\n"},
		{"data/prices.md", "ours\n"},
	}
}

func TestDataFilesArePlacedOnceAndNeverWrittenAgain(t *testing.T) {
	f := newDeployFixture(t)
	f.files["prices.md"] = "the workspace's own"
	b := loadApps(t, dataFiles())
	if want := []BundleFile{{"competitors/acme.md", "# Acme\n"}, {"prices.md", "ours\n"}}; !reflect.DeepEqual(b.Data, want) {
		t.Fatalf("data = %+v", b.Data)
	}
	var c checker
	if again, ok := bundleFrom(&c, b.Dump(), nil); !ok || !reflect.DeepEqual(again.Data, b.Data) {
		t.Fatalf("a dumped bundle reads as %+v (%v)", again.Data, c.errs)
	}
	plan := func(b Bundle, prior *priorInstall) []string {
		t.Helper()
		p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, shapes: fakeShapes{}, supplied: wirejson.Object{}, prior: prior}).analyze(t.Context(), &b)
		if err != nil || len(blockMessages(p)) != 0 {
			t.Fatalf("issues = %+v, err = %v", p.Issues, err)
		}
		var out []string
		for _, e := range p.Entities {
			out = append(out, e.Key+":"+string(e.Status))
		}
		return out
	}
	if got, want := plan(b, nil), []string{"competitors/acme.md:will_create", "prices.md:already_exists"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("plan = %q, want %q", got, want)
	}
	_, res, err := f.install(t, &b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := (fakeBundleFiles{"competitors/acme.md": "# Acme\n", "prices.md": "the workspace's own"}); !reflect.DeepEqual(f.files, want) {
		t.Fatalf("files = %v", f.files)
	}

	f.files["competitors/acme.md"] = "edited by an agent"
	delete(f.files, "prices.md")
	next := loadApps(t, with(with(dataFiles(), "data/competitors/acme.md", "# Acme v2\n"), "data/competitors/new.md", "# New\n"))
	prior := &priorInstall{bundle: b, result: res}
	want := []string{"competitors/acme.md:unchanged", "competitors/new.md:will_create", "prices.md:unchanged"}
	if got := plan(next, prior); !reflect.DeepEqual(got, want) {
		t.Fatalf("redeploy plan = %q, want %q", got, want)
	}
	if _, _, err := f.install(t, &next, prior); err != nil {
		t.Fatal(err)
	}
	if want := (fakeBundleFiles{"competitors/acme.md": "edited by an agent", "competitors/new.md": "# New\n"}); !reflect.DeepEqual(f.files, want) {
		t.Fatalf("files after a redeploy = %v", f.files)
	}
}

func TestDataFileOutsideItsFolderIsRefused(t *testing.T) {
	_, _, err := LoadBundleFolder(StrPairs{{EntryFile, "schema_version: 2\nname: watch\ndata: {include: ./notes/*}\n"}, {"notes/a.md", "x"}})
	if err == nil || !strings.Contains(err.Error(), "data files live under data/") {
		t.Fatalf("err = %v", err)
	}
	f := newDeployFixture(t)
	b := Bundle{Name: "x", Data: []BundleFile{{Path: "projects/p1/a.md"}}}
	p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, shapes: fakeShapes{}, supplied: wirejson.Object{}}).analyze(t.Context(), &b)
	if err != nil || !reflect.DeepEqual(blockMessages(p), []string{"file 'projects/p1/a.md': not here"}) {
		t.Fatalf("issues = %+v, err = %v", p.Issues, err)
	}
}
