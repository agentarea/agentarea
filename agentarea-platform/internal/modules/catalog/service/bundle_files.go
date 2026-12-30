package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

// dataDir is the folder of a bundle whose files the workspace gets.
const dataDir = "data/"

const (
	fileKeptDetail   = "the workspace has a file here; it is left as it is"
	filePlacedDetail = "placed by an earlier deploy; it belongs to the workspace now"
)

// BundleFile is a file the first deploy leaves in the workspace at Path.
// Later deploys never write it: people and agents edit it from then on.
type BundleFile struct{ Path, Content string }

func (f BundleFile) specKey() string      { return f.Path }
func (f BundleFile) renamedFrom() *string { return nil }

func (f BundleFile) dump() wirejson.Object {
	return wirejson.Object{{Key: "path", Value: f.Path}, {Key: "content", Value: f.Content}}
}

func bundleFileFrom(c *checker, v any, loc []any) (BundleFile, bool) {
	o, ok := c.model(v, "BundleFile", loc)
	if !ok {
		return BundleFile{}, false
	}
	f := fields{o, loc}
	before := c.count()
	out := BundleFile{Path: c.requiredStr(f, "path", 1, 0), Content: c.requiredStr(f, "content", 0, 0)}
	c.extra(o, []string{"path", "content"}, loc)
	return out, c.count() == before
}

// readDataFile reads data/<path>, which the workspace gets at <path>.
func (l *folderLoad) readDataFile(p, text string) error {
	path, ok := strings.CutPrefix(p, dataDir)
	if !ok {
		return &BundleParseError{fmt.Sprintf("%s: data files live under %s, and what follows it is their path in the workspace", p, dataDir)}
	}
	l.b.Data = append(l.b.Data, BundleFile{Path: path, Content: text})
	return nil
}

func (a *bundleAnalyzer) analyzeFiles(ctx context.Context, b *Bundle, entities *[]PreviewEntity, issues *[]PreviewIssue) error {
	for _, f := range b.Data {
		if a.checks != nil {
			if problem := a.checks.fileProblem(f.Path); problem != "" {
				*issues = append(*issues, blockIssue(f.Path, fmt.Sprintf("file '%s': %s", f.Path, problem)))
				continue
			}
		}
		e := PreviewEntity{Kind: KindFile, Key: f.Path, Name: f.Path, Status: StatusWillCreate}
		if a.prior != nil && a.prior.recorded(KindFile, f.Path) != nil {
			e.Status, e.Detail = StatusUnchanged, strp(filePlacedDetail)
		} else {
			taken, err := a.existence.refExists(ctx, KindFile, f.Path)
			if err != nil {
				return err
			}
			if taken {
				e.Status, e.Detail = StatusAlreadyExists, strp(fileKeptDetail)
			}
		}
		*entities = append(*entities, e)
	}
	return nil
}

func (in *bundleInstaller) installFiles(ctx context.Context) error {
	files := in.w.b.d.Files
	for _, f := range in.pkg.Data {
		fp, err := in.fingerprint(f)
		if err != nil {
			return err
		}
		if in.prior != nil && in.prior.recorded(KindFile, f.Path) != nil {
			if in.prior.reused(KindFile, f.Path) != nil {
				in.addKeptFile(f)
				continue
			}
			in.add(InstalledEntity{Kind: KindFile, Key: f.Path, Name: f.Path, Action: ActionUnchanged, ID: &f.Path,
				Detail: strp(filePlacedDetail), Fingerprint: fp})
			continue
		}
		made, err := files.CreateFile(ctx, in.w.c, f.Path, f.Content)
		if err != nil {
			return refusedInstall(err)
		}
		if !made {
			in.addKeptFile(f)
			continue
		}
		in.track(fmt.Sprintf("file '%s'", f.Path), func(ctx context.Context) error { return files.DeleteFile(ctx, in.w.c, f.Path, f.Content) })
		in.add(InstalledEntity{Kind: KindFile, Key: f.Path, Name: f.Path, Action: ActionCreated, ID: &f.Path, Fingerprint: fp})
	}
	return nil
}

func (in *bundleInstaller) addKeptFile(f BundleFile) {
	e := reusedEntity(KindFile, f.Path, f.Path, f.Path)
	e.Detail = strp(fileKeptDetail)
	in.add(e)
}
